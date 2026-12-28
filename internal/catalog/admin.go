package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/providers"
)

// Errors of the administrator operations.
var (
	ErrSyncExcluded         = errors.New("this edition is excluded from provider refreshes")
	ErrProvidersUnavailable = errors.New("no provider answered, try again later")
	ErrInUse                = errors.New("a library still holds copies of this edition")
)

// Results of a provider refresh.
const (
	StatusUpdated  = "updated"
	StatusNotFound = "not_found" // no provider knows the ISBN
	StatusNoISBN   = "no_isbn"   // nothing to look up
	StatusSkipped  = "skipped"   // no provider is permitted
)

// ManualProvider is the provenance of a field an administrator edited by hand.
const ManualProvider = "manual"

// EditionPatch holds the fields an administrator changes; nil means unchanged. Every changed field
// is locked: a provider refresh never overwrites it.
type EditionPatch struct {
	Title       *string
	Subtitle    *string
	Authors     *[]string
	Publisher   *string
	Year        *int // 0 clears the whole date
	Month       *int // 0 clears the month and the day
	Day         *int
	Language    *string
	Pages       *int
	Description *string
	Series      *string
	SeriesPos   *float64

	Contributors *[]providers.Contributor // the whole list, replacing the stored one
	ListPrice    *providers.Price         // the zero value removes it
}

// adminOnly denies by default: only an administrator's browser session may change the shared
// catalog. Anything else is told the edition does not exist, like every administration route.
func adminOnly(ctx context.Context) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	if !p.IsAdmin || p.Via != "session" {
		return authz.ErrNotFound
	}
	return nil
}

// Access is what the catalog needs to know about library membership (library.Service). It is set
// after construction because the library service itself depends on the catalog.
type Access interface {
	RequirePerm(ctx context.Context, q *dbsqlc.Queries, libraryID uuid.UUID, perm string) (*authz.Principal, error)
}

// SetAccess lets members who may edit a library refresh the editions it holds.
func (s *Service) SetAccess(a Access) { s.access = a }

// mayRefresh allows administrators, and anyone who may edit a library holding a copy of the
// edition.
func (s *Service) mayRefresh(ctx context.Context, editionID uuid.UUID) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	if p.IsAdmin && p.Via == "session" {
		return nil
	}
	if s.access == nil {
		return authz.ErrNotFound
	}
	libs, err := s.q.ListEditionLibraries(ctx, editionID)
	if err != nil {
		return err
	}
	for _, l := range libs {
		if _, err := s.access.RequirePerm(ctx, nil, l, authz.PermWrite); err == nil {
			return nil
		}
	}
	return authz.ErrNotFound
}

// mayEdit allows changing a shared edition by hand: whoever may refresh it, signed in themselves.
// A token is refused, so a script or a language model cannot rewrite what every library sees
// (ADR 0039).
func (s *Service) mayEdit(ctx context.Context, editionID uuid.UUID) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	if p.Via != "session" {
		return authz.ErrNotFound
	}
	return s.mayRefresh(ctx, editionID)
}

