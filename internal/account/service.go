package account

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/files"
	"github.com/larueli/biblisann/internal/labels"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/lists"
	"github.com/larueli/biblisann/internal/loans"
	"github.com/larueli/biblisann/internal/providers"
	"github.com/larueli/biblisann/internal/reading"
)

// Service exports, imports and deletes.
type Service struct {
	files   *files.Service
	pool    *pgxpool.Pool
	q       *dbsqlc.Queries
	library *library.Service
	catalog *catalog.Service
	lists   *lists.Service
	loans   *loans.Service
	reading *reading.Service
	labels  *labels.Service
	imports chan struct{} // limits concurrent archive imports
}

// maxImportLibraries bounds the libraries one archive may create.
const maxImportLibraries = 50

// ErrBusy is returned when too many imports are already running.
var ErrBusy = errors.New("account: too many imports in progress, try again later")

// NewService creates the service.
func NewService(pool *pgxpool.Pool, l *library.Service, c *catalog.Service, ls *lists.Service, ln *loans.Service, r *reading.Service) *Service {
	return &Service{pool: pool, q: dbsqlc.New(pool), library: l, catalog: c, lists: ls, loans: ln, reading: r,
		labels: labels.NewService(pool, l), imports: make(chan struct{}, 2)}
}

// withImportTx binds all import operations and their permission checks to the same transaction.
func (s *Service) withImportTx(tx pgx.Tx) *Service {
	copy := *s
	copy.q = s.q.WithTx(tx)
	copy.library = s.library.WithTx(tx)
	copy.catalog = s.catalog.WithTx(tx)
	copy.lists = s.lists.WithTx(tx, copy.library)
	copy.loans = s.loans.WithTx(tx, copy.library)
	copy.reading = s.reading.WithTx(tx)
	copy.labels = s.labels.WithTx(tx, copy.library)
	if s.files != nil {
		copy.files = s.files.WithTx(tx, copy.library)
	}
	return &copy
}

