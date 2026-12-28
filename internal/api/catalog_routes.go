package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/jobs"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/providers"
	"github.com/larueli/biblisann/internal/scan"
	"github.com/larueli/biblisann/internal/storage"
)

type contributorBody struct {
	Name  string `json:"name" minLength:"1" maxLength:"300"`
	Role  string `json:"role" enum:"translator,illustrator,colorist,cover_artist,preface,editor,other"`
	Label string `json:"label,omitempty" maxLength:"100" doc:"What they did, for the role other (required then, refused otherwise)."`
}

func toContributors(in []contributorBody) []providers.Contributor {
	out := make([]providers.Contributor, len(in))
	for i, c := range in {
		out[i] = providers.Contributor{Name: c.Name, Role: c.Role, Label: c.Label}
	}
	return out
}

func draftPrice(p providers.Price) *priceBody {
	if p.Currency == "" {
		return nil
	}
	return toPrice(&p.Cents, &p.Currency)
}

type editionBody struct {
	ID            uuid.UUID                     `json:"id"`
	WorkID        uuid.UUID                     `json:"work_id"`
	ISBN13        *string                       `json:"isbn13,omitempty"`
	ISBN10        *string                       `json:"isbn10,omitempty"`
	Title         string                        `json:"title"`
	Subtitle      string                        `json:"subtitle,omitempty"`
	Authors       []string                      `json:"authors" nullable:"false"`
	Publisher     string                        `json:"publisher,omitempty"`
	PublishedYear *int32                        `json:"published_year,omitempty"`
	Month         *int16                        `json:"published_month,omitempty"`
	Day           *int16                        `json:"published_day,omitempty"`
	Language      string                        `json:"language,omitempty"`
	Pages         *int32                        `json:"pages,omitempty"`
	Description   string                        `json:"description,omitempty" doc:"Provider text: untrusted."`
	SeriesName    string                        `json:"series_name,omitempty"`
	SeriesPos     *float64                      `json:"series_position,omitempty"`
	CoverURL      string                        `json:"cover_url,omitempty"`
	Provenance    map[string]catalog.Provenance `json:"provenance"`
	LockedFields  []string                      `json:"locked_fields" nullable:"false" doc:"Fields edited by hand: provider refreshes never overwrite them."`
	SyncExcluded  bool                          `json:"sync_excluded" doc:"True: provider refreshes skip this edition."`
	SyncStatus    string                        `json:"sync_status,omitempty" enum:"updated,not_found,no_isbn,skipped" doc:"Result of the last provider refresh: updated, not_found (no provider knows the ISBN), no_isbn (nothing to look up), or skipped (no providers permitted)."`
	SyncedAt      *time.Time                    `json:"synced_at,omitempty"`
	AuthorRecords []editionAuthorBody           `json:"author_records,omitempty" doc:"The author records of the edition, in order. Only when one edition is read."`
	Contributors  []contributorBody             `json:"contributors,omitempty" doc:"Translators, illustrators and others. Only when one edition is read."`
	ListPrice     *priceBody                    `json:"list_price,omitempty" doc:"The publisher's price, not what was paid for a copy."`
	SeriesID      *uuid.UUID                    `json:"series_id,omitempty" doc:"Only when one edition is read."`
}

type editionAuthorBody struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func toEditionBody(e dbsqlc.Edition) editionBody {
	b := editionBody{ID: e.ID, WorkID: e.WorkID, ISBN13: e.Isbn13, ISBN10: e.Isbn10, Title: e.Title, Subtitle: e.Subtitle,
		Authors: nonNil(e.Authors), Publisher: e.Publisher, PublishedYear: e.PublishedYear, ListPrice: toPrice(e.ListPriceCents, e.ListPriceCurrency), Month: e.PublishedMonth, Day: e.PublishedDay, Language: e.Language, Pages: e.Pages,
		Description: e.Description, SeriesName: e.SeriesName, SeriesPos: e.SeriesPosition, Provenance: map[string]catalog.Provenance{},
		LockedFields: nonNil(e.LockedFields), SyncExcluded: e.SyncExcluded, SyncStatus: e.SyncStatus, SyncedAt: e.SyncedAt}
	if e.CoverID != nil {
		b.CoverURL = "/v1/covers/" + e.CoverID.String()
	}
	_ = json.Unmarshal(e.Provenance, &b.Provenance)
	return b
}

