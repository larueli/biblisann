package files_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/files"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/storage"
)

type env struct {
	pool          *pgxpool.Pool
	lib           *library.Service
	files         *files.Service
	store         *storage.Local
	owner         context.Context
	other         context.Context
	libraryID     uuid.UUID
	copyID, place uuid.UUID
}

func user(t *testing.T, a *auth.Service, pool *pgxpool.Pool, email string) (context.Context, uuid.UUID) {
	t.Helper()
	u, err := a.Register(context.Background(), email, "tulips in the garden", email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbsqlc.New(pool).VerifyUserEmail(context.Background(), dbsqlc.VerifyUserEmailParams{ID: u.ID, Email: email}); err != nil {
		t.Fatal(err)
	}
	return authz.With(context.Background(), &authz.Principal{UserID: u.ID, Email: email, Via: "session"}), u.ID
}

func newEnv(t *testing.T, limits files.Limits) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	a, _ := auth.NewService(pool, auth.RegistrationOpen)
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &env{pool: pool, lib: library.NewService(pool), store: store}
	e.files = files.NewService(pool, store, e.lib, limits)
	var uid uuid.UUID
	e.owner, uid = user(t, a, pool, "owner@example.org")
	e.other, _ = user(t, a, pool, "other@example.org")
	lib, err := e.lib.CreateLibrary(e.owner, "Home")
	if err != nil {
		t.Fatal(err)
	}
	e.libraryID = lib.ID
	ed, _, err := catalog.NewService(pool, catalog.Config{}).Create(context.Background(), uid, catalog.EditionInput{Title: "Zine"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := e.lib.AddInstance(e.owner, lib.ID, library.InstanceInput{EditionID: ed.ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := e.lib.CreatePlace(e.owner, lib.ID, library.PlaceInput{Name: "Study"})
	if err != nil {
		t.Fatal(err)
	}
	e.copyID, e.place = inst.ID, pl.ID
	return e
}

func picture() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 6)))
	return b.Bytes()
}

var limits = files.Limits{MaxBytes: 1 << 20, LibraryBytes: 4 << 20}