// libraryEntry renders one library as NDJSON and returns the cover IDs it references.
func (s *Service) libraryEntry(ctx context.Context, userID, libraryID uuid.UUID) ([]byte, map[string]uuid.UUID, map[string]exportedFile, error) {
	lib, err := s.library.GetLibrary(ctx, libraryID)
	if err != nil {
		return nil, nil, nil, err
	}
	w := newWriter(FormatLibrary)
	_ = w.add("library", libraryRow{Name: lib.Name, Settings: lib.Settings})
	covers := map[string]uuid.UUID{}

	insts, err := s.q.ExportInstances(ctx, libraryID)
	if err != nil {
		return nil, nil, nil, err
	}
	// places, parents first
	places, err := s.q.ListPlaces(ctx, libraryID)
	if err != nil {
		return nil, nil, nil, err
	}
	done := map[uuid.UUID]bool{}
	for len(done) < len(places) {
		progressed := false
		for _, p := range places {
			if done[p.ID] || (p.ParentID != nil && !done[*p.ParentID]) {
				continue
			}
			row := placeRow{Key: p.ID.String(), Name: p.Name, Kind: p.Kind, Position: int(p.Position)}
			if p.ParentID != nil {
				row.Parent = p.ParentID.String()
			}
			_ = w.add("place", row)
			done[p.ID] = true
			progressed = true
		}
		if !progressed {
			break
		}
	}
	// editions used by the copies
	seen := map[uuid.UUID]bool{}
	for _, i := range insts {
		if seen[i.EditionID] {
			continue
		}
		seen[i.EditionID] = true
		e, err := s.q.GetEdition(ctx, i.EditionID)
		if err != nil {
			return nil, nil, nil, err
		}
		row := editionRow{Key: e.ID.String(), Title: e.Title, Subtitle: e.Subtitle, Authors: nonNil(e.Authors), Publisher: e.Publisher,
			Language: e.Language, Description: e.Description, SeriesName: e.SeriesName, SeriesPosition: e.SeriesPosition}
		if e.Isbn13 != nil {
			row.ISBN13 = *e.Isbn13
		}
		if e.PublishedYear != nil {
			row.Year = int(*e.PublishedYear)
			if e.PublishedMonth != nil {
				row.Month = int(*e.PublishedMonth)
			}
			if e.PublishedDay != nil {
				row.Day = int(*e.PublishedDay)
			}
		}
		if e.ListPriceCents != nil && e.ListPriceCurrency != nil {
			row.ListPrice = providers.Price{Cents: *e.ListPriceCents, Currency: *e.ListPriceCurrency}
		}
		if e.Pages != nil {
			row.Pages = int(*e.Pages)
		}
		people, err := s.catalog.Contributors(ctx, e.ID)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, c := range people {
			row.Contributors = append(row.Contributors, providers.Contributor{Name: c.Name, Role: c.Role, Label: c.Label})
		}
		if e.CoverID != nil {
			if sha, err := s.catalog.CoverHash(ctx, *e.CoverID); err == nil {
				row.CoverSHA = sha
				covers[sha] = *e.CoverID
			}
		}
		_ = w.add("edition", row)
	}
	copies := map[uuid.UUID]bool{}
	for _, i := range insts {
		copies[i.ID] = true
		row := instanceRow{Key: i.ID.String(), Edition: i.EditionID.String(), Kind: i.Kind, Condition: i.Condition, Notes: i.Notes, AcquiredOn: day(i.AcquiredOn), ToCheck: i.ToCheck}
		if i.PlaceID != nil {
			row.Place = i.PlaceID.String()
		}
		row.Format, row.PriceCents = i.Format, i.PriceCents
		if i.Currency != nil {
			row.Currency = *i.Currency
		}
		_ = w.add("instance", row)
	}
	// library lists
	ls, err := s.q.ListLibraryLists(ctx, &libraryID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, l := range ls {
		_ = w.add("list", listRow{Key: l.ID.String(), Name: l.Name})
		items, err := s.q.ListItemsOfList(ctx, l.ID)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, it := range items {
			_ = w.add("list_item", listItemRowOf(l.ID.String(), it))
		}
	}
	// the exporting user's own loans in this library
	lns, err := s.q.ListLoansInLibrary(ctx, dbsqlc.ListLoansInLibraryParams{LibraryID: libraryID, OwnerID: userID})
	if err != nil {
		return nil, nil, nil, err
	}
	for _, l := range lns {
		r := loanRow{Direction: l.Direction, Counterparty: l.Counterparty, Title: l.Title, LentOn: l.LentOn.Format("2006-01-02"),
			DueOn: day(l.DueOn), ReturnedOn: day(l.ReturnedOn), Notes: l.Notes}
		if l.InstanceID != nil {
			r.Instance = l.InstanceID.String()
		}
		_ = w.add("loan", r)
	}
	attached, err := s.addFiles(ctx, w, libraryID, copies)
	if err != nil {
		return nil, nil, nil, err
	}
	// shared labels, last: they point at what is above
	shared, err := s.q.ExportLibraryLabels(ctx, &libraryID)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := s.exportLabels(ctx, w, shared, &libraryID, nil, []uuid.UUID{libraryID}); err != nil {
		return nil, nil, nil, err
	}
	return w.buf.Bytes(), covers, attached, nil
}

func listItemRowOf(listKey string, it dbsqlc.ListItemsOfListRow) listItemRow {
	r := listItemRow{List: listKey, Title: it.Title, Authors: nonNil(it.Authors), SeriesName: it.SeriesName, SeriesPosition: it.SeriesPosition, Note: it.Note}
	if it.Isbn13 != nil {
		r.ISBN13 = *it.Isbn13
	}
	return r
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func (s *Service) writeCovers(ctx context.Context, tw *tar.Writer, covers map[string]uuid.UUID, written map[string]bool) error {
	for sha, id := range covers {
		if written[sha] {
			continue
		}
		rc, err := s.catalog.CoverReader(ctx, id, false)
		if err != nil {
			continue // a missing file must not fail the export
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxCover))
		_ = rc.Close()
		if err != nil {
			continue
		}
		if err := putEntry(tw, "covers/"+sha, data); err != nil {
			return err
		}
		written[sha] = true
	}
	return nil
}

// ExportLibrary writes a portable archive of one library (needs read access).
func (s *Service) ExportLibrary(ctx context.Context, libraryID uuid.UUID, out io.Writer) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	data, covers, attached, err := s.libraryEntry(ctx, p.UserID, libraryID)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(out)
	if err := putEntry(tw, "library.ndjson", data); err != nil {
		return err
	}
	written := map[string]bool{}
	if err := s.writeCovers(ctx, tw, covers, written); err != nil {
		return err
	}
	if err := s.writeFiles(ctx, tw, attached, written); err != nil {
		return err
	}
	return tw.Close()
}