// Update applies a manual edit to a shared edition: see mayEdit for who may.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p EditionPatch) (dbsqlc.Edition, error) {
	if err := s.mayEdit(ctx, id); err != nil {
		return dbsqlc.Edition{}, err
	}
	e, err := s.Get(ctx, id)
	if err != nil {
		return e, err
	}
	prov := map[string]Provenance{}
	_ = json.Unmarshal(e.Provenance, &prov)
	locked := slices.Clone(e.LockedFields)
	now := s.now()
	mark := func(field string) {
		prov[field] = Provenance{Provider: ManualProvider, FetchedAt: now}
		if !slices.Contains(locked, field) {
			locked = append(locked, field)
		}
	}
	if p.Title != nil {
		e.Title = strings.TrimSpace(*p.Title)
		mark("title")
	}
	if p.Subtitle != nil {
		e.Subtitle = strings.TrimSpace(*p.Subtitle)
		mark("subtitle")
	}
	if p.Authors != nil {
		e.Authors = cleanList(*p.Authors)
		mark("authors")
	}
	if p.Publisher != nil {
		e.Publisher = strings.TrimSpace(*p.Publisher)
		mark("publisher")
	}
	if p.Year != nil {
		e.PublishedYear = nil
		if *p.Year > 0 {
			v := int32(*p.Year)
			e.PublishedYear = &v
		}
		mark("published_year")
	}
	year, month, day := dateOf(e)
	if p.Month != nil {
		month = *p.Month
		if month == 0 {
			day = 0
		}
		mark("published_year")
	}
	if p.Day != nil {
		day = *p.Day
		mark("published_year")
	}
	if year == 0 && p.Month == nil && p.Day == nil {
		month, day = 0, 0
	}
	e.PublishedMonth, e.PublishedDay = optionalPart(month), optionalPart(day)
	if p.ListPrice != nil {
		if !p.ListPrice.Valid() {
			return dbsqlc.Edition{}, ErrInvalidEdition
		}
		e.ListPriceCents, e.ListPriceCurrency = priceColumns(*p.ListPrice)
		mark("list_price")
	}
	if p.Language != nil {
		e.Language = strings.TrimSpace(*p.Language)
		mark("language")
	}
	if p.Pages != nil {
		e.Pages = nil
		if *p.Pages > 0 {
			v := int32(*p.Pages)
			e.Pages = &v
		}
		mark("pages")
	}
	if p.Description != nil {
		e.Description = *p.Description
		mark("description")
	}
	if p.Series != nil {
		e.SeriesName = strings.TrimSpace(*p.Series)
		e.SeriesPosition = p.SeriesPos
		mark("series_name")
	}
	if e.Title == "" || len(e.Title) > 1000 || len(e.Authors) > 50 ||
		tooLong(EditionInput{Subtitle: e.Subtitle, Authors: e.Authors, Publisher: e.Publisher, Language: e.Language, Description: e.Description, Series: e.SeriesName}) ||
		!providers.ValidDate(year, month, day) || (p.Contributors != nil && !validContributors(*p.Contributors)) ||
		!validTexts(append([]string{e.Title, e.Subtitle, e.Publisher, e.Language, e.Description, e.SeriesName}, e.Authors...)) {
		return dbsqlc.Edition{}, ErrInvalidEdition
	}
	if p.Contributors != nil {
		mark("contributors")
	}
	stored, err := s.store(ctx, e, prov, locked, p.Contributors)
	if err == nil {
		who, _ := authz.From(ctx) // mayEdit has checked it
		s.log.InfoContext(ctx, "catalog: edition edited by hand", "user_id", who.UserID, "edition_id", id)
	}
	return stored, err
}

