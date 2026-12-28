package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/imaging"
	"github.com/larueli/biblisann/internal/storage"
)

// Errors.
var (
	ErrInvalid    = errors.New("invalid file")
	ErrTooLarge   = errors.New("the file is too large")
	ErrQuota      = errors.New("the library has no room left for files")
	ErrType       = errors.New("this type of file is not allowed")
	ErrNotPicture = errors.New("a cover must be a JPEG, PNG or GIF picture")
)

const (
	maxPerTarget = 100
	maxNameRunes = 200
	// KeySuffix marks the storage keys of this package, beside the covers.
	KeySuffix = ".file"
)

// Limits are the operator's bounds. MaxBytes 0 turns uploads off; LibraryBytes 0 means no total
// bound; no Types means any.
type Limits struct {
	MaxBytes     int64
	LibraryBytes int64
	Types        []string // extensions without the dot, in lower case
}

// Target is what a file is kept with: a copy or a place, never both.
type Target struct {
	Instance uuid.UUID
	Place    uuid.UUID
}

// File describes a stored file.
type File struct {
	ID      uuid.UUID
	Role    string // file, back or spine
	Name    string
	Picture bool // encoded again by us, so it may be shown
	Size    int64
	Created time.Time
}

// Access is what files need from the library service.
type Access interface {
	RequirePerm(ctx context.Context, q *dbsqlc.Queries, libraryID uuid.UUID, perm string) (*authz.Principal, error)
}

// Service is the files service.
type Service struct {
	pool interface {
		Begin(context.Context) (pgx.Tx, error)
	}
	q      *dbsqlc.Queries
	store  storage.Store
	access Access
	limits Limits
}

// NewService creates the service.
func NewService(pool *pgxpool.Pool, store storage.Store, access Access, limits Limits) *Service {
	return &Service{pool: pool, q: dbsqlc.New(pool), store: store, access: access, limits: limits}
}

// WithTx returns a service working in tx, with the library service of the same transaction.
func (s *Service) WithTx(tx pgx.Tx, access Access) *Service {
	copy := *s
	copy.pool, copy.q, copy.access = tx, s.q.WithTx(tx), access
	return &copy
}

// MaxBytes is the largest file accepted.
func (s *Service) MaxBytes() int64 { return s.limits.MaxBytes }

// LibraryBytes is what one library may hold; 0 means no bound.
func (s *Service) LibraryBytes() int64 { return s.limits.LibraryBytes }

// owner is the library a target belongs to, and the columns that point at it.
type owner struct {
	library  uuid.UUID
	instance *uuid.UUID
	place    *uuid.UUID
}

// authorize resolves a target and checks the caller may read it, or with write, change it. What
// the caller may not see does not exist.
func (s *Service) authorize(ctx context.Context, t Target, write bool) (owner, *authz.Principal, error) {
	var o owner
	perm := authz.PermRead
	switch {
	case (t.Instance == uuid.Nil) == (t.Place == uuid.Nil):
		return o, nil, ErrInvalid
	case t.Instance != uuid.Nil:
		inst, err := s.q.GetInstance(ctx, t.Instance)
		if err != nil {
			return o, nil, missing(err)
		}
		o = owner{library: inst.LibraryID, instance: &inst.ID}
		if write {
			perm = authz.PermWrite
		}
	default:
		pl, err := s.q.GetPlace(ctx, t.Place)
		if err != nil {
			return o, nil, missing(err)
		}
		o = owner{library: pl.LibraryID, place: &pl.ID}
		if write {
			perm = authz.PermPlace
		}
	}
	p, err := s.access.RequirePerm(ctx, nil, o.library, perm)
	return o, p, err
}

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.ErrNotFound
	}
	return fmt.Errorf("files: %w", err)
}

// cleanName keeps the last part of a name, without the characters that could disguise it.
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError {
			return -1
		}
		if r == '\\' {
			return '/'
		}
		return r
	}, name)
	name = strings.TrimSpace(name[strings.LastIndex(name, "/")+1:])
	if strings.Trim(name, ".") == "" {
		return ""
	}
	if r := []rune(name); len(r) > maxNameRunes {
		ext := []rune(path.Ext(name))
		if len(ext) > 20 {
			ext = nil
		}
		name = string(r[:maxNameRunes-len(ext)]) + string(ext)
	}
	return name
}

// Staged is content already in the store, not yet kept with anything. The garbage collection
// removes it after its grace period if nothing claims it.
type Staged struct {
	Sum     []byte
	Picture bool
	Size    int64
}

