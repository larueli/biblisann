package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
)

type nameMatchBody struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type nameRefBody struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Books  int       `json:"books" doc:"Books of the shared catalog under this record."`
	Titles []string  `json:"titles" nullable:"false" doc:"Some of them."`
}

type namePairBody struct {
	A nameRefBody `json:"a" doc:"The record with the most books."`
	B nameRefBody `json:"b"`
}

type nameRecordBody struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Books     int       `json:"books"`
	Titles    []string  `json:"titles" nullable:"false"`
	Spellings []string  `json:"spellings" nullable:"false" doc:"Spellings that lead to this record."`
}

func toNameRef(r catalog.NameRef) nameRefBody {
	return nameRefBody{ID: r.ID, Name: r.Name, Books: r.Books, Titles: nonNil(r.Titles)}
}

type nameQuery struct {
	Q string `query:"q" maxLength:"300" doc:"Part of the name."`
}

// NamePath is the record a request is about. Exported: an unexported embedded type would be left out
// of the API description.
type NamePath struct {
	Kind string    `path:"kind" enum:"authors,series"`
	ID   uuid.UUID `path:"id"`
}

type otherRecord struct {
	NamePath
	Body struct {
		OtherID uuid.UUID `json:"other_id"`
	}
}

func (s *Server) registerNames(a huma.API) {
	for kind, path := range map[catalog.NameKind]string{catalog.Authors: "/v1/authors", catalog.Series: "/v1/series"} {
		Register(a, huma.Operation{OperationID: "search-" + string(kind), Method: http.MethodGet, Path: path,
			Summary:     "Propose existing " + string(kind) + " while typing",
			Description: "Administrators are offered every record; others only those of books with a copy in a library they can read.",
			Tags:        []string{"catalog"}}, PermAuthenticated,
			func(ctx context.Context, in *nameQuery) (*struct{ Body []nameMatchBody }, error) {
				libs, err := s.Library.ListLibraries(ctx)
				if err != nil {
					return nil, mapError(s.Log, err)
				}
				var readable []uuid.UUID
				for _, l := range libs {
					if _, err := s.Library.RequirePerm(ctx, nil, l.ID, authz.PermRead); err == nil {
						readable = append(readable, l.ID)
					}
				}
				found, err := s.Catalog.SearchNames(ctx, kind, in.Q, readable)
				if err != nil {
					return nil, mapError(s.Log, err)
				}
				out := make([]nameMatchBody, len(found))
				for i, m := range found {
					out[i] = nameMatchBody{ID: m.ID, Name: m.Name}
				}
				return &struct{ Body []nameMatchBody }{out}, nil
			})
	}

	// ---- the catalog is shared by every library: instance administrators only
	const base = "/v1/admin/names/{kind}"
	Register(a, huma.Operation{OperationID: "list-duplicate-names", Method: http.MethodGet, Path: base + "/duplicates",
		Summary: "Authors or series that may be the same (administrators)", Tags: []string{"catalog"}, Errors: []int{404}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			Kind string `path:"kind" enum:"authors,series"`
		}) (*struct{ Body []namePairBody }, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			pairs, err := s.Catalog.Duplicates(ctx, catalog.NameKind(in.Kind))
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := make([]namePairBody, len(pairs))
			for i, p := range pairs {
				out[i] = namePairBody{A: toNameRef(p.A), B: toNameRef(p.B)}
			}
			return &struct{ Body []namePairBody }{out}, nil
		})
	Register(a, huma.Operation{OperationID: "get-name-record", Method: http.MethodGet, Path: base + "/{id}",
		Summary: "An author or series and its spellings (administrators)", Tags: []string{"catalog"}, Errors: []int{404}}, PermInstanceAdmin,
		func(ctx context.Context, in *NamePath) (*struct{ Body nameRecordBody }, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			r, err := s.Catalog.NameRecord(ctx, catalog.NameKind(in.Kind), in.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body nameRecordBody }{nameRecordBody{ID: r.ID, Name: r.Name, Books: r.Books,
				Titles: nonNil(r.Titles), Spellings: nonNil(r.Spellings)}}, nil
		})
	Register(a, huma.Operation{OperationID: "rename-name-record", Method: http.MethodPatch, Path: base + "/{id}",
		Summary:     "Rename an author or series in every library (administrators)",
		Description: "409 when another record has that name: merge the two instead.",
		Tags:        []string{"catalog"}, DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 422}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			NamePath
			Body struct {
				Name string `json:"name" minLength:"1" maxLength:"300"`
			}
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			return nil, mapError(s.Log, s.Catalog.Rename(ctx, catalog.NameKind(in.Kind), in.ID, in.Body.Name))
		})
	Register(a, huma.Operation{OperationID: "merge-name-records", Method: http.MethodPost, Path: base + "/{id}/merge",
		Summary:     "Merge another record into this one, in every library (administrators)",
		Description: "Books and spellings move to this record and the other one is removed. It cannot be undone. 409 while an import or another write holds these books: try again.",
		Tags:        []string{"catalog"}, DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 422}}, PermInstanceAdmin,
		func(ctx context.Context, in *otherRecord) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			return nil, mapError(s.Log, s.Catalog.Merge(ctx, catalog.NameKind(in.Kind), in.ID, in.Body.OtherID))
		})
	Register(a, huma.Operation{OperationID: "dismiss-duplicate-names", Method: http.MethodPost, Path: base + "/{id}/not-same",
		Summary: "These two are not the same: do not suggest them again (administrators)",
		Tags:    []string{"catalog"}, DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 422}}, PermInstanceAdmin,
		func(ctx context.Context, in *otherRecord) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			return nil, mapError(s.Log, s.Catalog.Dismiss(ctx, catalog.NameKind(in.Kind), in.ID, in.Body.OtherID))
		})
	Register(a, huma.Operation{OperationID: "remove-name-spelling", Method: http.MethodDelete, Path: base + "/{id}/spellings",
		Summary: "Forget a spelling: it affects books added afterwards only (administrators)",
		Tags:    []string{"catalog"}, DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 422}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			NamePath
			Name string `query:"name" required:"true" maxLength:"600"`
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			return nil, mapError(s.Log, s.Catalog.RemoveSpelling(ctx, catalog.NameKind(in.Kind), in.ID, in.Name))
		})
}
