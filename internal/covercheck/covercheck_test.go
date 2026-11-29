package covercheck_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/covercheck"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/imaging"
	"github.com/larueli/biblisann/internal/storage"
)

func TestRun(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// sums are invented: a complete cover, one without thumbnail, one without any file, one too new to judge.
	sums := [][]byte{make32(1), make32(2), make32(3), make32(4)}
	for _, s := range sums {
		if _, err := pool.Exec(ctx, "INSERT INTO covers (sha256, width, height) VALUES ($1, 10, 10)", s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE covers SET created_at = now() - interval '2 hours' WHERE sha256 <> $1", sums[3]); err != nil {
		t.Fatal(err)
	}
	put := func(key string) {
		if err := store.Put(ctx, key, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	k1, k2 := hex.EncodeToString(sums[0]), hex.EncodeToString(sums[1])
	put(k1)
	put(k1 + ".thumb")
	put(k2)

	r, err := covercheck.Run(ctx, pool, store, log)
	if err != nil {
		t.Fatal(err)
	}
	want := covercheck.Report{Checked: 3, MissingFull: 1, MissingThumb: 2}
	if r != want || !r.Missing() {
		t.Errorf("report = %s, want %+v", r, want)
	}

	// repairing the files makes the next run clean
	put(k2 + ".thumb")
	put(hex.EncodeToString(sums[2]))
	put(hex.EncodeToString(sums[2]) + ".thumb")
	if r, _ = covercheck.Run(ctx, pool, store, log); r.Missing() || r.Checked != 3 {
		t.Errorf("after repair: %s", r)
	}
}

func make32(b byte) []byte {
	out := make([]byte, 32)
	out[0] = b
	return out
}

type candidateSource struct {
	data  []byte
	calls int
}

func (s *candidateSource) RecoveryCover(_ context.Context, _ uuid.UUID, _, _ string) ([]byte, error) {
	s.calls++
	return s.data, nil
}

func TestRepair(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 20, 30))); err != nil {
		t.Fatal(err)
	}
	result, err := imaging.Process(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(result.Full)
	key := hex.EncodeToString(sum[:])
	var coverID, workID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO covers (sha256,width,height,created_at) VALUES ($1,20,30,now()-interval '2 hours') RETURNING id", sum[:]).Scan(&coverID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO works (title) VALUES ('Book') RETURNING id").Scan(&workID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO editions (work_id,title,isbn13,cover_id,provenance) VALUES ($1,'Book','9780000000001',$2,'{"cover":{"provider":"source"}}')`, workID, coverID); err != nil {
		t.Fatal(err)
	}
	source := &candidateSource{data: []byte("not an image")}
	rep, err := covercheck.Repair(ctx, pool, store, log, source)
	if err != nil || !rep.Missing() || source.calls != 1 {
		t.Fatalf("invalid source report=%+v calls=%d err=%v", rep, source.calls, err)
	}
	var different bytes.Buffer
	if err := png.Encode(&different, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	source.data = different.Bytes()
	rep, err = covercheck.Repair(ctx, pool, store, log, source)
	if err != nil || !rep.Missing() {
		t.Fatalf("different image must not replace the missing cover: %+v, %v", rep, err)
	}
	source.data = raw.Bytes()
	rep, err = covercheck.Repair(ctx, pool, store, log, source)
	if err != nil || rep.Missing() {
		t.Fatalf("recovery report=%+v err=%v", rep, err)
	}
	if err := store.Delete(ctx, key+".thumb"); err != nil {
		t.Fatal(err)
	}
	before := source.calls
	rep, err = covercheck.Repair(ctx, pool, store, log, source)
	if err != nil || rep.Missing() || source.calls != before {
		t.Fatalf("thumbnail report=%+v calls=%d err=%v", rep, source.calls, err)
	}
}

type failingThumbnailStore struct {
	keys  []string
	opens int
}

func (s *failingThumbnailStore) List(context.Context) ([]string, error) { return s.keys, nil }
func (s *failingThumbnailStore) Open(context.Context, string) (io.ReadCloser, error) {
	s.opens++
	return nil, errors.New("unavailable")
}
func (*failingThumbnailStore) Put(context.Context, string, []byte) error { return nil }
func (*failingThumbnailStore) Delete(context.Context, string) error      { return nil }

func TestRepairBoundsFailedThumbnailReads(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	_, err := pool.Exec(ctx, `INSERT INTO covers (sha256, width, height, created_at)
 SELECT decode(lpad(to_hex(g), 64, '0'), 'hex'), 10, 10, now() - interval '2 hours'
 FROM generate_series(1, 501) AS g`)
	if err != nil {
		t.Fatal(err)
	}
	var workID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO works (title) VALUES ('Book') RETURNING id").Scan(&workID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO editions (work_id, title, cover_id) SELECT $1, 'Book', id FROM covers", workID); err != nil {
		t.Fatal(err)
	}
	store := &failingThumbnailStore{}
	for i := 1; i <= 501; i++ {
		store.keys = append(store.keys, fmt.Sprintf("%064x", i))
	}
	_, err = covercheck.Repair(ctx, pool, store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.opens != 500 {
		t.Fatalf("thumbnail reads = %d, want 500", store.opens)
	}
}

func TestRepairSkipsUnreferencedCover(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	sum := make32(1)
	if _, err := pool.Exec(ctx, "INSERT INTO covers (sha256, width, height, created_at) VALUES ($1, 10, 10, now() - interval '2 hours')", sum); err != nil {
		t.Fatal(err)
	}
	store := &failingThumbnailStore{keys: []string{hex.EncodeToString(sum)}}
	if _, err := covercheck.Repair(ctx, pool, store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil); err != nil {
		t.Fatal(err)
	}
	if store.opens != 0 {
		t.Fatalf("unreferenced cover opened %d times", store.opens)
	}
}
