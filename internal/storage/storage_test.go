package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocal(t *testing.T) {
	ctx := context.Background()
	l, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("ab", 32)
	if err := l.Put(ctx, key, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := l.Put(ctx, key, []byte("other")); err != nil { // content addressed: no overwrite
		t.Fatal(err)
	}
	r, err := l.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "hello" {
		t.Errorf("content %q", b)
	}
	if err := l.Put(ctx, key+".thumb", []byte("t")); err != nil {
		t.Errorf("thumb variant: %v", err)
	}
	if err := l.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
}

func TestValidateLocalFileData(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocal(filepath.Join(dir, "covers"))
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("ab", 32)
	if err := store.Put(context.Background(), key, []byte("cover")); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLocalFileData(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other"), []byte("future data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLocalFileData(dir); err == nil {
		t.Fatal("unsupported data accepted")
	}
}

func TestValidateLocalFileDataRejectsRootSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "data")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "unsupported"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{link, link + string(os.PathSeparator)} {
		if err := ValidateLocalFileData(dir); err == nil {
			t.Fatal("root symlink accepted")
		}
	}
}

func TestCopyRejectsOversizedFile(t *testing.T) {
	ctx := context.Background()
	a, _ := NewLocal(t.TempDir())
	b, _ := NewLocal(t.TempDir())
	key := strings.Repeat("cd", 32)
	if err := a.Put(ctx, key, make([]byte, (32<<20)+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := Copy(ctx, a, b); err == nil {
		t.Fatal("oversized file was silently truncated")
	}
	if _, err := b.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("destination changed: %v", err)
	}
}

func TestCopyRejectsConflictingDestination(t *testing.T) {
	ctx := context.Background()
	a, _ := NewLocal(t.TempDir())
	b, _ := NewLocal(t.TempDir())
	key := strings.Repeat("bc", 32)
	if err := a.Put(ctx, key, []byte("source")); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(ctx, key, []byte("different")); err != nil {
		t.Fatal(err)
	}
	if _, err := Copy(ctx, a, b); err == nil {
		t.Fatal("conflicting destination accepted")
	}
	r, err := b.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	got, err := io.ReadAll(r)
	if err != nil || string(got) != "different" {
		t.Fatalf("destination changed: %q %v", got, err)
	}
}

func TestLocalRejectsBadKeys(t *testing.T) {
	l, _ := NewLocal(t.TempDir())
	for _, k := range []string{"", "../../etc/passwd", "abc", strings.Repeat("A", 64), strings.Repeat("a", 64) + "/x", strings.Repeat("a", 64) + ".jpg"} {
		if err := l.Put(context.Background(), k, []byte("x")); err == nil {
			t.Errorf("key %q accepted", k)
		}
		if _, err := l.Open(context.Background(), k); err == nil {
			t.Errorf("key %q opened", k)
		}
	}
}

func TestCopyBetweenStores(t *testing.T) {
	ctx := context.Background()
	a, _ := NewLocal(t.TempDir())
	b, _ := NewLocal(t.TempDir())
	k1, k2 := strings.Repeat("a1", 32), strings.Repeat("b2", 32)+".thumb"
	_ = a.Put(ctx, k1, []byte("one"))
	_ = a.Put(ctx, k2, []byte("two"))
	n, err := Copy(ctx, a, b)
	if err != nil || n != 2 {
		t.Fatalf("copy: %d %v", n, err)
	}
	r, err := b.Open(ctx, k2)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	_ = r.Close()
	if string(got) != "two" {
		t.Errorf("content %q", got)
	}
}
