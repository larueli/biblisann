package reading

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// The current status (reading_states) and the history (readings) change together, here only, so
// the web, MCP, imports and Hardcover sync follow the same rules (ADR 0033).

// Entry is one reading of a book, with what identifies it.
type Entry = dbsqlc.ListReadingsRow

const (
	toRead    = "to_read"
	reading   = "reading"
	read      = "read"
	abandoned = "abandoned"
)

func today() *time.Time {
	d := time.Now().UTC().Truncate(24 * time.Hour)
	return &d
}

func before(finished, started *time.Time) bool {
	return finished != nil && started != nil && finished.Before(*started)
}

// found turns "no rows" into false.
func found(err error) (bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// change runs fn in a transaction that no other change of the same user overlaps. The lock is per
// user, not per book: an import changes thousands of books in one transaction, and a lock each
// would fill PostgreSQL's shared lock table.
func (s *Service) change(ctx context.Context, userID uuid.UUID, fn func(q *dbsqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reading: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	// Do not tie up a connection for long behind the same user's running import.
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '10s'"); err != nil {
		return fmt.Errorf("reading: lock timeout: %w", err)
	}
	if err := q.LockReading(ctx, "reading:"+userID.String()); err != nil {
		return fmt.Errorf("reading: lock: %w", err)
	}
	if err := fn(q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// follow makes the current status carry the dates of the most recent entry of that status, or
// clears it when none is left.
func follow(ctx context.Context, q *dbsqlc.Queries, userID, workID uuid.UUID, status string) (dbsqlc.ReadingState, error) {
	latest, err := q.LatestReading(ctx, dbsqlc.LatestReadingParams{UserID: userID, WorkID: workID, Status: status})
	ok, err := found(err)
	if err != nil {
		return dbsqlc.ReadingState{}, err
	}
	if !ok {
		return dbsqlc.ReadingState{}, q.DeleteReadingState(ctx, dbsqlc.DeleteReadingStateParams{UserID: userID, WorkID: workID})
	}
	return q.UpsertReadingState(ctx, dbsqlc.UpsertReadingStateParams{UserID: userID, WorkID: workID, Status: status,
		StartedOn: latest.StartedOn, FinishedOn: latest.FinishedOn})
}

// SetStatus records the reading status. Dates are optional; "reading" gets today as start date,
// "read" and "abandoned" today as finish date when none is given.
func (s *Service) SetStatus(ctx context.Context, workID uuid.UUID, status string, started, finished *time.Time) (dbsqlc.ReadingState, error) {
	var out dbsqlc.ReadingState
	p, err := s.principal(ctx, true)
	if err != nil {
		return out, err
	}
	if !statuses[status] || before(finished, started) {
		return out, ErrInvalid
	}
	if err := s.workExists(ctx, workID); err != nil {
		return out, err
	}
	err = s.change(ctx, p.UserID, func(q *dbsqlc.Queries) error {
		var err error
		switch status {
		case toRead:
			if err := q.RemoveOpenReading(ctx, dbsqlc.RemoveOpenReadingParams{UserID: p.UserID, WorkID: workID}); err != nil {
				return err
			}
			out, err = q.UpsertReadingState(ctx, dbsqlc.UpsertReadingStateParams{UserID: p.UserID, WorkID: workID, Status: status,
				StartedOn: started, FinishedOn: finished})
			return err
		case reading:
			err = start(ctx, q, p.UserID, workID, started)
		default:
			var kept bool
			if kept, err = finish(ctx, q, p.UserID, workID, status, started, finished); err == nil && kept {
				// An older reading was recorded beside the one in progress: the status stands.
				out, err = q.GetReadingState(ctx, dbsqlc.GetReadingStateParams{UserID: p.UserID, WorkID: workID})
				return err
			}
		}
		if err != nil {
			return err
		}
		out, err = follow(ctx, q, p.UserID, workID, status)
		return err
	})
	return out, err
}

// start keeps the reading in progress, or opens one.
func start(ctx context.Context, q *dbsqlc.Queries, userID, workID uuid.UUID, started *time.Time) error {
	open, err := q.OpenReading(ctx, dbsqlc.OpenReadingParams{UserID: userID, WorkID: workID})
	ok, err := found(err)
	if err != nil {
		return err
	}
	if ok {
		if started == nil {
			return nil
		}
		_, err = q.ChangeReading(ctx, dbsqlc.ChangeReadingParams{ID: open.ID, UserID: userID, Status: reading, StartedOn: started})
		return err
	}
	if started == nil {
		started = today()
	}
	_, err = q.InsertReading(ctx, dbsqlc.InsertReadingParams{UserID: userID, WorkID: workID, Status: reading, StartedOn: started})
	return err
}

// finish closes the reading in progress, or records a finished one unless it is already there.
// kept reports that a reading is still in progress: the date given was older than its start.
func finish(ctx context.Context, q *dbsqlc.Queries, userID, workID uuid.UUID, status string, started, finished *time.Time) (kept bool, err error) {
	open, err := q.OpenReading(ctx, dbsqlc.OpenReadingParams{UserID: userID, WorkID: workID})
	inProgress, err := found(err)
	if err != nil {
		return false, err
	}
	older := inProgress && started == nil && before(finished, open.StartedOn)
	closing := inProgress && !older
	if finished == nil && !closing {
		// Saying again what is already the case (a second tap, a sync replay) records nothing.
		state, err := q.GetReadingState(ctx, dbsqlc.GetReadingStateParams{UserID: userID, WorkID: workID})
		known, err := found(err)
		if err != nil {
			return false, err
		}
		if known && state.Status == status {
			_, err := q.LatestReading(ctx, dbsqlc.LatestReadingParams{UserID: userID, WorkID: workID, Status: status})
			if ok, err := found(err); err != nil || ok {
				return false, err
			}
		}
	}
	if finished == nil {
		finished = today()
	}
	if closing && started == nil {
		started = open.StartedOn
	}
	if before(finished, started) {
		return false, ErrInvalid
	}
	_, err = q.ReadingFinishedOn(ctx, dbsqlc.ReadingFinishedOnParams{UserID: userID, WorkID: workID, Status: status, FinishedOn: finished})
	duplicate, err := found(err)
	if err != nil {
		return false, err
	}
	switch {
	case duplicate && closing:
		err = q.RemoveReading(ctx, dbsqlc.RemoveReadingParams{ID: open.ID, UserID: userID})
	case duplicate:
	case closing:
		_, err = q.ChangeReading(ctx, dbsqlc.ChangeReadingParams{ID: open.ID, UserID: userID, Status: status,
			StartedOn: started, FinishedOn: finished})
	default:
		_, err = q.InsertReading(ctx, dbsqlc.InsertReadingParams{UserID: userID, WorkID: workID, Status: status,
			StartedOn: started, FinishedOn: finished})
	}
	return older, err
}

// ClearStatus removes the reading status of a work. A reading in progress goes with it; finished
// ones stay.
func (s *Service) ClearStatus(ctx context.Context, workID uuid.UUID) error {
	p, err := s.principal(ctx, true)
	if err != nil {
		return err
	}
	return s.change(ctx, p.UserID, func(q *dbsqlc.Queries) error {
		if err := q.RemoveOpenReading(ctx, dbsqlc.RemoveOpenReadingParams{UserID: p.UserID, WorkID: workID}); err != nil {
			return err
		}
		return q.DeleteReadingState(ctx, dbsqlc.DeleteReadingStateParams{UserID: p.UserID, WorkID: workID})
	})
}

// AddReading records a past reading by hand. The same status and finish date give the existing
// entry.
func (s *Service) AddReading(ctx context.Context, workID uuid.UUID, status string, started, finished *time.Time) (dbsqlc.Reading, error) {
	var out dbsqlc.Reading
	p, err := s.principal(ctx, true)
	if err != nil {
		return out, err
	}
	if (status != read && status != abandoned) || before(finished, started) {
		return out, ErrInvalid
	}
	if err := s.workExists(ctx, workID); err != nil {
		return out, err
	}
	err = s.change(ctx, p.UserID, func(q *dbsqlc.Queries) error {
		var err error
		out, err = q.ReadingFinishedOn(ctx, dbsqlc.ReadingFinishedOnParams{UserID: p.UserID, WorkID: workID, Status: status, FinishedOn: finished})
		if ok, err := found(err); err != nil || ok {
			return err
		}
		out, err = q.InsertReading(ctx, dbsqlc.InsertReadingParams{UserID: p.UserID, WorkID: workID, Status: status,
			StartedOn: started, FinishedOn: finished})
		if err != nil {
			return err
		}
		state, err := q.GetReadingState(ctx, dbsqlc.GetReadingStateParams{UserID: p.UserID, WorkID: workID})
		known, err := found(err)
		if err != nil || (known && state.Status != status) {
			return err
		}
		_, err = follow(ctx, q, p.UserID, workID, status)
		return err
	})
	return out, err
}

// withEntry runs fn on one of the caller's entries; anybody else's answers ErrNotFound.
func (s *Service) withEntry(ctx context.Context, id uuid.UUID, fn func(q *dbsqlc.Queries, userID uuid.UUID, e dbsqlc.Reading) error) error {
	p, err := s.principal(ctx, true)
	if err != nil {
		return err
	}
	key := dbsqlc.GetReadingParams{ID: id, UserID: p.UserID}
	_, err = s.q.GetReading(ctx, key) // not somebody else's, before taking any lock
	if ok, err := found(err); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	return s.change(ctx, p.UserID, func(q *dbsqlc.Queries) error {
		e, err := q.GetReading(ctx, key) // again, now that nothing else can change it
		if ok, err := found(err); err != nil {
			return err
		} else if !ok {
			return ErrNotFound
		}
		if err := fn(q, p.UserID, e); err != nil {
			return err
		}
		state, err := q.GetReadingState(ctx, dbsqlc.GetReadingStateParams{UserID: p.UserID, WorkID: e.WorkID})
		known, err := found(err)
		if err != nil || !known || state.Status != e.Status {
			return err
		}
		_, err = follow(ctx, q, p.UserID, e.WorkID, e.Status)
		return err
	})
}

// UpdateReading replaces the dates of an entry.
func (s *Service) UpdateReading(ctx context.Context, id uuid.UUID, started, finished *time.Time) (dbsqlc.Reading, error) {
	var out dbsqlc.Reading
	err := s.withEntry(ctx, id, func(q *dbsqlc.Queries, userID uuid.UUID, e dbsqlc.Reading) error {
		if before(finished, started) || (e.Status == reading && finished != nil) {
			return ErrInvalid
		}
		if e.Status != reading {
			same, err := q.ReadingFinishedOn(ctx, dbsqlc.ReadingFinishedOnParams{UserID: userID, WorkID: e.WorkID, Status: e.Status, FinishedOn: finished})
			if ok, err := found(err); err != nil {
				return err
			} else if ok && same.ID != e.ID {
				return ErrInvalid
			}
		}
		var err error
		out, err = q.ChangeReading(ctx, dbsqlc.ChangeReadingParams{ID: e.ID, UserID: userID, Status: e.Status,
			StartedOn: started, FinishedOn: finished})
		return err
	})
	return out, err
}

// DeleteReading removes an entry. Removing the last one behind the current status clears it.
func (s *Service) DeleteReading(ctx context.Context, id uuid.UUID) error {
	return s.withEntry(ctx, id, func(q *dbsqlc.Queries, userID uuid.UUID, e dbsqlc.Reading) error {
		return q.RemoveReading(ctx, dbsqlc.RemoveReadingParams{ID: e.ID, UserID: userID})
	})
}

// HistoryInput selects entries; zero values select everything.
type HistoryInput struct {
	Status string
	Year   int
	WorkID *uuid.UUID
	Cursor string
	Limit  int
}

// HistoryPage is one page, newest first.
type HistoryPage struct {
	Items      []Entry
	NextCursor string
}

type historyCursor struct {
	Day time.Time `json:"d"`
	ID  uuid.UUID `json:"i"`
}

// History lists the caller's readings.
func (s *Service) History(ctx context.Context, in HistoryInput) (HistoryPage, error) {
	var out HistoryPage
	p, err := s.principal(ctx, false)
	if err != nil {
		return out, err
	}
	if in.Status != "" && (!statuses[in.Status] || in.Status == toRead) {
		return out, ErrInvalid
	}
	after := historyCursor{Day: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), ID: uuid.Max}
	if in.Cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil || json.Unmarshal(b, &after) != nil {
			return out, ErrInvalid
		}
	}
	limit := in.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.q.ListReadings(ctx, dbsqlc.ListReadingsParams{UserID: p.UserID, Status: in.Status, Year: int32(in.Year), //nolint:gosec // bounded by the API
		WorkID: in.WorkID, BeforeDay: after.Day, BeforeID: after.ID, RowLimit: int32(limit + 1)}) //nolint:gosec // limit <= 201
	if err != nil {
		return out, fmt.Errorf("reading: history: %w", err)
	}
	out.Items = rows
	if len(rows) > limit {
		out.Items = rows[:limit]
		last := rows[limit-1]
		b, _ := json.Marshal(historyCursor{Day: last.SortDay, ID: last.ID})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return out, nil
}