// ExportAccount writes everything personal: profile, contacts, personal lists, reading status,
// grades, and every library the user administers (with its copies, places, lists and loans).
// Libraries that merely share with the user belong to someone else and are not included.
func (s *Service) ExportAccount(ctx context.Context, out io.Writer) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	u, err := s.q.GetUser(ctx, p.UserID)
	if err != nil {
		return err
	}
	w := newWriter(FormatAccount)
	_ = w.add("profile", profileRow{Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, Settings: u.Settings})
	contacts, _ := s.q.ListContacts(ctx, p.UserID)
	for _, c := range contacts {
		_ = w.add("contact", contactRow{c.Name, c.Email, c.Notes})
	}
	pls, err := s.q.ListPersonalLists(ctx, &p.UserID)
	if err != nil {
		return err
	}
	for _, l := range pls {
		kind := ""
		if l.Kind == "wishlist" {
			kind = "wishlist"
		}
		_ = w.add("list", listRow{Key: l.ID.String(), Name: l.Name, Kind: kind})
		items, err := s.q.ListItemsOfList(ctx, l.ID)
		if err != nil {
			return err
		}
		for _, it := range items {
			_ = w.add("list_item", listItemRowOf(l.ID.String(), it))
		}
	}
	// The history goes first: restoring a status then finds its entry instead of adding one.
	past, err := s.q.ExportPastReadings(ctx, p.UserID)
	if err != nil {
		return err
	}
	for _, r := range past {
		_ = w.add("past_reading", readingRow{Book: ref(r.Isbn13, r.Title, r.Authors), Status: r.Status, StartedOn: day(r.StartedOn), FinishedOn: day(r.FinishedOn)})
	}
	rs, err := s.q.ExportReading(ctx, p.UserID)
	if err != nil {
		return err
	}
	for _, r := range rs {
		_ = w.add("reading", readingRow{Book: ref(r.Isbn13, r.Title, r.Authors), Status: r.Status, StartedOn: day(r.StartedOn), FinishedOn: day(r.FinishedOn)})
	}
	gs, err := s.q.ExportGrades(ctx, p.UserID)
	if err != nil {
		return err
	}
	for _, g := range gs {
		var grade *int
		if g.Grade != nil {
			v := int(*g.Grade)
			grade = &v
		}
		_ = w.add("grade", gradeRow{Book: ref(g.Isbn13, g.Title, g.Authors), Grade: grade, Comment: g.Comment})
	}

	private, err := s.q.ExportPrivateLabels(ctx, &p.UserID)
	if err != nil {
		return err
	}
	readable, err := s.library.Readable(ctx)
	if err != nil {
		return err
	}
	if err := s.exportLabels(ctx, w, private, nil, &p.UserID, readable); err != nil {
		return err
	}
	tw := tar.NewWriter(out)
	libs, err := s.q.ListAdminedLibraries(ctx, p.UserID)
	if err != nil {
		return err
	}
	written := map[string]bool{}
	for n, l := range libs {
		data, covers, attached, err := s.libraryEntry(ctx, p.UserID, l.ID)
		if err != nil {
			return err
		}
		file := "libraries/" + strconv.Itoa(n+1) + ".ndjson"
		_ = w.add("library", libraryRefRow{File: file, Name: l.Name, Role: "admin"})
		if err := putEntry(tw, file, data); err != nil {
			return err
		}
		if err := s.writeCovers(ctx, tw, covers, written); err != nil {
			return err
		}
		if err := s.writeFiles(ctx, tw, attached, written); err != nil {
			return err
		}
	}
	if err := putEntry(tw, "account.ndjson", w.buf.Bytes()); err != nil {
		return err
	}
	return tw.Close()
}

