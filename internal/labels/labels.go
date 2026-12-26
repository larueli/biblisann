// Package labels implements labels: a name and a colour that a library shares or a user keeps to
// themselves, put on books, authors, series, places and lists (ADR 0034).
package labels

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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

// Errors.
var (
	ErrInvalid  = errors.New("invalid label")
	ErrConflict = errors.New("a label has this name already")
)

// Kind is what a label is put on.
type Kind string

// The kinds of things that can be labelled. A label on a work covers its editions and copies.
const (
	Works   Kind = "works"
	Authors Kind = "authors"
	Series  Kind = "series"
	Places  Kind = "places"
	Lists   Kind = "lists"
)

// Limits.
const (
	MaxPerOwner      = 200    // labels of one library or one user
	MaxLinksPerOwner = 20_000 // things those labels are on; an export holds them all
	maxNameRunes     = 100
)

// Colors is the palette a label takes its colour from.
var Colors = []string{"gray", "red", "orange", "amber", "green", "teal", "blue", "purple", "pink"}

// Label is a label. LibraryID is nil for a private one.
type Label struct {
	ID        uuid.UUID
	Name      string
	Color     string
	LibraryID *uuid.UUID
}

// Access is what labels need from the library service.
type Access interface {
	RequirePerm(ctx context.Context, q *dbsqlc.Queries, libraryID uuid.UUID, perm string) (*authz.Principal, error)
	Readable(ctx context.Context) ([]uuid.UUID, error)
}

// Service is the labels service.
type Service struct {
	q      *dbsqlc.Queries
	access Access
}

// NewService creates the service.
func NewService(pool *pgxpool.Pool, a Access) *Service {
	return &Service{q: dbsqlc.New(pool), access: a}
}

// WithTx returns a transaction-bound service using the provided access checker.
func (s *Service) WithTx(tx pgx.Tx, access Access) *Service {
	return &Service{q: s.q.WithTx(tx), access: access}
}

func toLabel(l dbsqlc.Label) Label {
	return Label{ID: l.ID, Name: l.Name, Color: l.Color, LibraryID: l.LibraryID}
}

func toLabels(rows []dbsqlc.Label) []Label {
	out := make([]Label, len(rows))
	for i, r := range rows {
		out[i] = toLabel(r)
	}
	return out
}

// principal returns the caller, whose token must allow reading or writing.
func principal(ctx context.Context, write bool) (*authz.Principal, error) {
	p, err := authz.From(ctx)
	if err != nil {
		return nil, err
	}
	if !p.HasScope("write") && (write || !p.HasScope("read")) {
		return nil, authz.ErrForbidden
	}
	return p, nil
}

// List returns the labels the caller may see: their own, and those of the libraries they read.
func (s *Service) List(ctx context.Context) ([]Label, error) {
	p, err := principal(ctx, false)
	if err != nil {
		return nil, err
	}
	libraries, err := s.access.Readable(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListLabels(ctx, dbsqlc.ListLabelsParams{UserID: p.UserID, Libraries: libraries})
	if err != nil {
		return nil, fmt.Errorf("labels: list: %w", err)
	}
	return toLabels(rows), nil
}

// CleanName returns the name a label would be stored under, or ErrInvalid.
func (s *Service) CleanName(ctx context.Context, name string) (string, error) {
	// Bounded before it reaches the database, which also refuses NUL and invalid UTF-8.
	if len(name) > 4*maxNameRunes || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return "", ErrInvalid
	}
	name, err := s.q.CleanLabelName(ctx, name)
	if err != nil {
		return "", fmt.Errorf("labels: clean name: %w", err)
	}
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return "", ErrInvalid
	}
	return name, nil
}

func conflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrConflict
	}
	return err
}

