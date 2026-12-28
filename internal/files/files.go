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
	pool   *pgxpool.Pool
	q      *dbsqlc.Queries
	store  storage.Store
	access Access
	limits Limits
}

// NewService creates the service.
func NewService(pool *pgxpool.Pool, store storage.Store, access Access, limits Limits) *Service {
	return &Service{pool: pool, q: dbsqlc.New(pool), store: store, access: access, limits: limits}
}

// MaxBytes is the largest file accepted.
func (s *Service) MaxBytes() int64 { return s.limits.MaxBytes }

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

// Add keeps a file with a copy or a place. The role "back" or "spine" is the picture of that
// side of a copy, of which there is one: a new one takes its place.
func (s *Service) Add(ctx context.Context, t Target, role, name string, data []byte) (File, error) {
	o, p, err := s.authorize(ctx, t, true)
	if err != nil {
		return File{}, err
	}
	name = cleanName(name)
	cover := role == "back" || role == "spine"
	switch {
	case name == "" || len(data) == 0 || (role != "file" && !cover) || (cover && o.instance == nil):
		return File{}, ErrInvalid
	case int64(len(data)) > s.limits.MaxBytes:
		return File{}, ErrTooLarge
	}
	// What can be read as a picture is encoded again, which drops its metadata and anything hidden
	// in it. The rest is kept as it is, to be downloaded.
	encoded, err := imaging.Photo(data)
	picture := err == nil
	switch {
	case picture:
		data = encoded
		name = strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
		if name == ".jpg" {
			name = "picture.jpg"
		}
	case !errors.Is(err, imaging.ErrUnsupported):
		return File{}, err
	case cover:
		return File{}, ErrNotPicture
	}
	if len(s.limits.Types) > 0 && !slices.Contains(s.limits.Types, strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))) {
		return File{}, ErrType
	}
	sum := sha256.Sum256(data)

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
	if s.limits.LibraryBytes > 0 && used+int64(len(data)) > s.limits.LibraryBytes {
		return File{}, ErrQuota
	}
	if err := q.UpsertBlob(ctx, dbsqlc.UpsertBlobParams{Sha256: sum[:], Size: int64(len(data))}); err != nil {
		return File{}, fmt.Errorf("files: blob: %w", err)
	}
	if err := s.store.Put(ctx, key(sum[:]), data); err != nil {
		return File{}, fmt.Errorf("files: store: %w", err)
	}
	row, err := q.CreateAttachment(ctx, dbsqlc.CreateAttachmentParams{LibraryID: o.library, InstanceID: o.instance,
		PlaceID: o.place, Role: role, Name: name, Picture: picture, Sha256: sum[:], CreatedBy: &p.UserID})
	if err != nil {
		return File{}, fmt.Errorf("files: create: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return File{}, fmt.Errorf("files: commit: %w", err)
	}
	return File{ID: row.ID, Role: row.Role, Name: row.Name, Picture: row.Picture, Size: int64(len(data)), Created: row.CreatedAt}, nil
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
