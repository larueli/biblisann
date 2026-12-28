package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// NameKind tells authors from series: both are records with spellings (ADR 0034).
type NameKind string

// The kinds of name records.
const (
	Authors NameKind = "authors"
	Series  NameKind = "series"
)

// Errors of the operations on names.
var (
	ErrNameTaken   = errors.New("another record has this name: merge the two instead")
	ErrCurrentName = errors.New("this is the name in use: rename the record first")
	ErrBusy        = errors.New("these books are being written to, try again in a moment")
)

const (
	maxNameBytes = 300 // the limit books put on a name (tooLong)
	maxPairs     = 100
)

// validText says whether PostgreSQL can take the text and it is not absurdly long.
func validText(s string, maxBytes int) bool {
	return len(s) <= maxBytes && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// NameRef is a record with a few of its books.
type NameRef struct {
	ID     uuid.UUID
	Name   string
	Books  int
	Titles []string
}

// NamePair is two records that may be the same. A has at least as many books as B.
type NamePair struct{ A, B NameRef }

// NameRecord is a record with the spellings that lead to it.
type NameRecord struct {
	NameRef
	Spellings []string
}

// NameMatch is a record proposed while typing.
type NameMatch struct {
	ID   uuid.UUID
	Name string
}

// SearchNames proposes existing names while typing. Administrators are offered every record;
// anyone else only those of books with a copy in one of the libraries given.
func (s *Service) SearchNames(ctx context.Context, kind NameKind, query string, libraries []uuid.UUID) ([]NameMatch, error) {
	if !validText(query, maxNameBytes) {
		return []NameMatch{}, nil
	}
	every := adminOnly(ctx) == nil
	if libraries == nil {
		libraries = []uuid.UUID{}
	}
	out := []NameMatch{}
	switch kind {
	case Authors:
		rows, err := s.q.SearchAuthors(ctx, dbsqlc.SearchAuthorsParams{Query: query, EveryRecord: every, Libraries: libraries})
		if err != nil {
			return nil, fmt.Errorf("catalog: search authors: %w", err)
		}
		for _, r := range rows {
			out = append(out, NameMatch{ID: r.ID, Name: r.Name})
		}
	case Series:
		rows, err := s.q.SearchSeries(ctx, dbsqlc.SearchSeriesParams{Query: query, EveryRecord: every, Libraries: libraries})
		if err != nil {
			return nil, fmt.Errorf("catalog: search series: %w", err)
		}
		for _, r := range rows {
			out = append(out, NameMatch{ID: r.ID, Name: r.Name})
		}
	default:
		return nil, ErrNotFound
	}
	return out, nil
}

// Duplicates lists the pairs of records that may be the same, the most used first.
func (s *Service) Duplicates(ctx context.Context, kind NameKind) ([]NamePair, error) {
	if err := adminOnly(ctx); err != nil {
		return nil, err
	}
	pairs, err := s.candidates(ctx, kind)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, 2*len(pairs))
	for _, p := range pairs {
		ids = append(ids, p[0], p[1])
	}
	refs, err := s.nameRefs(ctx, kind, ids)
	if err != nil {
		return nil, err
	}
	out := []NamePair{}
	for _, p := range pairs {
		a, okA := refs[p[0]]
		b, okB := refs[p[1]]
		if !okA || !okB { // removed since the candidates were computed
			continue
		}
		if b.Books > a.Books || (b.Books == a.Books && b.Name < a.Name) {
			a, b = b, a
		}
		out = append(out, NamePair{A: a, B: b})
	}
	slices.SortFunc(out, func(x, y NamePair) int {
		if n := (y.A.Books + y.B.Books) - (x.A.Books + x.B.Books); n != 0 {
			return n
		}
		return strings.Compare(x.A.Name+x.B.Name, y.A.Name+y.B.Name)
	})
	return out, nil
}

