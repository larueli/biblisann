package catalog_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
)

// Anyone who may add a book can make hundreds of names that all look alike: the pairs they form
// must not grow with the square of their number.
func TestCandidatesAreBounded(t *testing.T) {
	e := newDupEnv(t)
	if _, err := e.pool.Exec(context.Background(), `SELECT resolve_authors(ARRAY(
		SELECT concat_ws(' ', a, b, c, d, f, g) FROM unnest(w) a, unnest(w) b, unnest(w) c, unnest(w) d, unnest(w) f, unnest(w) g
		WHERE (SELECT count(DISTINCT x) FROM unnest(ARRAY[a, b, c, d, f, g]) x) = 6 LIMIT 200))
		FROM (SELECT ARRAY['ash','birch','cedar','elm','fir','hazel'] AS w) x`); err != nil {
		t.Fatal(err)
	}
	// Three ways to look alike, twenty matches per name and way.
	if n := count(t, e.pool, "SELECT count(*) FROM author_candidates(NULL)"); n > 200*20*3 {
		t.Errorf("%d pairs for 200 names", n)
	}
	if got := e.pairs(catalog.Authors); len(got) != 100 {
		t.Errorf("the screen shows %d pairs", len(got))
	}
}

// A long import holds the records it uses until it commits. A merge gives way instead of waiting,
// which could end in a deadlock that loses the import.
func TestMergeGivesWayToAWriter(t *testing.T) {
	e := newDupEnv(t)
	e.add("Harbour", "", "Marlowe Quintrell")
	e.add("Delta", "", "Marlowe Quintrel")
	keep, other := e.id("authors", "Marlowe Quintrell"), e.id("authors", "Marlowe Quintrel")
	ctx := context.Background()
	writer, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Rollback(ctx) }()
	if _, err := writer.Exec(ctx, "SELECT 1 FROM authors WHERE id = $1 FOR KEY SHARE", other); err != nil {
		t.Fatal(err)
	}
	// A foreign-key check on an edition (adding a copy of it) is not blocked either.
	if _, err := writer.Exec(ctx, "SELECT 1 FROM editions FOR KEY SHARE"); err != nil {
		t.Fatal(err)
	}
	limited, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	if err := e.svc.Merge(limited, catalog.Authors, keep, other); !errors.Is(err, catalog.ErrBusy) {
		t.Errorf("merge: %v", err)
	}
	// Dismissing a pair touches no book: it does not wait for editions.
	if _, err := writer.Exec(ctx, "SELECT 1 FROM editions FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Dismiss(limited, catalog.Authors, keep, other); err != nil {
		t.Errorf("dismiss: %v", err)
	}
}

func TestNameInputLimits(t *testing.T) {
	e := newDupEnv(t)
	e.add("Harbour", "", "Marlowe Quintrell")
	id := e.id("authors", "Marlowe Quintrell")
	// Books limit a name to 300 bytes: a rename must not produce one they refuse.
	if err := e.svc.Rename(e.ctx, catalog.Authors, id, strings.Repeat("é", 151)); !errors.Is(err, catalog.ErrInvalidEdition) {
		t.Errorf("301 bytes: %v", err)
	}
	for _, q := range []string{"a\x00b", "\xff"} {
		if got, err := e.svc.SearchNames(e.ctx, catalog.Authors, q, nil); err != nil || len(got) != 0 {
			t.Errorf("search %q: %v %v", q, got, err)
		}
	}
}

// A spelling may come from a library the caller cannot see: only the name shown is searched.
func TestMembersSearchTheNameShownOnly(t *testing.T) {
	e := newDupEnv(t)
	edition := e.add("Harbour", "", "Marlowe Quintrell")
	id := e.id("authors", "Marlowe Quintrell")
	if err := e.svc.Rename(e.ctx, catalog.Authors, id, "M. Q. Penhallow"); err != nil {
		t.Fatal(err)
	}
	var library uuid.UUID
	if err := e.pool.QueryRow(context.Background(), "INSERT INTO libraries (name) VALUES ('Home') RETURNING id").Scan(&library); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO instances (library_id, edition_id) VALUES ($1, $2)", library, edition); err != nil {
		t.Fatal(err)
	}
	member := authz.With(context.Background(), &authz.Principal{UserID: e.user, Via: "session"})
	names := func(ctx context.Context, q string) (out []string) {
		found, err := e.svc.SearchNames(ctx, catalog.Authors, q, []uuid.UUID{library})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range found {
			out = append(out, m.Name)
		}
		return out
	}
	if got := names(member, "quintrell"); len(got) != 0 {
		t.Errorf("a member found it by a spelling: %v", got)
	}
	if got := names(member, "penhallow"); !slices.Equal(got, []string{"M. Q. Penhallow"}) {
		t.Errorf("by the name shown: %v", got)
	}
	if got := names(e.ctx, "quintrell"); len(got) != 1 {
		t.Errorf("an administrator searches spellings too: %v", got)
	}
}
