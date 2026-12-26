package library

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// Orders of a listing. The zero Sort picks the natural one: best match for a search, shelf order
// (series) in a place, newest first otherwise.
const (
	SortAdded     = "added"
	SortTitle     = "title"
	SortAuthor    = "author"
	SortSeries    = "series"
	sortRelevance = "relevance"
	maxOffset     = 1_000_000
)

var (
	sorts    = []string{SortAdded, SortTitle, SortAuthor, SortSeries, sortRelevance}
	statuses = []string{"to_read", "reading", "read", "abandoned", "none"}
)

// Query narrows and orders the copies of a library. Every field is optional.
type Query struct {
	Text     string
	Place    *uuid.UUID // only the copies standing exactly there
	Unplaced bool       // only the copies that have no place
	ToCheck  bool       // only the copies added by title and not confirmed yet
	Label    *uuid.UUID // the book, its series or one of its authors carries it
	Author   *uuid.UUID
	Status   string // the caller's reading status, or "none"
	Sort     string
	Cursor   string
	Limit    int
}

// InstancePage is one page of a library listing.
type InstancePage struct {
	Items      []dbsqlc.FindInstancesRow
	NextCursor string
}

// Find lists the copies of a library that match a query, page by page.
func (s *Service) Find(ctx context.Context, libraryID uuid.UUID, q Query) (InstancePage, error) {
	if _, err := s.Require(ctx, nil, libraryID, authz.RoleRead); err != nil {
		return InstancePage{}, err
	}
	p, err := authz.From(ctx)
	if err != nil {
		return InstancePage{}, err
	}
	q.Text = strings.TrimSpace(q.Text)
	if q.Sort == "" {
		switch {
		case q.Text != "":
			q.Sort = sortRelevance
		case q.Place != nil || q.Unplaced:
			q.Sort = SortSeries
		default:
			q.Sort = SortAdded
		}
	}
	if len(q.Text) > 200 || !slices.Contains(sorts, q.Sort) || (q.Status != "" && !slices.Contains(statuses, q.Status)) {
		return InstancePage{}, ErrInvalid
	}
	c, err := decodeCursor(q.Cursor)
	if err != nil {
		return InstancePage{}, err
	}
	if q.Place != nil {
		if pl, err := s.q.GetPlace(ctx, *q.Place); err != nil || pl.LibraryID != libraryID {
			return InstancePage{}, ErrNotFound
		}
	}
	if q.Label != nil {
		if err := s.usableLabel(ctx, p.UserID, libraryID, *q.Label); err != nil {
			return InstancePage{}, err
		}
	}
	limit := clampLimit(q.Limit)
	rows, err := s.q.FindInstances(ctx, dbsqlc.FindInstancesParams{LibraryID: libraryID, Before: c.T, BeforeID: c.ID,
		Text: q.Text, PlaceID: q.Place, Unplaced: q.Unplaced, ToCheck: q.ToCheck, LabelID: q.Label, AuthorID: q.Author, Status: q.Status,
		UserID: p.UserID, Sort: q.Sort, MaxRows: int32(limit + 1), Skip: int32(c.Offset)})
	if err != nil {
		return InstancePage{}, fmt.Errorf("library: list: %w", err)
	}
	page := InstancePage{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		next := cursor{T: c.T, ID: c.ID, Offset: c.Offset + limit}
		if q.Sort == SortAdded {
			// Newest first stays stable while books are added: it pages by position in time.
			next = cursor{T: rows[limit-1].CreatedAt, ID: rows[limit-1].ID}
		}
		page.NextCursor = encodeCursor(next)
	}
	return page, nil
}

// usableLabel checks that a label is the caller's own, or one this library shares. Any other does
// not exist.
func (s *Service) usableLabel(ctx context.Context, userID, libraryID, id uuid.UUID) error {
	l, err := s.q.GetLabel(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("library: label: %w", err)
	}
	if (l.OwnerID != nil && *l.OwnerID == userID) || (l.LibraryID != nil && *l.LibraryID == libraryID) {
		return nil
	}
	return authz.ErrNotFound
}

// ListInstances lists copies, newest first, with cursor pagination.
func (s *Service) ListInstances(ctx context.Context, libraryID uuid.UUID, cur string, limit int) (InstancePage, error) {
	return s.Find(ctx, libraryID, Query{Cursor: cur, Limit: limit})
}

// SearchInstances searches the copies of one library by title, author, publisher or ISBN. The
// text is accent- and case-insensitive; typos are tolerated through trigram matching.
func (s *Service) SearchInstances(ctx context.Context, libraryID uuid.UUID, text string, limit int) ([]dbsqlc.FindInstancesRow, error) {
	if strings.TrimSpace(text) == "" {
		return nil, ErrInvalid
	}
	page, err := s.Find(ctx, libraryID, Query{Text: text, Limit: limit})
	return page.Items, err
}

// ListInstancesInPlace returns the copies standing exactly in a place (placeID nil: copies with no
// place), in shelf order: by series and volume, then title.
func (s *Service) ListInstancesInPlace(ctx context.Context, libraryID uuid.UUID, placeID *uuid.UUID, limit int) ([]dbsqlc.FindInstancesRow, error) {
	page, err := s.Find(ctx, libraryID, Query{Place: placeID, Unplaced: placeID == nil, Limit: limit})
	return page.Items, err
}