// store saves an edition; contributors, when not nil, replace the stored ones.
func (s *Service) store(ctx context.Context, e dbsqlc.Edition, prov map[string]Provenance, locked []string,
	contributors *[]providers.Contributor,
) (dbsqlc.Edition, error) {
	raw, err := json.Marshal(prov)
	if err != nil {
		return dbsqlc.Edition{}, fmt.Errorf("catalog: provenance: %w", err)
	}
	var none dbsqlc.Edition
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return none, fmt.Errorf("catalog: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	before, err := q.GetEdition(ctx, e.ID)
	if err != nil {
		return none, fmt.Errorf("catalog: read edition: %w", err)
	}
	if _, err := q.UpdateEditionMetadata(ctx, dbsqlc.UpdateEditionMetadataParams{ID: e.ID, Title: e.Title, Subtitle: e.Subtitle,
		Authors: e.Authors, Publisher: e.Publisher, PublishedYear: e.PublishedYear, PublishedMonth: e.PublishedMonth, PublishedDay: e.PublishedDay, ListPriceCents: e.ListPriceCents, ListPriceCurrency: e.ListPriceCurrency, Language: e.Language, Pages: e.Pages,
		Description: e.Description, SeriesName: e.SeriesName, SeriesPosition: e.SeriesPosition, CoverID: e.CoverID,
		Provenance: raw, LockedFields: locked}); err != nil {
		return none, err
	}
	if contributors != nil {
		if err := saveContributors(ctx, q, e.ID, *contributors); err != nil {
			return none, err
		}
	}
	if err := q.LinkEditionNames(ctx, e.ID); err != nil {
		return none, fmt.Errorf("catalog: link names: %w", err)
	}
	stored, err := q.GetEdition(ctx, e.ID)
	if err != nil {
		return none, fmt.Errorf("catalog: read edition: %w", err)
	}
	if shownOffline(before) != shownOffline(stored) {
		if err := q.TouchEditionCopies(ctx, e.ID); err != nil {
			return none, fmt.Errorf("catalog: tell offline copies: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return none, fmt.Errorf("catalog: commit: %w", err)
	}
	return stored, nil
}

// SetSyncExcluded includes or excludes an edition from provider refreshes.
func (s *Service) SetSyncExcluded(ctx context.Context, id uuid.UUID, excluded bool) (dbsqlc.Edition, error) {
	if err := adminOnly(ctx); err != nil {
		return dbsqlc.Edition{}, err
	}
	e, err := s.q.SetEditionSyncExcluded(ctx, dbsqlc.SetEditionSyncExcludedParams{ID: id, SyncExcluded: excluded})
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// Refresh asks the providers again and replaces the fields that are not locked by a manual edit.
// Fields no provider knows are kept. An edition excluded from refreshes is never touched.
func (s *Service) Refresh(ctx context.Context, id uuid.UUID, layers ...*LookupSettings) (dbsqlc.Edition, string, error) {
	if err := s.mayRefresh(ctx, id); err != nil {
		return dbsqlc.Edition{}, "", err
	}
	return s.refresh(ctx, id, layers...)
}

// RefreshScope selects what a batch refresh looks at.
type RefreshScope struct {
	LibraryID    *uuid.UUID // nil: the whole instance
	IncludeKnown bool       // also editions providers already described
	IgnoreWait   bool       // do not wait a week between two attempts on the same book
	Limit        int        // at most this many editions per run (default 200)
}

// RefreshReport counts what a batch did.
type RefreshReport struct {
	Checked, Updated, NotFound, NoISBN int
	Stopped                            bool // providers were unavailable: the run ended early
}

// RefreshBatch refreshes the editions of a scope one by one, pausing between lookups so providers
// are not hammered. It is the work of the weekly job and of the administrator's on-demand runs, so
// it carries no principal: callers decide who may start it. Excluded editions are never touched.
func (s *Service) RefreshBatch(ctx context.Context, sc RefreshScope, pause time.Duration) (RefreshReport, error) {
	var rep RefreshReport
	limit := sc.Limit
	if limit <= 0 {
		limit = 200
	}
	ids, err := s.q.ListEditionsToRefresh(ctx, dbsqlc.ListEditionsToRefreshParams{LibraryID: sc.LibraryID, IncludeKnown: sc.IncludeKnown, IgnoreWait: sc.IgnoreWait, MaxRows: int32(limit)})
	if err != nil {
		return rep, err
	}
	for i, id := range ids {
		if i > 0 && pause > 0 {
			select {
			case <-ctx.Done():
				return rep, ctx.Err()
			case <-time.After(pause):
			}
		}
		_, status, err := s.refresh(ctx, id)
		switch {
		case errors.Is(err, ErrSyncExcluded), errors.Is(err, ErrNotFound):
			continue
		case errors.Is(err, ErrProvidersUnavailable):
			rep.Stopped = true // no point asking the next hundred books; the next run retries
			return rep, nil
		case err != nil:
			return rep, err
		}
		rep.Checked++
		switch status {
		case StatusUpdated:
			rep.Updated++
		case StatusNotFound:
			rep.NotFound++
		case StatusNoISBN:
			rep.NoISBN++
		}
	}
	return rep, nil
}

func (s *Service) refresh(ctx context.Context, id uuid.UUID, layers ...*LookupSettings) (dbsqlc.Edition, string, error) {
	e, err := s.Get(ctx, id)
	if err != nil {
		return e, "", err
	}
	if e.SyncExcluded {
		return e, "", ErrSyncExcluded
	}
	// A book providers cannot know (no ISBN, or an ISBN nobody lists) is a normal outcome, not an
	// error: the refresh records it, keeps the data as it is, and the administrator can exclude it.
	if e.Isbn13 == nil {
		return s.recordSync(ctx, e, StatusNoISBN)
	}
	settings, err := s.refreshSettings(ctx, id, layers...)
	if err != nil {
		return e, "", err
	}
	if len(settings.Providers) == 0 {
		return s.recordSync(ctx, e, StatusSkipped)
	}
	if err := s.q.DeleteProviderCacheForKey(ctx, *e.Isbn13); err != nil { // an administrator wants fresh answers
		return e, "", err
	}
	draft, failed := s.providerDraft(ctx, *e.Isbn13, settings)
	if draft == nil {
		if len(failed) > 0 {
			return e, "", ErrProvidersUnavailable // we do not know: do not record "not found"
		}
		return s.recordSync(ctx, e, StatusNotFound)
	}
	prov := map[string]Provenance{}
	_ = json.Unmarshal(e.Provenance, &prov)
	locked := slices.Clone(e.LockedFields)
	open := func(field string) bool {
		return !slices.Contains(locked, field) && prov[field].Provider != ManualProvider
	}
	take := func(field string) { prov[field] = draft.Provenance[field] }
	if _, ok := draft.Provenance["title"]; ok && open("title") && draft.Title != "" {
		e.Title = draft.Title
		take("title")
	}
	if _, ok := draft.Provenance["subtitle"]; ok && open("subtitle") {
		e.Subtitle = draft.Subtitle
		take("subtitle")
	}
	if _, ok := draft.Provenance["authors"]; ok && open("authors") {
		e.Authors = cleanList(draft.Authors)
		take("authors")
	}
	if _, ok := draft.Provenance["publisher"]; ok && open("publisher") {
		e.Publisher = draft.Publisher
		take("publisher")
	}
	if _, ok := draft.Provenance["published_year"]; ok && open("published_year") && draft.Year > 0 {
		year, month, day := dateOf(e)
		// A provider that only gives the year must not lose a month already known for it.
		if draft.Year != year || draft.Month != 0 {
			month, day = draft.Month, draft.Day
		}
		if !providers.ValidDate(draft.Year, month, day) {
			month, day = 0, 0
		}
		v := int32(draft.Year) //nolint:gosec // a four-digit year
		e.PublishedYear, e.PublishedMonth, e.PublishedDay = &v, optionalPart(month), optionalPart(day)
		take("published_year")
	}
	if _, ok := draft.Provenance["language"]; ok && open("language") {
		e.Language = draft.Language
		take("language")
	}
	if _, ok := draft.Provenance["pages"]; ok && open("pages") && draft.Pages > 0 {
		v := int32(draft.Pages)
		e.Pages = &v
		take("pages")
	}
	if _, ok := draft.Provenance["description"]; ok && open("description") {
		e.Description = draft.Description
		take("description")
	}
	if _, ok := draft.Provenance["series_name"]; ok && open("series_name") {
		e.SeriesName, e.SeriesPosition = draft.Series, draft.SeriesPos
		take("series_name")
	}
	if _, ok := draft.Provenance["list_price"]; ok && open("list_price") && draft.ListPrice.Valid() {
		e.ListPriceCents, e.ListPriceCurrency = priceColumns(draft.ListPrice)
		take("list_price")
	}
	var contributors *[]providers.Contributor
	if _, ok := draft.Provenance["contributors"]; ok && open("contributors") && validContributors(draft.Contributors) {
		contributors = &draft.Contributors
		take("contributors")
	}
	if _, ok := draft.Provenance["cover"]; ok && open("cover") && draft.CoverURL != "" {
		if id := s.fetchCover(ctx, draft.CoverURL); id != nil {
			e.CoverID = id
			take("cover")
		}
	}
	if e.Title == "" || len(e.Title) > 1000 || len(e.Authors) > 50 ||
		tooLong(EditionInput{Subtitle: e.Subtitle, Authors: e.Authors, Publisher: e.Publisher, Language: e.Language, Description: e.Description, Series: e.SeriesName}) {
		return e, "", ErrInvalidEdition
	}
	stored, err := s.store(ctx, e, prov, locked, contributors)
	if err != nil {
		return stored, "", err
	}
	return s.recordSync(ctx, stored, StatusUpdated)
}

// refreshSettings intersects the requested providers with each holding library's settings. A
// shared ISBN must not be sent to a provider that any of its libraries has opted out of.
func (s *Service) refreshSettings(ctx context.Context, id uuid.UUID, layers ...*LookupSettings) (*LookupSettings, error) {
	defaults := &LookupSettings{Providers: s.defaults}
	requested := append(append([]*LookupSettings{}, layers...), defaults)
	result := ResolveSettings(s.known, s.disabled, requested...)
	// Preserve an explicit empty list: nil means "use defaults" in providerDraft.
	result.Providers = append([]string{}, result.Providers...)
	libs, err := s.q.ListEditionLibraries(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalog: refresh libraries: %w", err)
	}
	for _, id := range libs {
		lib, err := s.q.GetLibrary(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("catalog: refresh library: %w", err)
		}
		var settings LookupSettings
		if err := json.Unmarshal(lib.Settings, &settings); err != nil {
			return nil, fmt.Errorf("catalog: refresh library settings: %w", err)
		}
		allowed := ResolveSettings(s.known, s.disabled, &settings, defaults).Providers
		result.Providers = slices.DeleteFunc(result.Providers, func(name string) bool {
			return !slices.Contains(allowed, name)
		})
	}
	return &result, nil
}

func (s *Service) recordSync(ctx context.Context, e dbsqlc.Edition, status string) (dbsqlc.Edition, string, error) {
	out, err := s.q.SetEditionSyncResult(ctx, dbsqlc.SetEditionSyncResultParams{ID: e.ID, SyncStatus: status})
	return out, status, err
}

// Delete removes an edition no library holds any more.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := adminOnly(ctx); err != nil {
		return err
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	n, err := s.q.CountEditionInstances(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrInUse
	}
	if _, err := s.q.DeleteEdition(ctx, id); err != nil {
		return err
	}
	return nil
}

// shownOffline is what the offline index keeps of an edition, to compare two versions of it.
func shownOffline(e dbsqlc.Edition) string {
	raw, _ := json.Marshal([]any{e.Title, e.Subtitle, e.Authors, e.Publisher, e.PublishedYear, e.Language, e.SeriesName, e.SeriesPosition, e.CoverID})
	return string(raw)
}

func validTexts(texts []string) bool {
	return !slices.ContainsFunc(texts, func(s string) bool { return !validText(s, len(s)) })
}

// dateOf is the publication date of an edition, zero where unknown.
func dateOf(e dbsqlc.Edition) (year, month, day int) {
	if e.PublishedYear == nil {
		return 0, 0, 0
	}
	if year = int(*e.PublishedYear); e.PublishedMonth != nil {
		if month = int(*e.PublishedMonth); e.PublishedDay != nil {
			day = int(*e.PublishedDay)
		}
	}
	return year, month, day
}