type ownedBody struct {
	InstanceID  uuid.UUID `json:"instance_id"`
	LibraryID   uuid.UUID `json:"library_id"`
	LibraryName string    `json:"library_name"`
	EditionID   uuid.UUID `json:"edition_id"`
	Title       string    `json:"title"`
	SameEdition bool      `json:"same_edition" doc:"false means another edition of the same work."`
}

func toOwned(m []library.OwnedMatch) []ownedBody {
	out := make([]ownedBody, len(m)) // never nil: the JSON array is never null
	for i, o := range m {
		out[i] = ownedBody{o.InstanceID, o.LibraryID, o.LibraryName, o.EditionID, o.Title, o.SameEdition}
	}
	return out
}

type draftBody struct {
	ISBN13      string                        `json:"isbn13"`
	ISBN10      string                        `json:"isbn10,omitempty"`
	Title       string                        `json:"title"`
	Subtitle    string                        `json:"subtitle,omitempty"`
	Authors     []string                      `json:"authors" nullable:"false"`
	Publisher   string                        `json:"publisher,omitempty"`
	Year        int                           `json:"published_year,omitempty"`
	Month       int                           `json:"published_month,omitempty"`
	Day         int                           `json:"published_day,omitempty"`
	Language    string                        `json:"language,omitempty"`
	Pages       int                           `json:"pages,omitempty"`
	Description string                        `json:"description,omitempty" doc:"Provider text: untrusted."`
	Series      string                        `json:"series_name,omitempty"`
	Provenance  map[string]catalog.Provenance `json:"provenance"`

	Contributors []providers.Contributor `json:"contributors,omitempty"`
	ListPrice    *priceBody              `json:"list_price,omitempty"`
}

func toDraftBody(d *catalog.Draft) *draftBody {
	if d == nil {
		return nil
	}
	return &draftBody{d.ISBN13, d.ISBN10, d.Title, d.Subtitle, nonNil(d.Authors), d.Publisher, d.Year, d.Month, d.Day, d.Language, d.Pages,
		d.Description, d.Series, d.Provenance, d.Contributors, draftPrice(d.ListPrice)}
}

type lookupBody struct {
	ISBN13  string            `json:"isbn13"`
	Source  string            `json:"source" enum:"catalog,providers,none" doc:"catalog: already known locally, no external request was made."`
	Edition *editionBody      `json:"edition,omitempty"`
	Draft   *draftBody        `json:"draft,omitempty"`
	Errors  map[string]string `json:"provider_errors,omitempty"`
	Owned   []ownedBody       `json:"owned" doc:"Copies I already own: same edition or another edition of the same work."`
}