// candidates returns the pairs to show. The search compares every name: it is given a time limit.
func (s *Service) candidates(ctx context.Context, kind NameKind) ([][2]uuid.UUID, error) {
	if kind != Authors && kind != Series {
		return nil, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LimitStatementTime(ctx); err != nil {
		return nil, fmt.Errorf("catalog: time limit: %w", err)
	}
	var pairs [][2]uuid.UUID
	if kind == Authors {
		rows, err := q.AuthorCandidates(ctx, maxPairs)
		if err != nil {
			return nil, fmt.Errorf("catalog: author candidates: %w", err)
		}
		for _, r := range rows {
			pairs = append(pairs, [2]uuid.UUID{r.Low, r.High})
		}
	} else {
		rows, err := q.SeriesCandidates(ctx, maxPairs)
		if err != nil {
			return nil, fmt.Errorf("catalog: series candidates: %w", err)
		}
		for _, r := range rows {
			pairs = append(pairs, [2]uuid.UUID{r.Low, r.High})
		}
	}
	// End the transaction, and the limit with it: a nested one would keep it.
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("catalog: commit: %w", err)
	}
	return pairs, nil
}

func (s *Service) nameRefs(ctx context.Context, kind NameKind, ids []uuid.UUID) (map[uuid.UUID]NameRef, error) {
	out := map[uuid.UUID]NameRef{}
	if kind == Authors {
		rows, err := s.q.AuthorRefs(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("catalog: authors: %w", err)
		}
		for _, r := range rows {
			out[r.ID] = NameRef{ID: r.ID, Name: r.Name, Books: int(r.Books), Titles: r.Titles}
		}
		return out, nil
	}
	rows, err := s.q.SeriesRefs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalog: series: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = NameRef{ID: r.ID, Name: r.Name, Books: int(r.Books), Titles: r.Titles}
	}
	return out, nil
}

// NameRecord returns a record and its spellings.
func (s *Service) NameRecord(ctx context.Context, kind NameKind, id uuid.UUID) (NameRecord, error) {
	var out NameRecord
	if err := adminOnly(ctx); err != nil {
		return out, err
	}
	if kind != Authors && kind != Series {
		return out, ErrNotFound
	}
	refs, err := s.nameRefs(ctx, kind, []uuid.UUID{id})
	if err != nil {
		return out, err
	}
	ref, ok := refs[id]
	if !ok {
		return out, ErrNotFound
	}
	out.NameRef = ref
	if kind == Authors {
		out.Spellings, err = s.q.AuthorSpellings(ctx, id)
	} else {
		out.Spellings, err = s.q.SeriesSpellings(ctx, id)
	}
	if err != nil {
		return out, fmt.Errorf("catalog: spellings: %w", err)
	}
	return out, nil
}

// Dismiss records that two records are not the same: they are not suggested again.
func (s *Service) Dismiss(ctx context.Context, kind NameKind, a, b uuid.UUID) error {
	return s.changeNames(ctx, "dismiss", kind, []uuid.UUID{a, b}, false, func(q *dbsqlc.Queries) error {
		if kind == Authors {
			return q.DismissAuthors(ctx, dbsqlc.DismissAuthorsParams{A: a, B: b})
		}
		return q.DismissSeries(ctx, dbsqlc.DismissSeriesParams{A: a, B: b})
	})
}