func (e *env) content(t *testing.T, id uuid.UUID) []byte {
	t.Helper()
	_, rc, err := e.files.Open(e.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	data, _ := io.ReadAll(rc)
	return data
}

func TestFilesOfACopyAndAPlace(t *testing.T) {
	e := newEnv(t, limits)
	onCopy := files.Target{Instance: e.copyID}

	// A picture is encoded again, and named for what it became.
	pic, err := e.files.Add(e.owner, onCopy, "back", "../../C:\\photos\\back\u202e.png", picture())
	if err != nil {
		t.Fatal(err)
	}
	if !pic.Picture || pic.Name != "back.jpg" || !bytes.HasPrefix(e.content(t, pic.ID), []byte{0xff, 0xd8}) {
		t.Errorf("picture: %+v", pic)
	}
	// Anything else is kept byte for byte.
	page := []byte("<script>alert(1)</script>")
	doc, err := e.files.Add(e.owner, onCopy, "file", "note.html", page)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Picture || doc.Size != int64(len(page)) || !bytes.Equal(e.content(t, doc.ID), page) {
		t.Errorf("document: %+v", doc)
	}
	if _, err := e.files.Add(e.owner, files.Target{Place: e.place}, "file", "plan.txt", []byte("plan")); err != nil {
		t.Fatal(err)
	}
	// A copy has one back cover: a new one takes its place.
	if _, err := e.files.Add(e.owner, onCopy, "back", "again.png", picture()); err != nil {
		t.Fatal(err)
	}
	got, err := e.files.List(e.owner, onCopy)
	if err != nil || len(got) != 2 {
		t.Fatalf("list: %v %+v", err, got)
	}

	for name, c := range map[string]struct {
		on         files.Target
		role, file string
		data       []byte
		want       error
	}{
		"not a picture":    {onCopy, "spine", "a.txt", []byte("x"), files.ErrNotPicture},
		"spine of a place": {files.Target{Place: e.place}, "spine", "a.png", picture(), files.ErrInvalid},
		"no name":          {onCopy, "file", " / ", []byte("x"), files.ErrInvalid},
		"empty":            {onCopy, "file", "a.txt", nil, files.ErrInvalid},
		"unknown role":     {onCopy, "front", "a.png", picture(), files.ErrInvalid},
		"too large":        {onCopy, "file", "a.bin", make([]byte, 2<<20), files.ErrTooLarge},
		"two targets":      {files.Target{Instance: e.copyID, Place: e.place}, "file", "a", []byte("x"), files.ErrInvalid},
	} {
		if _, err := e.files.Add(e.owner, c.on, c.role, c.file, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}

	// Someone outside the library learns nothing.
	_, _, openErr := e.files.Open(e.other, doc.ID)
	_, listErr := e.files.List(e.other, onCopy)
	_, addErr := e.files.Add(e.other, onCopy, "file", "a.txt", []byte("x"))
	for name, err := range map[string]error{"open": openErr, "list": listErr, "add": addErr, "delete": e.files.Delete(e.other, doc.ID)} {
		if !errors.Is(err, authz.ErrNotFound) {
			t.Errorf("%s: %v, want not found", name, err)
		}
	}
	// A reader sees but does not change.
	p, _ := authz.From(e.other)
	_ = dbsqlc.New(e.pool).AddLibraryMember(context.Background(), dbsqlc.AddLibraryMemberParams{LibraryID: e.libraryID, UserID: p.UserID, Role: "read"})
	if _, err := e.files.List(e.other, onCopy); err != nil {
		t.Errorf("reader list: %v", err)
	}
	if err := e.files.Delete(e.other, doc.ID); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("reader delete: %v", err)
	}

	// The files of a copy that was taken away go with it.
	if err := e.lib.DeleteInstance(e.owner, e.copyID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.files.Open(e.owner, doc.ID); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("file of a removed copy: %v", err)
	}
}

func TestFileLimits(t *testing.T) {
	e := newEnv(t, files.Limits{MaxBytes: 100, LibraryBytes: 150, Types: []string{"txt"}})
	on := files.Target{Instance: e.copyID}
	if _, err := e.files.Add(e.owner, on, "file", "a.exe", []byte("x")); !errors.Is(err, files.ErrType) {
		t.Errorf("type: %v", err)
	}
	if _, err := e.files.Add(e.owner, on, "file", "a.TXT", make([]byte, 100)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.files.Add(e.owner, on, "file", "b.txt", make([]byte, 51)); !errors.Is(err, files.ErrQuota) {
		t.Errorf("quota: %v", err)
	}
}

func TestSweepRemovesWhatNothingHolds(t *testing.T) {
	e := newEnv(t, limits)
	on := files.Target{Instance: e.copyID}
	gone, err := e.files.Add(e.owner, on, "file", "a.txt", []byte("gone"))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := e.files.Add(e.owner, on, "file", "b.txt", []byte("kept"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.files.Delete(e.owner, gone.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := files.Sweep(context.Background(), e.pool, e.store, 24); err != nil || n != 0 {
		t.Fatalf("within the grace period: %d %v", n, err)
	}
	if n, err := files.Sweep(context.Background(), e.pool, e.store, 0); err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	keys, _ := e.store.List(context.Background())
	if len(keys) != 1 || string(e.content(t, kept.ID)) != "kept" {
		t.Errorf("keys %v", keys)
	}
}

// The shelves draw a copy with the photo of its spine, so the listing says which one that is.
func TestListingNamesTheSpinePhoto(t *testing.T) {
	e := newEnv(t, limits)
	spineOf := func() *uuid.UUID {
		t.Helper()
		page, err := e.lib.ListInstances(e.owner, e.libraryID, "", 10)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("list: %v %d", err, len(page.Items))
		}
		return page.Items[0].SpineID
	}
	onCopy := files.Target{Instance: e.copyID}
	if _, err := e.files.Add(e.owner, onCopy, "back", "back.png", picture()); err != nil {
		t.Fatal(err)
	}
	if got := spineOf(); got != nil {
		t.Errorf("a back cover is not a spine: %v", got)
	}
	f, err := e.files.Add(e.owner, onCopy, "spine", "side.png", picture())
	if err != nil {
		t.Fatal(err)
	}
	if got := spineOf(); got == nil || *got != f.ID {
		t.Errorf("spine: %v, want %v", got, f.ID)
	}
}