func settingsFrom(raw []byte) *catalog.LookupSettings { return scan.SettingsFrom(raw) }

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) registerCatalog(a huma.API) {
	Register(a, huma.Operation{OperationID: "lookup-isbn", Method: http.MethodGet, Path: "/v1/isbn/{isbn}",
		Summary: "Look an ISBN up (local catalog first, then metadata providers) and tell whether I own it",
		Tags:    []string{"catalog"}, Errors: []int{422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ISBN      string    `path:"isbn" maxLength:"32"`
			Providers string    `query:"providers" maxLength:"200" doc:"Comma-separated provider names for this request only."`
			Languages string    `query:"languages" maxLength:"100" doc:"Comma-separated preferred languages for this request only."`
			LibraryID uuid.UUID `query:"library_id" doc:"Apply this library's lookup settings."`
		}) (*struct{ Body lookupBody }, error) {
			req := &catalog.LookupSettings{}
			if p := splitList(in.Providers); p != nil {
				req.Providers = p
			}
			if l := splitList(in.Languages); l != nil {
				req.Languages = l
			}
			var libSettings *catalog.LookupSettings
			if in.LibraryID != uuid.Nil {
				l, err := s.Library.GetLibrary(ctx, in.LibraryID)
				if err != nil {
					return nil, mapError(s.Log, err)
				}
				libSettings = settingsFrom(l.Settings)
			}
			res, err := s.Catalog.Lookup(ctx, in.ISBN, req, libSettings)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			owned, err := s.Library.Owned(ctx, res.ISBN13)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := lookupBody{ISBN13: res.ISBN13, Source: "none", Errors: res.Errors, Owned: toOwned(owned)}
			switch {
			case res.Existing != nil:
				e := toEditionBody(*res.Existing)
				out.Source, out.Edition = "catalog", &e
			case res.Draft != nil:
				out.Source, out.Draft = "providers", toDraftBody(res.Draft)
			}
			return &struct{ Body lookupBody }{out}, nil
		})

	Register(a, huma.Operation{OperationID: "list-providers", Method: http.MethodGet, Path: "/v1/providers",
		Summary: "List the metadata providers this server offers", Tags: []string{"catalog"}}, PermAuthenticated,
		func(context.Context, *struct{}) (*struct{ Body []string }, error) {
			return &struct{ Body []string }{s.Catalog.ProviderNames()}, nil
		})

	Register(a, huma.Operation{OperationID: "create-edition", Method: http.MethodPost, Path: "/v1/editions",
		Summary: "Create an edition by hand (also for books without ISBN)", Tags: []string{"catalog"},
		DefaultStatus: http.StatusCreated, Errors: []int{422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Body struct {
				ISBN        string   `json:"isbn,omitempty" maxLength:"32"`
				Title       string   `json:"title" minLength:"1" maxLength:"1000"`
				Subtitle    string   `json:"subtitle,omitempty" maxLength:"1000"`
				Authors     []string `json:"authors,omitempty" maxItems:"50"`
				Publisher   string   `json:"publisher,omitempty" maxLength:"300"`
				Year        int      `json:"published_year,omitempty" minimum:"0" maximum:"3000"`
				Month       int      `json:"published_month,omitempty" minimum:"0" maximum:"12"`
				Day         int      `json:"published_day,omitempty" minimum:"0" maximum:"31"`
				Language    string   `json:"language,omitempty" maxLength:"10"`
				Pages       int      `json:"pages,omitempty" minimum:"0" maximum:"100000"`
				Description string   `json:"description,omitempty" maxLength:"20000"`
				Series      string   `json:"series_name,omitempty" maxLength:"300"`

				Contributors []contributorBody `json:"contributors,omitempty" maxItems:"50"`
				ListPrice    *priceBody        `json:"list_price,omitempty"`
			}
		}) (*struct{ Body editionBody }, error) {
			p, err := authz.From(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			if !p.HasScope("write") {
				return nil, huma.Error403Forbidden("forbidden")
			}
			b := in.Body
			e, _, err := s.Catalog.Create(ctx, p.UserID, catalog.EditionInput{ISBN: b.ISBN, Title: b.Title, Subtitle: b.Subtitle,
				Authors: b.Authors, Publisher: b.Publisher, Year: b.Year, Month: b.Month, Day: b.Day, Language: b.Language, Pages: b.Pages,
				Description: b.Description, Series: b.Series, Contributors: toContributors(b.Contributors), ListPrice: b.ListPrice.toListPrice()}, "", map[string]catalog.Provenance{"title": {Provider: "manual", FetchedAt: time.Now()}})
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body editionBody }{toEditionBody(e)}, nil
		})

	Register(a, huma.Operation{OperationID: "get-edition", Method: http.MethodGet, Path: "/v1/editions/{id}",
		Summary: "Get an edition", Tags: []string{"catalog"}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{ Body editionBody }, error) {
			e, err := s.Catalog.Get(ctx, in.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			authors, err := s.Catalog.AuthorRecords(ctx, e.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			body := toEditionBody(e)
			body.SeriesID = e.SeriesID
			for _, a := range authors {
				body.AuthorRecords = append(body.AuthorRecords, editionAuthorBody{ID: a.ID, Name: a.Name})
			}
			contributors, err := s.Catalog.Contributors(ctx, e.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			for _, c := range contributors {
				body.Contributors = append(body.Contributors, contributorBody{Name: c.Name, Role: c.Role, Label: c.Label})
			}
			return &struct{ Body editionBody }{body}, nil
		})

	// ---- changes to the shared catalog
	Register(a, huma.Operation{OperationID: "update-edition", Method: http.MethodPatch, Path: "/v1/editions/{id}",
		Summary:     "Edit an edition by hand (administrators, and editors of a library that holds it)",
		Description: "Edited fields are locked: provider refreshes never overwrite them. Affects every library that holds this edition. Only a signed-in person can do it: API tokens cannot.",
		Tags:        []string{"catalog"}, Errors: []int{404, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body struct {
				Title       *string   `json:"title,omitempty" maxLength:"1000"`
				Subtitle    *string   `json:"subtitle,omitempty" maxLength:"1000"`
				Authors     *[]string `json:"authors,omitempty" maxItems:"50"`
				Publisher   *string   `json:"publisher,omitempty" maxLength:"300"`
				Year        *int      `json:"published_year,omitempty" minimum:"0" maximum:"9999"`
				Month       *int      `json:"published_month,omitempty" minimum:"0" maximum:"12"`
				Day         *int      `json:"published_day,omitempty" minimum:"0" maximum:"31"`
				Language    *string   `json:"language,omitempty" maxLength:"35"`
				Pages       *int      `json:"pages,omitempty" minimum:"0" maximum:"100000"`
				Description *string   `json:"description,omitempty" maxLength:"20000"`
				Series      *string   `json:"series_name,omitempty" maxLength:"300"`
				SeriesPos   *float64  `json:"series_position,omitempty"`

				Contributors *[]contributorBody `json:"contributors,omitempty" maxItems:"50" doc:"The whole list: it replaces the stored one."`
				ListPrice    *priceBody         `json:"list_price,omitempty"`
			}
		}) (*struct{ Body editionBody }, error) {
			b := in.Body
			var contributors *[]providers.Contributor
			if b.Contributors != nil {
				list := toContributors(*b.Contributors)
				contributors = &list
			}
			var listPrice *providers.Price
			if b.ListPrice != nil {
				price := b.ListPrice.toListPrice()
				listPrice = &price
			}
			e, err := s.Catalog.Update(ctx, in.ID, catalog.EditionPatch{Contributors: contributors, ListPrice: listPrice, Title: b.Title, Subtitle: b.Subtitle, Authors: b.Authors,
				Publisher: b.Publisher, Year: b.Year, Month: b.Month, Day: b.Day, Language: b.Language, Pages: b.Pages, Description: b.Description,
				Series: b.Series, SeriesPos: b.SeriesPos})
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body editionBody }{toEditionBody(e)}, nil
		})
	Register(a, huma.Operation{OperationID: "set-edition-sync", Method: http.MethodPut, Path: "/v1/editions/{id}/sync-excluded",
		Summary: "Exclude an edition from provider refreshes, or include it again (administrators)", Tags: []string{"catalog"}, Errors: []int{404}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body struct {
				Excluded bool `json:"excluded"`
			}
		}) (*struct{ Body editionBody }, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			e, err := s.Catalog.SetSyncExcluded(ctx, in.ID, in.Body.Excluded)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body editionBody }{toEditionBody(e)}, nil
		})
	Register(a, huma.Operation{OperationID: "refresh-edition", Method: http.MethodPost, Path: "/v1/editions/{id}/refresh",
		Summary:     "Ask the providers again about one book (administrators, and editors of a library that holds it)",
		Description: "Replaces the fields that were not edited by hand. A book no provider knows (or without ISBN) is not an error: the edition is returned unchanged with sync_status not_found or no_isbn. If no provider is allowed by all holding libraries, sync_status is skipped. 409 when the edition is excluded, 502 when every provider failed.",
		Tags:        []string{"catalog"}, Errors: []int{404, 409, 429, 502}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{ Body editionBody }, error) {
			if err := s.throttle(ctx, "refresh-edition", ""); err != nil {
				return nil, err
			}
			e, _, err := s.Catalog.Refresh(ctx, in.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body editionBody }{toEditionBody(e)}, nil
		})
	Register(a, huma.Operation{OperationID: "refresh-catalog", Method: http.MethodPost, Path: "/v1/admin/catalog/refresh",
		Summary: "Start a metadata refresh in the background for the whole instance or one library (administrators)",
		Description: "Asks the providers again about books they did not know, one lookup per second, up to 500 per run. " +
			"all=true also refreshes books providers already described (hand-edited fields stay). Books excluded from refreshes are never touched. " +
			"The same refresh runs weekly on its own for books no provider knew.",
		Tags: []string{"catalog"}, DefaultStatus: http.StatusAccepted, Errors: []int{404, 429, 503}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			Body struct {
				LibraryID *uuid.UUID `json:"library_id,omitempty" doc:"Only books of this library. Omit for the whole instance."`
				All       bool       `json:"all,omitempty" doc:"Also refresh books providers already described."`
			}
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			if err := s.throttle(ctx, "refresh-catalog", ""); err != nil {
				return nil, err
			}
			err := s.Jobs.EnqueueMetadataRefresh(ctx, jobs.MetadataRefreshArgs{LibraryID: in.Body.LibraryID, IncludeKnown: in.Body.All, IgnoreWait: true})
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return nil, nil
		})
	Register(a, huma.Operation{OperationID: "refresh-library-catalog", Method: http.MethodPost, Path: "/v1/libraries/{id}/catalog/refresh",
		Summary: "Start a metadata refresh in the background for the books of one library (editors and administrators)",
		Description: "Asks the providers again about the library's books they did not know, one lookup per second, up to 500 per run. " +
			"all=true also refreshes books providers already described and needs library administration. Books excluded from refreshes are never touched.",
		Tags: []string{"catalog"}, DefaultStatus: http.StatusAccepted, Errors: []int{403, 404, 429, 503}}, PermLibraryEdit,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body struct {
				All bool `json:"all,omitempty" doc:"Also refresh books providers already described (library administrators)."`
			}
		}) (*struct{}, error) {
			perm := authz.PermWrite
			if in.Body.All {
				perm = authz.PermAdmin
			}
			if _, err := s.Library.RequirePerm(ctx, nil, in.ID, perm); err != nil {
				return nil, mapError(s.Log, err)
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			if err := s.throttle(ctx, "refresh-library", in.ID.String()); err != nil {
				return nil, err
			}
			lib := in.ID
			err := s.Jobs.EnqueueMetadataRefresh(ctx, jobs.MetadataRefreshArgs{LibraryID: &lib, IncludeKnown: in.Body.All, IgnoreWait: true})
			return nil, mapError(s.Log, err)
		})
	Register(a, huma.Operation{OperationID: "delete-edition", Method: http.MethodDelete, Path: "/v1/editions/{id}",
		Summary: "Delete an edition no library holds any more (administrators)", Tags: []string{"catalog"}, DefaultStatus: http.StatusNoContent, Errors: []int{404, 409}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			return nil, mapError(s.Log, s.Catalog.Delete(ctx, in.ID))
		})

	Register(a, huma.Operation{OperationID: "owned", Method: http.MethodGet, Path: "/v1/owned/{isbn}",
		Summary: "Do I own this? (same edition or another edition of the work, in any library I can read)",
		Tags:    []string{"catalog"}, Errors: []int{422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ISBN string `path:"isbn" maxLength:"32"`
		}) (*struct{ Body []ownedBody }, error) {
			m, err := s.Library.Owned(ctx, in.ISBN)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return &struct{ Body []ownedBody }{toOwned(m)}, nil
		})

	type scanResult struct {
		Status   string        `json:"status" enum:"added,already_owned,not_found" doc:"not_found: no provider knows this ISBN; add it by hand."`
		Instance *instanceBody `json:"instance,omitempty"`
		Edition  *editionBody  `json:"edition,omitempty"`
		Owned    []ownedBody   `json:"owned,omitempty"`
		Similar  []string      `json:"similar_names,omitempty" doc:"Administrators only: authors or series this book brought that look like existing ones."`
	}
	Register(a, huma.Operation{OperationID: "scan", Method: http.MethodPost, Path: "/v1/libraries/{id}/scan",
		Summary: "Add a scanned ISBN to a library (safe to replay with the same Idempotency-Key)",
		Tags:    []string{"catalog"}, Errors: []int{409, 422}}, PermLibraryEdit,
		func(ctx context.Context, in *struct {
			ID             uuid.UUID `path:"id"`
			IdempotencyKey string    `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
			Body           struct {
				ISBN           string     `json:"isbn" maxLength:"32"`
				AllowDuplicate bool       `json:"allow_duplicate,omitempty" doc:"Add the copy even if I already own this work."`
				PlaceID        *uuid.UUID `json:"place_id,omitempty"`
			}
		}) (*struct{ Body scanResult }, error) {
			res, err := s.Scan.Scan(ctx, scan.Input{LibraryID: in.ID, ISBN: in.Body.ISBN, AllowDuplicate: in.Body.AllowDuplicate,
				PlaceID: in.Body.PlaceID, IdempotencyKey: in.IdempotencyKey})
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := scanResult{Status: res.Status, Owned: toOwned(res.Owned)}
			if res.Instance != nil {
				ib := toInstanceBody(*res.Instance)
				out.Instance = &ib
			}
			if res.Edition != nil {
				eb := toEditionBody(*res.Edition)
				out.Edition = &eb
			}
			if res.Edition != nil {
				// A hint, never a reason to fail a scan that has already added the book.
				if p, err := authz.From(ctx); err == nil && p.IsAdmin && p.Via == "session" {
					if out.Similar, err = s.Catalog.SimilarNewNames(ctx, res.Edition.ID); err != nil {
						s.Log.WarnContext(ctx, "similar names", "error", err)
					}
				}
			}
			return &struct{ Body scanResult }{out}, nil
		})

	Register(a, huma.Operation{OperationID: "add-book-by-title", Method: http.MethodPost, Path: "/v1/libraries/{id}/books",
		Summary: "Add a book by its title and author, marked to check unless said otherwise (safe to replay with the same Idempotency-Key)",
		Tags:    []string{"catalog"}, Errors: []int{409, 422}}, PermLibraryEdit,
		func(ctx context.Context, in *struct {
			ID             uuid.UUID `path:"id"`
			IdempotencyKey string    `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
			Body           struct {
				Title          string     `json:"title" minLength:"1" maxLength:"1000"`
				Authors        []string   `json:"authors" minItems:"1" maxItems:"50" nullable:"false"`
				ISBN           string     `json:"isbn,omitempty" maxLength:"32" doc:"Kept with the book, so that a later scan finds it."`
				Checked        bool       `json:"checked,omitempty" doc:"Typed from the book in hand: not marked to check."`
				AllowDuplicate bool       `json:"allow_duplicate,omitempty" doc:"Add the copy even if I already own this work."`
				PlaceID        *uuid.UUID `json:"place_id,omitempty"`
			}
		}) (*struct{ Body scanResult }, error) {
			res, err := s.Scan.AddByTitle(ctx, scan.TitleInput{LibraryID: in.ID, Title: in.Body.Title, Authors: in.Body.Authors,
				ISBN: in.Body.ISBN, Checked: in.Body.Checked, AllowDuplicate: in.Body.AllowDuplicate, PlaceID: in.Body.PlaceID, IdempotencyKey: in.IdempotencyKey})
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := scanResult{Status: res.Status, Owned: toOwned(res.Owned)}
			if res.Instance != nil {
				ib := toInstanceBody(*res.Instance)
				out.Instance = &ib
			}
			if res.Edition != nil {
				eb := toEditionBody(*res.Edition)
				out.Edition = &eb
			}
			return &struct{ Body scanResult }{out}, nil
		})
}

// serveCover streams a stored cover. It is always image/jpeg (re-encoded at upload), never the
// original content type, and may be cached by the browser: covers are immutable by ID.
func (s *Server) serveCover(w http.ResponseWriter, r *http.Request) {
	if s.Catalog == nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	if _, err := authz.From(r.Context()); err != nil {
		writeProblem(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	rc, err := s.Catalog.CoverReader(r.Context(), id, r.URL.Query().Get("thumb") == "1")
	if errors.Is(err, storage.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		s.Log.Error("cover", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = io.Copy(w, rc)
}