// Create adds a label: shared in a library when libraryID is set, private otherwise.
func (s *Service) Create(ctx context.Context, name, color string, libraryID *uuid.UUID) (Label, error) {
	p, err := principal(ctx, true)
	if err != nil {
		return Label{}, err
	}
	params := dbsqlc.CreateLabelParams{Color: color, LibraryID: libraryID}
	if libraryID == nil {
		params.OwnerID = &p.UserID
	} else if _, err := s.access.RequirePerm(ctx, nil, *libraryID, authz.PermWrite); err != nil {
		return Label{}, err
	}
	if !slices.Contains(Colors, color) {
		return Label{}, ErrInvalid
	}
	if params.Name, err = s.CleanName(ctx, name); err != nil {
		return Label{}, err
	}
	n, err := s.q.CountLabels(ctx, dbsqlc.CountLabelsParams{LibraryID: params.LibraryID, OwnerID: params.OwnerID})
	if err != nil {
		return Label{}, fmt.Errorf("labels: count: %w", err)
	}
	if n >= MaxPerOwner { // a soft bound: concurrent creations may pass it by a few
		return Label{}, ErrInvalid
	}
	l, err := s.q.CreateLabel(ctx, params)
	if err != nil {
		return Label{}, conflict(err)
	}
	return toLabel(l), nil
}

// label loads a label and checks the caller may see it, or with write, change it and where it is
// put in its library (perm). A label the caller may not see does not exist.
func (s *Service) label(ctx context.Context, id uuid.UUID, perm string) (dbsqlc.Label, *authz.Principal, error) {
	p, err := principal(ctx, true)
	if err != nil {
		return dbsqlc.Label{}, nil, err
	}
	l, err := s.q.GetLabel(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, nil, authz.ErrNotFound
	}
	if err != nil {
		return l, nil, fmt.Errorf("labels: get: %w", err)
	}
	if l.OwnerID != nil {
		if *l.OwnerID != p.UserID {
			return l, nil, authz.ErrNotFound
		}
		return l, p, nil
	}
	_, err = s.access.RequirePerm(ctx, nil, *l.LibraryID, perm)
	return l, p, err
}

// Update renames or recolours a label; nil leaves a field as it is.
func (s *Service) Update(ctx context.Context, id uuid.UUID, name, color *string) error {
	l, _, err := s.label(ctx, id, authz.PermWrite)
	if err != nil {
		return err
	}
	if name != nil {
		if l.Name, err = s.CleanName(ctx, *name); err != nil {
			return err
		}
	}
	if color != nil {
		if !slices.Contains(Colors, *color) {
			return ErrInvalid
		}
		l.Color = *color
	}
	return conflict(s.q.UpdateLabel(ctx, dbsqlc.UpdateLabelParams{ID: id, Name: l.Name, Color: l.Color}))
}

// Delete removes a label from everything and forgets it.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if _, _, err := s.label(ctx, id, authz.PermWrite); err != nil {
		return err
	}
	return s.q.DeleteLabel(ctx, id)
}

// applyPerm is what putting a shared label on a thing of its library takes.
func applyPerm(kind Kind) (string, bool) {
	switch kind {
	case Works, Authors, Series:
		return authz.PermWrite, true
	case Places:
		return authz.PermPlace, true
	case Lists:
		return authz.PermList, true
	}
	return "", false
}

func (s *Service) visible(ctx context.Context, kind Kind, target uuid.UUID, libraries []uuid.UUID, userID *uuid.UUID) error {
	ok, err := s.q.LabelTargetVisible(ctx, dbsqlc.LabelTargetVisibleParams{
		Kind: string(kind), Target: target, Libraries: libraries, UserID: userID})
	if err != nil {
		return fmt.Errorf("labels: target: %w", err)
	}
	if !ok {
		return authz.ErrNotFound
	}
	return nil
}

// Apply puts a label on a thing. A shared label goes on what its library holds; a private one on
// anything its owner can see. Applying it again changes nothing.
func (s *Service) Apply(ctx context.Context, id uuid.UUID, kind Kind, target uuid.UUID) error {
	return s.Batch().Apply(ctx, id, kind, target)
}