// Merge moves the books and spellings of other to keep, rewrites the name everywhere it is
// written, and removes other. It cannot be undone.
func (s *Service) Merge(ctx context.Context, kind NameKind, keep, other uuid.UUID) error {
	return s.changeNames(ctx, "merge", kind, []uuid.UUID{keep, other}, true, func(q *dbsqlc.Queries) error {
		// Read again now that both records are locked: a book added meanwhile is included.
		editions, err := lockEditions(ctx, q, kind, []uuid.UUID{keep, other})
		if err != nil {
			return err
		}
		if kind == Authors {
			return errors.Join(
				q.MoveAuthorNames(ctx, dbsqlc.MoveAuthorNamesParams{Keep: keep, Other: other}),
				q.MoveAuthorDismissals(ctx, dbsqlc.MoveAuthorDismissalsParams{Keep: keep, Other: other}),
				q.MoveAuthorLabels(ctx, dbsqlc.MoveAuthorLabelsParams{Keep: keep, Other: other}),
				q.DropAuthorLabels(ctx, other),
				q.MoveAuthorContributions(ctx, dbsqlc.MoveAuthorContributionsParams{Keep: keep, Other: other}),
				q.DropAuthorContributions(ctx, other),
				respell(ctx, q, kind, keep),
				q.LinkEditions(ctx, editions),
				q.DeleteAuthor(ctx, other))
		}
		return errors.Join(
			q.MoveSeriesNames(ctx, dbsqlc.MoveSeriesNamesParams{Keep: keep, Other: other}),
			q.MoveSeriesDismissals(ctx, dbsqlc.MoveSeriesDismissalsParams{Keep: keep, Other: other}),
			q.MoveSeriesLabels(ctx, dbsqlc.MoveSeriesLabelsParams{Keep: keep, Other: other}),
			q.DropSeriesLabels(ctx, other),
			respell(ctx, q, kind, keep),
			q.LinkEditions(ctx, editions),
			q.DeleteSeries(ctx, other))
	})
}

// Rename changes the name a record shows. The previous one stays a spelling of it.
func (s *Service) Rename(ctx context.Context, kind NameKind, id uuid.UUID, name string) error {
	if err := adminOnly(ctx); err != nil {
		return err
	}
	if !validText(name, 2*maxNameBytes) {
		return ErrInvalidEdition
	}
	var err error
	if kind == Authors {
		name, err = s.q.DisplayAuthorName(ctx, name)
	} else {
		name, err = s.q.DisplaySeriesName(ctx, name)
	}
	if err != nil {
		return fmt.Errorf("catalog: clean name: %w", err)
	}
	if name == "" || len(name) > maxNameBytes {
		return ErrInvalidEdition
	}
	return s.changeNames(ctx, "rename", kind, []uuid.UUID{id}, true, func(q *dbsqlc.Queries) error {
		editions, err := lockEditions(ctx, q, kind, []uuid.UUID{id})
		if err != nil {
			return err
		}
		var rows int64
		if kind == Authors {
			rows, err = q.PutAuthorSpelling(ctx, dbsqlc.PutAuthorSpellingParams{ID: id, Name: name})
		} else {
			rows, err = q.PutSeriesSpelling(ctx, dbsqlc.PutSeriesSpellingParams{ID: id, Name: name})
		}
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrNameTaken
		}
		if kind == Authors {
			err = q.SetAuthorName(ctx, dbsqlc.SetAuthorNameParams{ID: id, Name: name})
		} else {
			err = q.SetSeriesName(ctx, dbsqlc.SetSeriesNameParams{ID: id, Name: name})
		}
		if err != nil {
			return err
		}
		// Last, so that the change numbers it takes are committed at once.
		return errors.Join(respell(ctx, q, kind, id), q.LinkEditions(ctx, editions))
	})
}

// RemoveSpelling forgets a spelling. It only affects books added afterwards.
func (s *Service) RemoveSpelling(ctx context.Context, kind NameKind, id uuid.UUID, spelling string) error {
	if !validText(spelling, 4*maxNameBytes) {
		return ErrInvalidEdition
	}
	return s.changeNames(ctx, "remove spelling", kind, []uuid.UUID{id}, false, func(q *dbsqlc.Queries) error {
		var current bool
		var rows int64
		var err error
		if kind == Authors {
			current, err = q.IsCurrentAuthorSpelling(ctx, dbsqlc.IsCurrentAuthorSpellingParams{ID: id, Name: spelling})
		} else {
			current, err = q.IsCurrentSeriesSpelling(ctx, dbsqlc.IsCurrentSeriesSpellingParams{ID: id, Name: spelling})
		}
		if err != nil {
			return err
		}
		if current {
			return ErrCurrentName
		}
		if kind == Authors {
			rows, err = q.RemoveAuthorSpelling(ctx, dbsqlc.RemoveAuthorSpellingParams{ID: id, Name: spelling})
		} else {
			rows, err = q.RemoveSeriesSpelling(ctx, dbsqlc.RemoveSeriesSpellingParams{ID: id, Name: spelling})
		}
		if err == nil && rows == 0 {
			return ErrNotFound
		}
		return err
	})
}