// prepare bounds the data, and encodes again what reads as a picture, which drops its metadata
// and anything hidden in it. The rest is kept as it is, to be downloaded.
func (s *Service) prepare(data []byte) ([]byte, bool, error) {
	switch {
	case len(data) == 0:
		return nil, false, ErrInvalid
	case int64(len(data)) > s.limits.MaxBytes:
		return nil, false, ErrTooLarge
	}
	encoded, err := imaging.Photo(data)
	switch {
	case err == nil:
		return encoded, true, nil
	case errors.Is(err, imaging.ErrUnsupported):
		return data, false, nil
	}
	return nil, false, err
}

// Stage stores the content of a file ahead of Attach, for an import that reads its files before
// it knows what they belong to. It checks no permission: the caller must have checked that the
// user may import.
func (s *Service) Stage(ctx context.Context, data []byte) (Staged, error) {
	data, picture, err := s.prepare(data)
	switch {
	case errors.Is(err, ErrTooLarge):
		return Staged{}, ErrTooLarge
	case err != nil:
		return Staged{}, ErrInvalid
	}
	sum := sha256.Sum256(data)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.q.WithTx(tx).UpsertBlob(ctx, dbsqlc.UpsertBlobParams{Sha256: sum[:], Size: int64(len(data))}); err != nil {
			return err
		}
		return s.store.Put(ctx, key(sum[:]), data)
	})
	if err != nil {
		return Staged{}, fmt.Errorf("files: stage: %w", err)
	}
	return Staged{Sum: sum[:], Picture: picture, Size: int64(len(data))}, nil
}

// Add keeps a file with a copy or a place. The role "back" or "spine" is the picture of that
// side of a copy, of which there is one: a new one takes its place.
func (s *Service) Add(ctx context.Context, t Target, role, name string, data []byte) (File, error) {
	o, p, err := s.authorize(ctx, t, true)
	if err != nil {
		return File{}, err
	}
	data, picture, err := s.prepare(data)
	if err != nil {
		return File{}, err
	}
	sum := sha256.Sum256(data)
	return s.keep(ctx, o, p, role, name, Staged{Sum: sum[:], Picture: picture, Size: int64(len(data))}, data)
}

// Attach keeps staged content with a copy or a place, under the same rules as Add.
func (s *Service) Attach(ctx context.Context, t Target, role, name string, staged Staged) (File, error) {
	o, p, err := s.authorize(ctx, t, true)
	if err != nil {
		return File{}, err
	}
	return s.keep(ctx, o, p, role, name, staged, nil)
}

