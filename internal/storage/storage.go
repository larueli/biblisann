// Package storage stores application file data behind an interface so a local directory can be
// replaced by an S3-compatible bucket without touching callers. It holds covers and the files of copies and places.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNotFound is returned when a key does not exist.
var ErrNotFound = errors.New("storage: not found")

// Store keeps immutable blobs addressed by key.
type Store interface {
	Put(ctx context.Context, key string, data []byte) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// keyRe is the only key shape allowed: a SHA-256 hex digest with an optional variant suffix.
// Callers never pass user-controlled paths, and Local still refuses anything else.
var keyRe = regexp.MustCompile(`^[0-9a-f]{64}(\.thumb|\.file)?$`)

// Local stores blobs as files in a directory.
type Local struct{ dir string }

// NewLocal creates the directory (mode 0750) when missing.
func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("storage: create %s: %w", dir, err)
	}
	return &Local{dir: dir}, nil
}

func (l *Local) path(key string) (string, error) {
	if !keyRe.MatchString(key) {
		return "", fmt.Errorf("storage: invalid key")
	}
	return filepath.Join(l.dir, key[:2], key), nil
}

// Put writes atomically; writing an existing key is a no-op because content is addressed.
func (l *Local) Put(_ context.Context, key string, data []byte) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("storage: mkdir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return fmt.Errorf("storage: temp file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close: %w", err)
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return fmt.Errorf("storage: rename: %w", err)
	}
	return nil
}

// Open returns a reader or ErrNotFound.
func (l *Local) Open(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p) //nolint:gosec // p is built from a validated key
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("storage: open: %w", err)
	}
	return f, nil
}

// Delete removes a blob; a missing key is not an error.
func (l *Local) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("storage: delete: %w", err)
	}
	return nil
}

// Lister is implemented by stores that can enumerate their keys.
type Lister interface {
	List(ctx context.Context) ([]string, error)
}

// List returns every blob key in the directory.
func (l *Local) List(_ context.Context) ([]string, error) {
	var out []string
	err := filepath.WalkDir(l.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && keyRe.MatchString(d.Name()) {
			out = append(out, d.Name())
		}
		return nil
	})
	return out, err
}

// ValidateLocalFileData refuses to omit files in unknown locations during file-data migration.
// Covers are currently the only supported file-data kind. Unknown data requires explicit migration
// support before an operator can move it. Empty directories do not contain file data.
func ValidateLocalFileData(dataDir string) error {
	dataDir = filepath.Clean(dataDir)
	return filepath.WalkDir(dataDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("storage: inspect local file data: %w", walkErr)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("storage: local file data contains a symbolic link; migration refused")
		}
		if path == dataDir {
			return nil
		}
		rel, err := filepath.Rel(dataDir, path)
		if err != nil {
			return fmt.Errorf("storage: inspect local file data: %w", err)
		}
		if entry.IsDir() {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 3 || parts[0] != "covers" || !keyRe.MatchString(parts[2]) || parts[1] != parts[2][:2] || !entry.Type().IsRegular() {
			return errors.New("storage: local file data contains an unsupported file; migration refused")
		}
		return nil
	})
}

// Copy copies every blob of src into dst. Already-present identical blobs are left alone, and a
// conflicting destination fails closed. The operation can be repeated after an interruption.
func Copy(ctx context.Context, src Store, dst Store) (int, error) {
	l, ok := src.(Lister)
	if !ok {
		return 0, errors.New("storage: source cannot list its keys")
	}
	keys, err := l.List(ctx)
	if err != nil {
		return 0, err
	}
	for i, k := range keys {
		rc, err := src.Open(ctx, k)
		if err != nil {
			return i, fmt.Errorf("storage: read %s: %w", k, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, (32<<20)+1))
		_ = rc.Close()
		if err != nil {
			return i, err
		}
		if len(data) > 32<<20 {
			return i, errors.New("storage: file exceeds migration size limit")
		}
		existing, err := dst.Open(ctx, k)
		if err == nil {
			current, readErr := io.ReadAll(io.LimitReader(existing, (32<<20)+1))
			_ = existing.Close()
			if readErr != nil {
				return i, fmt.Errorf("storage: read existing destination: %w", readErr)
			}
			if !bytes.Equal(current, data) {
				return i, errors.New("storage: destination file differs; migration refused")
			}
			continue
		}
		if !errors.Is(err, ErrNotFound) {
			return i, fmt.Errorf("storage: inspect destination: %w", err)
		}
		if err := dst.Put(ctx, k, data); err != nil {
			return i, err
		}
	}
	return len(keys), nil
}
