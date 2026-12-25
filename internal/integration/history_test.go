package integration_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/gc"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/reading"
)

func day(y int, m time.Month, d int) *time.Time {
	v := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &v
}

func (e *env) history(t *testing.T, ctx context.Context, work uuid.UUID) []reading.Entry {
	t.Helper()
	page, err := e.reading.History(ctx, reading.HistoryInput{WorkID: &work})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func (e *env) set(t *testing.T, ctx context.Context, work uuid.UUID, status string, started, finished *time.Time) {
	t.Helper()
	if _, err := e.reading.SetStatus(ctx, work, status, started, finished); err != nil {
		t.Fatalf("set %s: %v", status, err)
	}
}

func TestRereadKeepsTheEarlierDates(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID

	e.set(t, ctx, work, "reading", day(2024, 1, 5), nil)
	e.set(t, ctx, work, "read", nil, day(2024, 2, 1))
	e.set(t, ctx, work, "reading", day(2026, 3, 1), nil) // a re-read
	e.set(t, ctx, work, "read", nil, day(2026, 3, 20))

	got := e.history(t, ctx, work)
	if len(got) != 2 {
		t.Fatalf("entries: %+v", got)
	}
	newest, oldest := got[0], got[1]
	if !newest.StartedOn.Equal(*day(2026, 3, 1)) || !newest.FinishedOn.Equal(*day(2026, 3, 20)) {
		t.Errorf("newest: %+v", newest)
	}
	if !oldest.StartedOn.Equal(*day(2024, 1, 5)) || !oldest.FinishedOn.Equal(*day(2024, 2, 1)) || oldest.Title != "Dune" {
		t.Errorf("oldest: %+v", oldest)
	}
	stats, err := e.reading.Stats(ctx)
	if err != nil || stats.ReadPerYear[2024] != 1 || stats.ReadPerYear[2026] != 1 || stats.WorksRead != 1 {
		t.Errorf("stats: %+v %v", stats, err)
	}
	ws, _ := e.reading.Get(ctx, work)
	if ws.Reading.Status != "read" || !ws.Reading.FinishedOn.Equal(*day(2026, 3, 20)) {
		t.Errorf("current: %+v", ws.Reading)
	}
}

func TestRepeatingAStatusAddsNothing(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID

	e.set(t, ctx, work, "reading", day(2024, 1, 5), nil)
	e.set(t, ctx, work, "reading", nil, nil)
	if got := e.history(t, ctx, work); len(got) != 1 || !got[0].StartedOn.Equal(*day(2024, 1, 5)) {
		t.Fatalf("repeat keeps the start date: %+v", got)
	}
	e.set(t, ctx, work, "read", nil, nil)
	e.set(t, ctx, work, "read", nil, nil) // a tap or a sync replay
	if got := e.history(t, ctx, work); len(got) != 1 {
		t.Fatalf("after repeat: %+v", got)
	}
	// Cleared and set again the same day: still one.
	if err := e.reading.ClearStatus(ctx, work); err != nil {
		t.Fatal(err)
	}
	e.set(t, ctx, work, "read", nil, nil)
	if got := e.history(t, ctx, work); len(got) != 1 {
		t.Fatalf("after clear and set: %+v", got)
	}
}

func TestImportingAnOldDateDuringARereadKeepsTheReread(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID

	e.set(t, ctx, work, "reading", day(2026, 3, 1), nil)
	e.set(t, ctx, work, "read", nil, day(2020, 5, 5))
	e.set(t, ctx, work, "read", nil, day(2020, 5, 5))
	got := e.history(t, ctx, work)
	if len(got) != 2 || got[0].Status != "reading" || got[1].Status != "read" {
		t.Fatalf("entries: %+v", got)
	}
	if ws, _ := e.reading.Get(ctx, work); ws.Reading.Status != "reading" {
		t.Errorf("status: %+v", ws.Reading)
	}
}

func TestOnlyUnfinishedReadingsAreDiscarded(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID

	e.set(t, ctx, work, "read", nil, day(2024, 2, 1))
	e.set(t, ctx, work, "reading", nil, nil)
	e.set(t, ctx, work, "to_read", nil, nil)
	if got := e.history(t, ctx, work); len(got) != 1 || got[0].Status != "read" {
		t.Fatalf("to read: %+v", got)
	}
	e.set(t, ctx, work, "reading", nil, nil)
	if err := e.reading.ClearStatus(ctx, work); err != nil {
		t.Fatal(err)
	}
	if got := e.history(t, ctx, work); len(got) != 1 || got[0].Status != "read" {
		t.Fatalf("clear: %+v", got)
	}
}

func TestPastReadingsByHand(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	other, _ := e.user(t, "b@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID

	old, err := e.reading.AddReading(ctx, work, "read", day(2010, 1, 1), day(2010, 2, 1))
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.reading.AddReading(ctx, work, "read", nil, day(2010, 2, 1))
	if err != nil || again.ID != old.ID {
		t.Fatalf("same finish date twice: %+v %v", again, err)
	}
	if ws, _ := e.reading.Get(ctx, work); ws.Reading == nil || ws.Reading.Status != "read" {
		t.Fatalf("a first past reading marks the book read: %+v", ws.Reading)
	}
	if _, err := e.reading.AddReading(ctx, work, "reading", nil, nil); !errors.Is(err, reading.ErrInvalid) {
		t.Errorf("only finished readings are added by hand: %v", err)
	}
	if _, err := e.reading.AddReading(ctx, work, "read", day(2011, 2, 1), day(2011, 1, 1)); !errors.Is(err, reading.ErrInvalid) {
		t.Errorf("finish before start: %v", err)
	}
	if _, err := e.reading.AddReading(ctx, uuid.New(), "read", nil, nil); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("unknown work: %v", err)
	}

	// Another user can neither see, change nor delete it.
	if got := e.history(t, other, work); len(got) != 0 {
		t.Errorf("leaked: %+v", got)
	}
	if _, err := e.reading.UpdateReading(other, old.ID, nil, nil); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("foreign update: %v", err)
	}
	if err := e.reading.DeleteReading(other, old.ID); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("foreign delete: %v", err)
	}

	if _, err := e.reading.UpdateReading(ctx, old.ID, nil, day(2012, 6, 1)); err != nil {
		t.Fatal(err)
	}
	if ws, _ := e.reading.Get(ctx, work); !ws.Reading.FinishedOn.Equal(*day(2012, 6, 1)) {
		t.Errorf("current dates follow: %+v", ws.Reading)
	}
	second, err := e.reading.AddReading(ctx, work, "read", nil, day(2015, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.reading.UpdateReading(ctx, second.ID, nil, day(2012, 6, 1)); !errors.Is(err, reading.ErrInvalid) {
		t.Errorf("two entries with one finish date: %v", err)
	}
	if err := e.reading.DeleteReading(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if ws, _ := e.reading.Get(ctx, work); ws.Reading == nil || !ws.Reading.FinishedOn.Equal(*day(2012, 6, 1)) {
		t.Errorf("dates fall back to the remaining entry: %+v", ws.Reading)
	}
	if err := e.reading.DeleteReading(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if ws, _ := e.reading.Get(ctx, work); ws.Reading != nil {
		t.Errorf("deleting the last read entry clears the status: %+v", ws.Reading)
	}
}

func TestHistoryPagesAndFilters(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	work := e.book(t, uid, "", "Dune", "", nil).WorkID
	for _, y := range []int{2020, 2021, 2022} {
		if _, err := e.reading.AddReading(ctx, work, "read", nil, day(y, 1, 1)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := e.reading.History(ctx, reading.HistoryInput{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("first page: %+v %v", first, err)
	}
	rest, err := e.reading.History(ctx, reading.HistoryInput{Limit: 2, Cursor: first.NextCursor})
	if err != nil || len(rest.Items) != 1 || rest.NextCursor != "" || rest.Items[0].FinishedOn.Year() != 2020 {
		t.Fatalf("second page: %+v %v", rest, err)
	}
	year, err := e.reading.History(ctx, reading.HistoryInput{Year: 2021})
	if err != nil || len(year.Items) != 1 {
		t.Fatalf("year: %+v %v", year, err)
	}
	none, err := e.reading.History(ctx, reading.HistoryInput{Status: "abandoned"})
	if err != nil || len(none.Items) != 0 {
		t.Fatalf("status: %+v %v", none, err)
	}
	if _, err := e.reading.History(ctx, reading.HistoryInput{Cursor: "!!"}); !errors.Is(err, reading.ErrInvalid) {
		t.Errorf("bad cursor: %v", err)
	}
}

func TestCollectionKeepsBooksWithHistory(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	ed := e.book(t, uid, "", "Dune", "", nil)
	e.set(t, ctx, ed.WorkID, "read", nil, nil)
	if err := e.reading.ClearStatus(ctx, ed.WorkID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, "UPDATE editions SET created_at = now() - interval '2 years'"); err != nil {
		t.Fatal(err)
	}
	if _, err := gc.Run(ctx, e.pool, nil, gc.Defaults(), slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	if got := e.history(t, ctx, ed.WorkID); len(got) != 1 {
		t.Fatalf("history was collected: %+v", got)
	}
}

func TestCopiesOfWorksFollowsLibraryAccess(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	stranger, _ := e.user(t, "b@example.org")
	lib, _ := e.lib.CreateLibrary(ctx, "Home")
	other, _ := e.lib.CreateLibrary(ctx, "Other")
	ed := e.book(t, uid, "", "Dune", "", nil)
	inst, err := e.lib.AddInstance(ctx, lib.ID, library.InstanceInput{EditionID: ed.ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	works := []uuid.UUID{ed.WorkID}

	got, err := e.lib.CopiesOfWorks(ctx, works)
	if err != nil || got[ed.WorkID].InstanceID != inst.ID {
		t.Fatalf("mine: %+v %v", got, err)
	}
	if got, err := e.lib.CopiesOfWorks(stranger, works); err != nil || len(got) != 0 {
		t.Fatalf("stranger: %+v %v", got, err)
	}
	limited := authz.With(context.Background(), &authz.Principal{UserID: uid, Via: "token", Scopes: []string{"read"}, LibraryIDs: []uuid.UUID{other.ID}})
	if got, err := e.lib.CopiesOfWorks(limited, works); err != nil || len(got) != 0 {
		t.Fatalf("token limited to another library: %+v %v", got, err)
	}
}

// An import changes many books in one transaction, and transaction locks are only released at its
// end: one per book would fill PostgreSQL's shared lock table for everybody.
func TestManyChangesInOneTransactionHoldOneLock(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	var works []uuid.UUID
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		works = append(works, e.book(t, uid, "", title, "", nil).WorkID)
	}
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	svc := e.reading.WithTx(tx)
	for _, w := range works {
		if _, err := svc.SetStatus(ctx, w, "read", nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.AddReading(ctx, w, "read", nil, day(2020, 1, 1)); err != nil {
			t.Fatal(err)
		}
	}
	var locks int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid()").Scan(&locks); err != nil {
		t.Fatal(err)
	}
	if locks != 1 {
		t.Errorf("advisory locks held: %d, want 1", locks)
	}
}
