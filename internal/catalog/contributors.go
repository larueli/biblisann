package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/providers"
)

const maxContributors = 50

func validContributors(list []providers.Contributor) bool {
	return len(list) <= maxContributors && !slices.ContainsFunc(list, func(c providers.Contributor) bool {
		label := strings.TrimSpace(c.Label)
		return strings.TrimSpace(c.Name) == "" || !validText(c.Name, maxNameBytes) || !validText(label, 100) ||
			!slices.Contains(providers.Roles, c.Role) || (c.Role == "other") != (label != "")
	})
}

// saveContributors replaces who took part in an edition. The people are author records (ADR 0040),
// created when the name is new.
func saveContributors(ctx context.Context, q *dbsqlc.Queries, editionID uuid.UUID, list []providers.Contributor) error {
	names := make([]string, len(list))
	for i, c := range list {
		names[i] = strings.TrimSpace(c.Name)
	}
	if len(names) > 0 {
		if _, err := q.ResolveAuthors(ctx, names); err != nil {
			return fmt.Errorf("catalog: contributors: %w", err)
		}
	}
	if err := q.DeleteEditionContributors(ctx, editionID); err != nil {
		return fmt.Errorf("catalog: contributors: %w", err)
	}
	for i, c := range list {
		if err := q.AddEditionContributor(ctx, dbsqlc.AddEditionContributorParams{EditionID: editionID, Position: int32(i), //nolint:gosec // at most 50
			Name: names[i], Role: c.Role, Label: strings.TrimSpace(c.Label)}); err != nil {
			return fmt.Errorf("catalog: add contributor: %w", err)
		}
	}
	return nil
}

// Contributors lists who took part in an edition besides its authors, under their records' names.
func (s *Service) Contributors(ctx context.Context, editionID uuid.UUID) ([]dbsqlc.ListEditionContributorsRow, error) {
	rows, err := s.q.ListEditionContributors(ctx, editionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: contributors: %w", err)
	}
	return rows, nil
}