func ref(isbn *string, title string, authors []string) bookRef {
	r := bookRef{Title: title, Authors: nonNil(authors)}
	if isbn != nil {
		r.ISBN13 = *isbn
	}
	return r
}

// ImportReport counts what an import created.
type ImportReport struct {
	Libraries, Editions, Instances, Places, Lists, ListItems, Loans, Contacts, Reading, Grades, Labels int
	Files, FilesSkipped                                                                                int
	LibraryIDs                                                                                         []uuid.UUID
}

type importCover struct {
	editionID uuid.UUID
	sha       string
}

// importCovers runs only after the database import commits, so a rejected archive cannot leave
// permanent unreferenced files. Covers are best effort, as they were before transactional imports.
func (s *Service) importCovers(ctx context.Context, a *archive, pending []importCover) {
	stored := map[string]*uuid.UUID{}
	for _, cover := range pending {
		id, seen := stored[cover.sha]
		if !seen {
			if data, ok := a.cover(cover.sha); ok {
				id = s.catalog.StoreCover(ctx, data)
			}
			stored[cover.sha] = id
		}
		if id != nil {
			_ = s.catalog.AttachCover(ctx, cover.editionID, *id)
		}
	}
}

// ImportLibrary creates a new library, owned by the caller, from a library archive.
func (s *Service) ImportLibrary(ctx context.Context, r io.Reader) (ImportReport, error) {
	var rep ImportReport
	p, err := authz.From(ctx)
	if err != nil {
		return rep, err
	}
	if !p.HasScope("write") {
		return rep, authz.ErrForbidden
	}
	select {
	case s.imports <- struct{}{}: // bounded memory: each import holds its NDJSON entries in RAM
		defer func() { <-s.imports }()
	default:
		return rep, ErrBusy
	}
	a, err := readArchive(r, s.fileSink(ctx))
	if err != nil {
		return rep, err
	}
	defer a.Close()
	data, ok := a.entries["library.ndjson"]
	if !ok {
		return rep, fmt.Errorf("%w: no library.ndjson", ErrArchive)
	}
	if err := validateLibraryEntry(data); err != nil {
		return rep, err
	}
	if err := s.registerNames(ctx, FormatLibrary, data); err != nil {
		return rep, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return rep, fmt.Errorf("account: begin library import: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var covers []importCover
	if err := s.withImportTx(tx).importLibrary(ctx, a, data, &rep, &covers, map[string]uuid.UUID{}); err != nil {
		return ImportReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ImportReport{}, fmt.Errorf("account: commit library import: %w", err)
	}
	s.importCovers(ctx, a, covers)
	return rep, nil
}

// keys collects the new id of each place and list by its key in the archive, for the private
// labels imported after the libraries.
func (s *Service) importLibrary(ctx context.Context, a *archive, data []byte, rep *ImportReport, covers *[]importCover, keys map[string]uuid.UUID) error {
	p, _ := authz.From(ctx)
	var libID uuid.UUID
	editions := map[string]dbsqlc.Edition{}
	places := map[string]uuid.UUID{}
	instances := map[string]uuid.UUID{}
	listIDs := map[string]uuid.UUID{}
	labelled := s.newLabelImport(keys)

	return each(data, FormatLibrary, func(t string, raw json.RawMessage) error {
		switch t {
		case "library":
			var r libraryRow
			if err := json.Unmarshal(raw, &r); err != nil {
				return ErrArchive
			}
			l, err := s.library.CreateLibrary(ctx, r.Name)
			if err != nil {
				return fmt.Errorf("%w: library: %w", ErrArchive, err)
			}
			libID = l.ID
			rep.Libraries++
			rep.LibraryIDs = append(rep.LibraryIDs, l.ID)
			if len(r.Settings) > 0 && string(r.Settings) != "null" {
				if _, err := s.library.UpdateLibrary(ctx, l.ID, l.Name, r.Settings); err != nil {
					return fmt.Errorf("%w: library settings: %w", ErrArchive, err)
				}
			}
		case "edition":
			var r editionRow
			if json.Unmarshal(raw, &r) != nil {
				return ErrArchive
			}
			e, created, err := s.catalog.Create(ctx, p.UserID, catalog.EditionInput{ISBN: r.ISBN13, Title: r.Title, Subtitle: r.Subtitle,
				Authors: r.Authors, Publisher: r.Publisher, Year: r.Year, Month: r.Month, Day: r.Day, Language: r.Language, Pages: r.Pages, Description: r.Description,
				Series: r.SeriesName, SeriesPos: r.SeriesPosition, Contributors: r.Contributors, ListPrice: r.ListPrice}, "", map[string]catalog.Provenance{"title": {Provider: "import"}})
			if err != nil {
				return fmt.Errorf("%w: edition %q: %w", ErrArchive, r.Title, err)
			}
			if created {
				rep.Editions++
			}
			editions[r.Key] = e
			if r.CoverSHA != "" && created && e.CoverID == nil { // never fill covers of editions other users already share
				if _, ok := a.covers[r.CoverSHA]; ok {
					*covers = append(*covers, importCover{editionID: e.ID, sha: r.CoverSHA})
				}
			}
		case "place":
			var r placeRow
			if json.Unmarshal(raw, &r) != nil {
				return ErrArchive
			}
			in := library.PlaceInput{Name: r.Name, Kind: r.Kind, Position: r.Position}
			if r.Parent != "" {
				pid, ok := places[r.Parent]
				if !ok {
					return fmt.Errorf("%w: place parent", ErrArchive)
				}
				in.ParentID = &pid
			}
			pl, err := s.library.CreatePlace(ctx, libID, in)
			if err != nil {
				return fmt.Errorf("%w: place: %w", ErrArchive, err)
			}
			places[r.Key], keys[r.Key] = pl.ID, pl.ID
			rep.Places++
		case "instance":
			var r instanceRow
			if json.Unmarshal(raw, &r) != nil {
				return ErrArchive
			}
			e, ok := editions[r.Edition]
			if !ok {
				return fmt.Errorf("%w: instance edition", ErrArchive)
			}
			in := library.InstanceInput{EditionID: e.ID, Kind: r.Kind, Condition: r.Condition, Notes: r.Notes, AcquiredOn: parseDay(r.AcquiredOn), ToCheck: &r.ToCheck}
			in.Format = &r.Format
			if r.PriceCents != nil {
				in.Price = &library.Money{Cents: *r.PriceCents, Currency: r.Currency}
			}
			if r.Place != "" {
				if pid, ok := places[r.Place]; ok {
					in.PlaceID = &pid
				}
			}
			inst, err := s.library.AddInstance(ctx, libID, in, "")
			if err != nil {
				return fmt.Errorf("%w: instance: %w", ErrArchive, err)
			}
			instances[r.Key] = inst.ID
			rep.Instances++
		case "list":
			var r listRow
			if json.Unmarshal(raw, &r) != nil {
				return ErrArchive
			}
			l, err := s.lists.Create(ctx, r.Name, &libID)
			if err != nil {
				return fmt.Errorf("%w: list: %w", ErrArchive, err)
			}
			listIDs[r.Key], keys[r.Key] = l.ID, l.ID
			rep.Lists++
		case "list_item":
			return s.importItem(ctx, raw, listIDs, editions, rep)
		case "loan":
			return s.importLoan(ctx, raw, libID, instances, rep)
		case "label":
			return s.importLabel(ctx, raw, &libID, labelled, rep)
		case "label_book":
			return importLabelBook(raw, labelled)
		case "label_link":
			return s.importLabelLink(ctx, raw, labelled)
		case "attachment":
			return s.importFile(ctx, a, raw, instances, places, rep)
		}
		return nil
	})
}

func (s *Service) importItem(ctx context.Context, raw json.RawMessage, listIDs map[string]uuid.UUID, editions map[string]dbsqlc.Edition, rep *ImportReport) error {
	var r listItemRow
	if json.Unmarshal(raw, &r) != nil {
		return ErrArchive
	}
	lid, ok := listIDs[r.List]
	if !ok {
		return fmt.Errorf("%w: list item without list", ErrArchive)
	}
	in := lists.ItemInput{Title: r.Title, Authors: r.Authors, SeriesName: r.SeriesName, SeriesPosition: r.SeriesPosition, Note: r.Note}
	if _, _, err := catalog.NormalizeISBN(r.ISBN13); err == nil {
		in.ISBN13 = r.ISBN13
	}
	if _, err := s.lists.AddItem(ctx, lid, in); err != nil {
		return fmt.Errorf("%w: list item: %w", ErrArchive, err)
	}
	rep.ListItems++
	_ = editions
	return nil
}

func (s *Service) importLoan(ctx context.Context, raw json.RawMessage, libID uuid.UUID, instances map[string]uuid.UUID, rep *ImportReport) error {
	var r loanRow
	if json.Unmarshal(raw, &r) != nil {
		return ErrArchive
	}
	var (
		l   dbsqlc.Loan
		err error
	)
	switch r.Direction {
	case "lent":
		iid, ok := instances[r.Instance]
		if !ok {
			return nil // the copy was not exported (deleted): the loan has nothing to attach to
		}
		l, err = s.loans.Lend(ctx, loans.LendInput{InstanceID: iid, Counterparty: r.Counterparty, DueOn: parseDay(r.DueOn), LentOn: parseDay(r.LentOn), Notes: r.Notes})
	case "borrowed":
		l, err = s.loans.Borrow(ctx, loans.BorrowInput{LibraryID: libID, Title: r.Title, Counterparty: r.Counterparty, DueOn: parseDay(r.DueOn), LentOn: parseDay(r.LentOn), Notes: r.Notes})
	default:
		return ErrArchive
	}
	if err != nil {
		return fmt.Errorf("%w: loan: %w", ErrArchive, err)
	}
	if d := parseDay(r.ReturnedOn); d != nil {
		if _, err := s.loans.Return(ctx, l.ID, d); err != nil {
			return err
		}
	}
	rep.Loans++
	return nil
}

// ImportAccount restores personal data into the caller's account: contacts, personal lists,
// reading status, grades, and each library of the archive as a new library. The profile is read
// but never applied (an import must not change your email or sign-in).
func (s *Service) ImportAccount(ctx context.Context, r io.Reader) (ImportReport, error) {
	var rep ImportReport
	p, err := authz.From(ctx)
	if err != nil {
		return rep, err
	}
	if !p.HasScope("write") {
		return rep, authz.ErrForbidden
	}
	select {
	case s.imports <- struct{}{}:
		defer func() { <-s.imports }()
	default:
		return rep, ErrBusy
	}
	a, err := readArchive(r, s.fileSink(ctx))
	if err != nil {
		return rep, err
	}
	defer a.Close()
	acc, ok := a.entries["account.ndjson"]
	if !ok {
		return rep, fmt.Errorf("%w: no account.ndjson", ErrArchive)
	}
	if err := validateAccountArchive(a, acc); err != nil {
		return rep, err
	}
	if err := s.registerNames(ctx, FormatAccount, acc); err != nil {
		return rep, err
	}
	for name, data := range a.entries {
		if strings.HasPrefix(name, "libraries/") {
			if err := s.registerNames(ctx, FormatLibrary, data); err != nil {
				return rep, err
			}
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return rep, fmt.Errorf("account: begin account import: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	committedService := s
	s = s.withImportTx(tx)
	var covers []importCover
	listIDs := map[string]uuid.UUID{}
	keys := map[string]uuid.UUID{}
	var files []string
	var private []line // private labels, applied once the libraries exist
	err = each(acc, FormatAccount, func(t string, raw json.RawMessage) error {
		switch t {
		case "contact":
			var c contactRow
			if json.Unmarshal(raw, &c) != nil {
				return ErrArchive
			}
			if _, err := s.loans.CreateContact(ctx, c.Name, c.Email, c.Notes); err != nil {
				return fmt.Errorf("%w: contact: %w", ErrArchive, err)
			}
			rep.Contacts++
		case "list":
			var l listRow
			if json.Unmarshal(raw, &l) != nil {
				return ErrArchive
			}
			var dst dbsqlc.List
			var err error
			if l.Kind == "wishlist" {
				dst, err = s.lists.Wishlist(ctx)
			} else {
				dst, err = s.lists.Create(ctx, l.Name, nil)
				rep.Lists++
			}
			if err != nil {
				return fmt.Errorf("%w: list: %w", ErrArchive, err)
			}
			listIDs[l.Key], keys[l.Key] = dst.ID, dst.ID
		case "list_item":
			return s.importItem(ctx, raw, listIDs, nil, &rep)
		case "past_reading":
			var rr readingRow
			if json.Unmarshal(raw, &rr) != nil {
				return ErrArchive
			}
			e, err := s.bookFor(ctx, p.UserID, rr.Book)
			if err != nil {
				return fmt.Errorf("%w: reading book: %w", ErrArchive, err)
			}
			if _, err := s.reading.AddReading(ctx, e.WorkID, rr.Status, parseDay(rr.StartedOn), parseDay(rr.FinishedOn)); err != nil {
				return fmt.Errorf("%w: past reading: %w", ErrArchive, err)
			}
		case "reading":
			var rr readingRow
			if json.Unmarshal(raw, &rr) != nil {
				return ErrArchive
			}
			e, err := s.bookFor(ctx, p.UserID, rr.Book)
			if err != nil {
				return fmt.Errorf("%w: reading book: %w", ErrArchive, err)
			}
			if _, err := s.reading.SetStatus(ctx, e.WorkID, rr.Status, parseDay(rr.StartedOn), parseDay(rr.FinishedOn)); err != nil {
				return fmt.Errorf("%w: reading status: %w", ErrArchive, err)
			}
			rep.Reading++
		case "grade":
			var g gradeRow
			if json.Unmarshal(raw, &g) != nil {
				return ErrArchive
			}
			e, err := s.bookFor(ctx, p.UserID, g.Book)
			if err != nil {
				return fmt.Errorf("%w: grade book: %w", ErrArchive, err)
			}
			if _, err := s.reading.SetGrade(ctx, e.WorkID, g.Grade, g.Comment); err != nil {
				return fmt.Errorf("%w: grade: %w", ErrArchive, err)
			}
			rep.Grades++
		case "label", "label_book", "label_link":
			private = append(private, line{t, raw})
		case "library":
			var lr libraryRefRow
			if json.Unmarshal(raw, &lr) != nil || !strings.HasPrefix(lr.File, "libraries/") {
				return ErrArchive
			}
			if len(files) >= maxImportLibraries {
				return fmt.Errorf("%w: too many libraries", ErrArchive)
			}
			files = append(files, lr.File)
		}
		return nil
	})
	if err != nil {
		return ImportReport{}, err
	}
	slices.Sort(files)
	files = slices.Compact(files) // a file listed twice is imported once
	for _, f := range files {
		data, ok := a.entries[f]
		if !ok {
			return ImportReport{}, fmt.Errorf("%w: missing %s", ErrArchive, f)
		}
		if err := s.importLibrary(ctx, a, data, &rep, &covers, keys); err != nil {
			return ImportReport{}, err
		}
	}
	labelled := s.newLabelImport(keys)
	for _, l := range private {
		var err error
		switch l.T {
		case "label":
			err = s.importLabel(ctx, l.R, nil, labelled, &rep)
		case "label_book":
			err = importLabelBook(l.R, labelled)
		default:
			err = s.importLabelLink(ctx, l.R, labelled)
		}
		if err != nil {
			return ImportReport{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ImportReport{}, fmt.Errorf("account: commit account import: %w", err)
	}
	committedService.importCovers(ctx, a, covers)
	return rep, nil
}

// registerNames registers the authors and series of the books an archive file will create, before
// the import's transaction starts (see catalog.RegisterNames).
func (s *Service) registerNames(ctx context.Context, format string, data []byte) error {
	var authors, series []string
	err := each(data, format, func(t string, raw json.RawMessage) error {
		switch t {
		case "edition", "reading", "past_reading", "grade":
		default:
			return nil
		}
		var r struct {
			Authors    []string `json:"authors"`
			SeriesName string   `json:"series_name"`
			Book       struct {
				Authors []string `json:"authors"`
			} `json:"book"`
			Contributors []providers.Contributor `json:"contributors"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return ErrArchive
		}
		authors = append(append(authors, r.Authors...), r.Book.Authors...)
		series = append(series, r.SeriesName)
		for _, c := range r.Contributors {
			authors = append(authors, c.Name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.catalog.RegisterNames(ctx, authors, series)
}

// bookFor finds or creates the edition a personal record refers to.
func (s *Service) bookFor(ctx context.Context, userID uuid.UUID, b bookRef) (dbsqlc.Edition, error) {
	e, _, err := s.catalog.Create(ctx, userID, catalog.EditionInput{ISBN: b.ISBN13, Title: b.Title, Authors: b.Authors}, "",
		map[string]catalog.Provenance{"title": {Provider: "import"}})
	return e, err
}

// ---- deletion

// ErrSoleAdmin lists shared libraries the user alone administers.
type ErrSoleAdmin struct{ Libraries []string }

func (e *ErrSoleAdmin) Error() string {
	return "you are the only administrator of shared libraries (" + strings.Join(e.Libraries, ", ") + "): give another member the admin role first, or delete with promotion"
}

// ErrLastInstanceAdmin is returned when deleting the last instance administrator.
var ErrLastInstanceAdmin = errors.New("this is the last instance administrator")

// Delete removes an account and everything that belongs only to it. Libraries it alone uses are
// deleted with their copies; a shared library it alone administers blocks the deletion, or, with
// promote, passes to its most privileged other member. Books, covers and works of the shared
// catalog stay (they are shared). The caller must be the account itself or an instance
// administrator; confirming credentials is the caller's job.
func (s *Service) Delete(ctx context.Context, target uuid.UUID, promote bool) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	if p.UserID != target && !p.IsAdmin {
		return authz.ErrForbidden
	}
	if !p.HasScope("write") {
		return authz.ErrForbidden
	}
	u, err := s.q.GetUser(ctx, target)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNotFound
	}
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('biblisann.register'))"); err != nil {
		return err
	}
	if u.IsAdmin && u.DisabledAt == nil {
		if n, err := q.CountAdminUsers(ctx); err != nil {
			return err
		} else if n <= 1 {
			return ErrLastInstanceAdmin
		}
	}
	memberships, err := q.ListMembershipsOfUser(ctx, target)
	if err != nil {
		return err
	}
	var blocked []string
	for _, m := range memberships {
		if m.Role != "admin" {
			continue
		}
		members, err := q.ListLibraryMembers(ctx, m.LibraryID)
		if err != nil {
			return err
		}
		otherAdmin := false
		var best *dbsqlc.ListLibraryMembersRow
		for i, o := range members {
			if o.UserID == target {
				continue
			}
			if o.Role == "admin" {
				otherAdmin = true
			}
			if best == nil || rank(o.Role) > rank(best.Role) {
				best = &members[i]
			}
		}
		if otherAdmin {
			continue
		}
		shares, err := q.CountLibraryGroupShares(ctx, m.LibraryID)
		if err != nil {
			return err
		}
		switch {
		case best == nil && shares == 0:
			if err := q.DeleteLibrary(ctx, m.LibraryID); err != nil {
				return err
			}
		case best != nil && promote && best.Role != "custom":
			if err := q.ShareWithUser(ctx, dbsqlc.ShareWithUserParams{LibraryID: m.LibraryID, UserID: best.UserID, Role: "admin"}); err != nil {
				return err
			}
		case best != nil && promote: // a custom profile cannot simply be raised: replace it by admin
			if err := q.ShareWithUser(ctx, dbsqlc.ShareWithUserParams{LibraryID: m.LibraryID, UserID: best.UserID, Role: "admin"}); err != nil {
				return err
			}
		default:
			blocked = append(blocked, m.Name)
		}
	}
	if len(blocked) > 0 {
		return &ErrSoleAdmin{Libraries: blocked}
	}
	if err := q.DeleteUser(ctx, target); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func rank(role string) int {
	switch role {
	case "admin":
		return 3
	case "edit":
		return 2
	case "custom":
		return 1
	}
	return 0
}
