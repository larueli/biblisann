package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/labels"
)

// exportLabels writes labels and what they are on. Only what the given libraries hold is named,
// and each book once however many labels it has.
func (s *Service) exportLabels(ctx context.Context, w *writer, rows []dbsqlc.Label, libraryID, ownerID *uuid.UUID, libraries []uuid.UUID) error {
	if len(rows) == 0 {
		return nil
	}
	for _, l := range rows {
		_ = w.add("label", labelRow{Key: l.ID.String(), Name: l.Name, Color: l.Color})
	}
	books, err := s.q.ExportLabelledBooks(ctx, dbsqlc.ExportLabelledBooksParams{LibraryID: libraryID, OwnerID: ownerID, Libraries: libraries})
	if err != nil {
		return fmt.Errorf("account: labelled books: %w", err)
	}
	named := map[uuid.UUID]bool{}
	for _, b := range books {
		named[b.WorkID] = true
		_ = w.add("label_book", labelBookRow{Key: b.WorkID.String(), Book: ref(b.Isbn13, b.Title, b.Authors)})
	}
	links, err := s.q.ExportLabelLinks(ctx, dbsqlc.ExportLabelLinksParams{LibraryID: libraryID, OwnerID: ownerID, Libraries: libraries})
	if err != nil {
		return fmt.Errorf("account: label links: %w", err)
	}
	for _, k := range links {
		row := labelLinkRow{Label: k.LabelID.String()}
		switch {
		case k.WorkID != nil && named[*k.WorkID]:
			row.Kind, row.Target = string(labels.Works), k.WorkID.String()
		case k.AuthorName != "":
			row.Kind, row.Name = string(labels.Authors), k.AuthorName
		case k.SeriesName != "":
			row.Kind, row.Name = string(labels.Series), k.SeriesName
		case k.PlaceID != nil:
			row.Kind, row.Target = string(labels.Places), k.PlaceID.String()
		case k.ListID != nil:
			row.Kind, row.Target = string(labels.Lists), k.ListID.String()
		default:
			continue // no longer held
		}
		_ = w.add("label_link", row)
	}
	return nil
}

// labelImport is what the label rows of one entry refer to.
type labelImport struct {
	ids   map[string]uuid.UUID // label key -> label
	keys  map[string]uuid.UUID // place or list key -> new id
	books map[string]bookRef   // labelled book key -> what names it
	works map[string]uuid.UUID // the same, once looked up
	batch *labels.Batch
}

func (s *Service) newLabelImport(keys map[string]uuid.UUID) labelImport {
	return labelImport{ids: map[string]uuid.UUID{}, keys: keys, books: map[string]bookRef{},
		works: map[string]uuid.UUID{}, batch: s.labels.Batch()}
}

func importLabelBook(raw json.RawMessage, li labelImport) error {
	var r labelBookRow
	if json.Unmarshal(raw, &r) != nil || !usable(r.Book.Title, 1000) || len(r.Book.Authors) > 50 {
		return ErrArchive
	}
	for _, a := range r.Book.Authors {
		if !usable(a, 300) {
			return ErrArchive
		}
	}
	li.books[r.Key] = r.Book
	return nil
}

// usable reports whether an archive string may be looked up: bounded, and storable.
func usable(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// labelledWork finds the work a labelled book is, without adding anything to the catalog.
func (s *Service) labelledWork(ctx context.Context, key string, li labelImport) (uuid.UUID, error) {
	if id, ok := li.works[key]; ok { // misses are remembered too: an archive may repeat one
		if id == uuid.Nil {
			return id, pgx.ErrNoRows
		}
		return id, nil
	}
	b, ok := li.books[key]
	if !ok {
		return uuid.Nil, fmt.Errorf("%w: label link without book", ErrArchive)
	}
	var id uuid.UUID
	err := pgx.ErrNoRows
	if isbn, _, nerr := catalog.NormalizeISBN(b.ISBN13); nerr == nil {
		id, err = s.q.WorkByISBN(ctx, isbn)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = s.q.WorkByTitleAuthors(ctx, dbsqlc.WorkByTitleAuthorsParams{Title: strings.TrimSpace(b.Title), Authors: b.Authors})
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	li.works[key] = id // uuid.Nil when there is none
	return id, err
}

// importLabel creates a label, or reuses the one of that name the owner already has.
func (s *Service) importLabel(ctx context.Context, raw json.RawMessage, libraryID *uuid.UUID, li labelImport, rep *ImportReport) error {
	var r labelRow
	if json.Unmarshal(raw, &r) != nil {
		return ErrArchive
	}
	name, err := s.labels.CleanName(ctx, r.Name)
	if err != nil {
		return fmt.Errorf("%w: label: %w", ErrArchive, err)
	}
	// Looked up first: a failed insert would abort the whole import's transaction.
	params := dbsqlc.FindLabelParams{LibraryID: libraryID, Name: name}
	if libraryID == nil {
		p, err := authz.From(ctx)
		if err != nil {
			return err
		}
		params.OwnerID = &p.UserID
	}
	existing, err := s.q.FindLabel(ctx, params)
	if err == nil {
		li.ids[r.Key] = existing.ID
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("account: find label: %w", err)
	}
	l, err := s.labels.Create(ctx, r.Name, r.Color, libraryID)
	if err != nil {
		return fmt.Errorf("%w: label: %w", ErrArchive, err)
	}
	li.ids[r.Key] = l.ID
	rep.Labels++
	return nil
}

// importLabelLink puts an imported label back on its target. A target this account cannot see
// (a book or list of somebody else's library) is left out.
func (s *Service) importLabelLink(ctx context.Context, raw json.RawMessage, li labelImport) error {
	var r labelLinkRow
	if json.Unmarshal(raw, &r) != nil {
		return ErrArchive
	}
	label, ok := li.ids[r.Label]
	if !ok {
		return fmt.Errorf("%w: label link without label", ErrArchive)
	}
	var target uuid.UUID
	var err error
	kind := labels.Kind(r.Kind)
	switch kind {
	case labels.Works:
		target, err = s.labelledWork(ctx, r.Target, li)
	case labels.Authors, labels.Series:
		if !usable(r.Name, 300) {
			return ErrArchive
		}
		if kind == labels.Authors {
			target, err = s.q.AuthorByName(ctx, r.Name)
		} else {
			target, err = s.q.SeriesByName(ctx, r.Name)
		}
	case labels.Places, labels.Lists:
		if target, ok = li.keys[r.Target]; !ok {
			return nil
		}
	default:
		return ErrArchive
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("account: label target: %w", err)
	}
	if err := li.batch.Apply(ctx, label, kind, target); err != nil && !errors.Is(err, authz.ErrNotFound) {
		return fmt.Errorf("%w: label link: %w", ErrArchive, err)
	}
	return nil
}