// Batch applies many labels in a row, looking up once what stays the same between them: the
// caller's libraries and how many links each owner has. Not safe for concurrent use.
type Batch struct {
	s         *Service
	libraries []uuid.UUID // nil until a private label needs them
	links     map[uuid.UUID]int64
}

// Batch starts a batch. Libraries joined after its first private label are not seen by it.
func (s *Service) Batch() *Batch {
	return &Batch{s: s, links: map[uuid.UUID]int64{}}
}

// Apply is Service.Apply within the batch.
func (b *Batch) Apply(ctx context.Context, id uuid.UUID, kind Kind, target uuid.UUID) error {
	perm, ok := applyPerm(kind)
	if !ok {
		return authz.ErrNotFound
	}
	l, p, err := b.s.label(ctx, id, perm)
	if err != nil {
		return err
	}
	if l.LibraryID != nil {
		err = b.s.visible(ctx, kind, target, []uuid.UUID{*l.LibraryID}, nil)
	} else {
		if b.libraries == nil {
			b.libraries, err = b.s.access.Readable(ctx)
		}
		if err == nil {
			err = b.s.visible(ctx, kind, target, b.libraries, &p.UserID)
		}
	}
	if err != nil {
		return err
	}
	return b.link(ctx, l, kind, target)
}

// link adds the link, within the owner's bound (soft: concurrent requests may pass it by a few).
func (b *Batch) link(ctx context.Context, l dbsqlc.Label, kind Kind, target uuid.UUID) error {
	var owner uuid.UUID
	if l.LibraryID != nil {
		owner = *l.LibraryID
	} else {
		owner = *l.OwnerID
	}
	n, known := b.links[owner]
	if !known {
		var err error
		if n, err = b.s.q.CountLinks(ctx, dbsqlc.CountLinksParams{LibraryID: l.LibraryID, OwnerID: l.OwnerID}); err != nil {
			return fmt.Errorf("labels: count links: %w", err)
		}
		b.links[owner] = n
	}
	if n >= MaxLinksPerOwner {
		exists, err := b.s.q.LinkExists(ctx, dbsqlc.LinkExistsParams{LabelID: l.ID, Kind: string(kind), Target: target})
		if err != nil {
			return fmt.Errorf("labels: link: %w", err)
		}
		if !exists {
			return ErrInvalid
		}
		return nil
	}
	added, err := b.s.q.LinkLabel(ctx, dbsqlc.LinkLabelParams{LabelID: l.ID, Kind: string(kind), Target: target})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" { // deleted or merged since it was checked
		return authz.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("labels: link: %w", err)
	}
	b.links[owner] = n + added
	return nil
}

// Remove takes a label off a thing, which need not be in the library any more.
func (s *Service) Remove(ctx context.Context, id uuid.UUID, kind Kind, target uuid.UUID) error {
	perm, ok := applyPerm(kind)
	if !ok {
		return authz.ErrNotFound
	}
	if _, _, err := s.label(ctx, id, perm); err != nil {
		return err
	}
	return s.q.UnlinkLabel(ctx, dbsqlc.UnlinkLabelParams{LabelID: id, Kind: string(kind), Target: target})
}

// On returns the labels of a thing the caller can see: their own, and those of the libraries they
// read.
func (s *Service) On(ctx context.Context, kind Kind, target uuid.UUID) ([]Label, error) {
	p, err := principal(ctx, false)
	if err != nil {
		return nil, err
	}
	libraries, err := s.access.Readable(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.visible(ctx, kind, target, libraries, &p.UserID); err != nil {
		return nil, err
	}
	rows, err := s.q.LabelsOn(ctx, dbsqlc.LabelsOnParams{Kind: string(kind), Target: target, UserID: p.UserID, Libraries: libraries})
	if err != nil {
		return nil, fmt.Errorf("labels: of target: %w", err)
	}
	return toLabels(rows), nil
}