// keep records a file, within the bounds of its target and library. data is what still has to be
// written to the store: nil for staged content.
func (s *Service) keep(ctx context.Context, o owner, p *authz.Principal, role, name string, st Staged, data []byte) (File, error) {
	name = cleanName(name)
	cover := role == "back" || role == "spine"
	switch {
	case name == "" || (role != "file" && !cover) || (cover && o.instance == nil):
		return File{}, ErrInvalid
	case cover && !st.Picture:
		return File{}, ErrNotPicture
	}
	if st.Picture {
		name = strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
		if name == ".jpg" {
			name = "picture.jpg"
		}
	}
	if len(s.limits.Types) > 0 && !slices.Contains(s.limits.Types, strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))) {
		return File{}, ErrType
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return File{}, fmt.Errorf("files: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LockLibraryFiles(ctx, o.library); err != nil {
		return File{}, fmt.Errorf("files: lock: %w", err)
	}
	if cover {
		if err := q.ReplaceCover(ctx, dbsqlc.ReplaceCoverParams{InstanceID: o.instance, Role: role}); err != nil {
			return File{}, fmt.Errorf("files: replace: %w", err)
		}
	}
	n, err := q.CountAttachments(ctx, dbsqlc.CountAttachmentsParams{InstanceID: o.instance, PlaceID: o.place})
	if err != nil {
		return File{}, fmt.Errorf("files: count: %w", err)
	}
	if n >= maxPerTarget {
		return File{}, ErrQuota
	}
	used, err := q.LibraryFileBytes(ctx, o.library)
	if err != nil {
		return File{}, fmt.Errorf("files: size: %w", err)
	}
	if s.limits.LibraryBytes > 0 && used+st.Size > s.limits.LibraryBytes {
		return File{}, ErrQuota
	}
	if err := q.UpsertBlob(ctx, dbsqlc.UpsertBlobParams{Sha256: st.Sum, Size: st.Size}); err != nil {
		return File{}, fmt.Errorf("files: blob: %w", err)
	}
	if data != nil {
		if err := s.store.Put(ctx, key(st.Sum), data); err != nil {
			return File{}, fmt.Errorf("files: store: %w", err)
		}
	}
	row, err := q.CreateAttachment(ctx, dbsqlc.CreateAttachmentParams{LibraryID: o.library, InstanceID: o.instance,
		PlaceID: o.place, Role: role, Name: name, Picture: st.Picture, Sha256: st.Sum, CreatedBy: &p.UserID})
	if err != nil {
		return File{}, fmt.Errorf("files: create: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return File{}, fmt.Errorf("files: commit: %w", err)
	}
	return File{ID: row.ID, Role: row.Role, Name: row.Name, Picture: row.Picture, Size: st.Size, Created: row.CreatedAt}, nil
}

// Kept is a file of a library with what it belongs to, for an export.
type Kept struct {
	Target Target
	Role   string
	Name   string
	Sum    []byte
	Size   int64
}

// OfLibrary lists the files of a library, for anyone who may read it.
func (s *Service) OfLibrary(ctx context.Context, libraryID uuid.UUID) ([]Kept, error) {
	if _, err := s.access.RequirePerm(ctx, nil, libraryID, authz.PermRead); err != nil {
		return nil, err
	}
	rows, err := s.q.ListLibraryAttachments(ctx, libraryID)
	if err != nil {
		return nil, fmt.Errorf("files: list library: %w", err)
	}
	out := make([]Kept, len(rows))
	for i, r := range rows {
		out[i] = Kept{Role: r.Role, Name: r.Name, Sum: r.Sha256, Size: r.Size}
		if r.InstanceID != nil {
			out[i].Target.Instance = *r.InstanceID
		}
		if r.PlaceID != nil {
			out[i].Target.Place = *r.PlaceID
		}
	}
	return out, nil
}

// Content reads what OfLibrary listed. The caller has been authorized by that call.
func (s *Service) Content(ctx context.Context, sum []byte) (io.ReadCloser, error) {
	return s.store.Open(ctx, key(sum))
}

func key(sum []byte) string { return hex.EncodeToString(sum) + KeySuffix }

// List returns the files of a copy or a place, oldest first.
func (s *Service) List(ctx context.Context, t Target) ([]File, error) {
	o, _, err := s.authorize(ctx, t, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListAttachments(ctx, dbsqlc.ListAttachmentsParams{InstanceID: o.instance, PlaceID: o.place})
	if err != nil {
		return nil, fmt.Errorf("files: list: %w", err)
	}
	out := make([]File, len(rows))
	for i, r := range rows {
		out[i] = File{ID: r.ID, Role: r.Role, Name: r.Name, Picture: r.Picture, Size: r.Size, Created: r.CreatedAt}
	}
	return out, nil
}

// Open returns a file and its content, for anyone who may read its library.
func (s *Service) Open(ctx context.Context, id uuid.UUID) (File, io.ReadCloser, error) {
	r, err := s.q.GetAttachment(ctx, id)
	if err != nil {
		return File{}, nil, missing(err)
	}
	if _, err := s.access.RequirePerm(ctx, nil, r.LibraryID, authz.PermRead); err != nil {
		return File{}, nil, err
	}
	rc, err := s.store.Open(ctx, key(r.Sha256))
	if errors.Is(err, storage.ErrNotFound) {
		return File{}, nil, authz.ErrNotFound
	}
	if err != nil {
		return File{}, nil, fmt.Errorf("files: open: %w", err)
	}
	return File{ID: r.ID, Role: r.Role, Name: r.Name, Picture: r.Picture, Size: r.Size, Created: r.CreatedAt}, rc, nil
}

// Delete removes a file from its copy or place. Its content goes at the next garbage collection.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	r, err := s.q.GetAttachment(ctx, id)
	if err != nil {
		return missing(err)
	}
	// Seeing comes first, so that a stranger cannot tell a file from nothing.
	perm := authz.PermPlace
	if r.InstanceID != nil {
		perm = authz.PermWrite
	}
	if _, err := s.access.RequirePerm(ctx, nil, r.LibraryID, perm); err != nil {
		return err
	}
	if err := s.q.DeleteAttachment(ctx, id); err != nil {
		return fmt.Errorf("files: delete: %w", err)
	}
	return nil
}

// Sweep removes the content no file points at, after a grace period, and counts it.
func Sweep(ctx context.Context, pool *pgxpool.Pool, store storage.Store, graceHours int) (int64, error) {
	q := dbsqlc.New(pool)
	sums, err := q.UnheldBlobs(ctx, int32(graceHours))
	if err != nil {
		return 0, fmt.Errorf("files: unheld: %w", err)
	}
	var n int64
	var errs []error
	for _, sum := range sums {
		// One transaction each: the row stays locked until its file is gone, and stays when the
		// file cannot be removed, to be tried again.
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			rows, err := q.WithTx(tx).DeleteUnheldBlob(ctx, dbsqlc.DeleteUnheldBlobParams{Sha256: sum, GraceHours: int32(graceHours)})
			if err != nil || rows == 0 {
				return err
			}
			if err := store.Delete(ctx, key(sum)); err != nil {
				return err
			}
			n++
			return nil
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("files: sweep: %w", err))
		}
	}
	return n, errors.Join(errs...)
}