// changeNames runs an administrator's change in one transaction, with the records locked: a writer
// linking one of them waits. A change that rewrites books locks them first, as a manual edit does.
// Rather than wait behind a long writer and risk a deadlock that would undo its work, it gives up
// with ErrBusy.
func (s *Service) changeNames(ctx context.Context, op string, kind NameKind, ids []uuid.UUID, books bool,
	change func(*dbsqlc.Queries) error,
) error {
	if err := adminOnly(ctx); err != nil {
		return err
	}
	if kind != Authors && kind != Series {
		return ErrNotFound
	}
	if len(slices.Compact(slices.Clone(ids))) != len(ids) { // a record with itself
		return ErrInvalidEdition
	}
	err := s.inNameTx(ctx, kind, ids, books, change)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "55P03" || pg.Code == "40P01") { // lock timeout, deadlock
		return ErrBusy
	}
	if err == nil { // these cannot be undone: leave a trace, without the names
		p, _ := authz.From(ctx)
		s.log.InfoContext(ctx, "catalog names changed", "operation", op, "kind", kind, "records", ids, "user_id", p.UserID)
	}
	return err
}

func (s *Service) inNameTx(ctx context.Context, kind NameKind, ids []uuid.UUID, books bool, change func(*dbsqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("catalog: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LimitLockWait(ctx); err != nil {
		return fmt.Errorf("catalog: lock limit: %w", err)
	}
	if books {
		if _, err := lockEditions(ctx, q, kind, ids); err != nil {
			return err
		}
	}
	found, err := lockRecords(ctx, q, kind, ids, books)
	if err != nil {
		return fmt.Errorf("catalog: lock names: %w", err)
	}
	if found != len(ids) {
		return ErrNotFound
	}
	if err := change(q); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("catalog: commit: %w", err)
	}
	return nil
}

// lockRecords locks the records and says how many exist. Removing one needs the strongest lock.
func lockRecords(ctx context.Context, q *dbsqlc.Queries, kind NameKind, ids []uuid.UUID, books bool) (int, error) {
	switch {
	case kind == Authors && books:
		rows, err := q.LockAuthors(ctx, ids)
		return len(rows), err
	case kind == Authors:
		rows, err := q.HoldAuthors(ctx, ids)
		return len(rows), err
	case books:
		rows, err := q.LockSeries(ctx, ids)
		return len(rows), err
	}
	rows, err := q.HoldSeries(ctx, ids)
	return len(rows), err
}

func lockEditions(ctx context.Context, q *dbsqlc.Queries, kind NameKind, ids []uuid.UUID) ([]uuid.UUID, error) {
	var editions []uuid.UUID
	var err error
	if kind == Authors {
		editions, err = q.LockAuthorEditions(ctx, ids)
	} else {
		editions, err = q.LockSeriesEditions(ctx, ids)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("catalog: lock editions: %w", err)
	}
	return editions, nil
}

// respell rewrites the names kept outside editions.
func respell(ctx context.Context, q *dbsqlc.Queries, kind NameKind, id uuid.UUID) error {
	if kind == Series {
		return q.RespellListItemsOfSeries(ctx, id)
	}
	if err := q.RespellWorksOfAuthor(ctx, id); err != nil {
		return err
	}
	return q.RespellListItemsOfAuthor(ctx, id)
}

// SimilarNewNames lists the names a freshly added edition brought that look like existing ones.
// Callers decide who is told.
func (s *Service) SimilarNewNames(ctx context.Context, editionID uuid.UUID) ([]string, error) {
	names, err := s.q.SimilarNewNames(ctx, editionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: similar names: %w", err)
	}
	return names, nil
}
