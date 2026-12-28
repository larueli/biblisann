package library

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// topStats bounds each ranking.
const topStats = 10

// Count is how many copies share something: an author, a series, a publisher and so on.
type Count struct {
	ID     *uuid.UUID // nil for what is not a record, such as a publisher
	Name   string
	Copies int64
}

// Value is what was paid, for the copies priced in one currency.
type Value struct {
	Currency string
	Cents    int64
	Copies   int64
}

// Stats are the figures about one library.
type Stats struct {
	Copies   int64
	Unpriced int64
	Values   []Value
	Authors  []Count
	Series   []Count
	// Publishers are grouped by their exact spelling: they are not records.
	Publishers []Count
	Formats    []Count
	Labels     []Count
}

// Stats counts the copies of a library for anyone who may read it.
func (s *Service) Stats(ctx context.Context, libraryID uuid.UUID) (Stats, error) {
	var out Stats
	p, err := s.Require(ctx, nil, libraryID, authz.RoleRead)
	if err != nil {
		return out, err
	}
	values, err := s.q.StatsValues(ctx, libraryID)
	if err != nil {
		return out, fmt.Errorf("library: stats values: %w", err)
	}
	for _, v := range values {
		out.Copies += v.Copies
		if v.Currency == "" {
			out.Unpriced = v.Copies
			continue
		}
		out.Values = append(out.Values, Value(v))
	}
	authors, err := s.q.StatsAuthors(ctx, dbsqlc.StatsAuthorsParams{LibraryID: libraryID, MaxRows: topStats})
	if err != nil {
		return out, fmt.Errorf("library: stats authors: %w", err)
	}
	for _, r := range authors {
		out.Authors = append(out.Authors, Count{ID: &r.ID, Name: r.Name, Copies: r.Copies})
	}
	series, err := s.q.StatsSeries(ctx, dbsqlc.StatsSeriesParams{LibraryID: libraryID, MaxRows: topStats})
	if err != nil {
		return out, fmt.Errorf("library: stats series: %w", err)
	}
	for _, r := range series {
		out.Series = append(out.Series, Count{ID: &r.ID, Name: r.Name, Copies: r.Copies})
	}
	publishers, err := s.q.StatsPublishers(ctx, dbsqlc.StatsPublishersParams{LibraryID: libraryID, MaxRows: topStats})
	if err != nil {
		return out, fmt.Errorf("library: stats publishers: %w", err)
	}
	for _, r := range publishers {
		out.Publishers = append(out.Publishers, Count{Name: r.Name, Copies: r.Copies})
	}
	formats, err := s.q.StatsFormats(ctx, libraryID)
	if err != nil {
		return out, fmt.Errorf("library: stats formats: %w", err)
	}
	for _, r := range formats {
		out.Formats = append(out.Formats, Count{Name: r.Name, Copies: r.Copies})
	}
	labels, err := s.q.StatsLabels(ctx, dbsqlc.StatsLabelsParams{LibraryID: libraryID, UserID: p.UserID, MaxRows: topStats})
	if err != nil {
		return out, fmt.Errorf("library: stats labels: %w", err)
	}
	for _, r := range labels {
		out.Labels = append(out.Labels, Count{ID: &r.ID, Name: r.Name, Copies: r.Copies})
	}
	return out, nil
}
