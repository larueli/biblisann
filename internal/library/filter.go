package library

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/larueli/biblisann/internal/authz"
)

// Filter narrows the copies a listing returns.
type Filter func(*filter)

type filter struct{ label *uuid.UUID }

// WithLabel keeps the books carrying a label, themselves or through their author or series.
func WithLabel(id uuid.UUID) Filter {
	return func(f *filter) { f.label = &id }
}

// filter collects the filters and checks that the label is one the caller may use in this library:
// their own, or one the library shares. Any other does not exist.
func (s *Service) filter(ctx context.Context, libraryID uuid.UUID, filters []Filter) (filter, error) {
	var f filter
	for _, apply := range filters {
		apply(&f)
	}
	if f.label == nil {
		return f, nil
	}
	p, err := authz.From(ctx)
	if err != nil {
		return f, err
	}
	l, err := s.q.GetLabel(ctx, *f.label)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, authz.ErrNotFound
	}
	if err != nil {
		return f, fmt.Errorf("library: label: %w", err)
	}
	if (l.OwnerID != nil && *l.OwnerID == p.UserID) || (l.LibraryID != nil && *l.LibraryID == libraryID) {
		return f, nil
	}
	return f, authz.ErrNotFound
}
