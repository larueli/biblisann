package photo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/imaging"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/photo"
)

type fakeModel struct {
	answer string
	err    error
	calls  int
}

func (*fakeModel) Host() string { return "model.example.org" }

func (m *fakeModel) AskImage(_ context.Context, _, _ string, jpeg []byte, _ map[string]any, out any) error {
	m.calls++
	if m.err != nil {
		return m.err
	}
	if !bytes.HasPrefix(jpeg, []byte{0xff, 0xd8}) {
		return errors.New("not sent as JPEG")
	}
	return json.Unmarshal([]byte(m.answer), out)
}

func TestRead(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	a, err := auth.NewService(pool, auth.RegistrationOpen)
	if err != nil {
		t.Fatal(err)
	}
	u, err := a.Register(ctx, "me@example.org", "tulips in the garden", "Me")
	if err != nil {
		t.Fatal(err)
	}
	ctx = authz.With(ctx, &authz.Principal{UserID: u.ID, Via: "session"})
	lib := library.NewService(pool)
	l, err := lib.CreateLibrary(ctx, "Home")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	picture := buf.Bytes()
	// The answer is untrusted: invisible characters go, entries without a title are dropped.
	model := &fakeModel{answer: `{"books":[{"title":" The Glass\u202e Orchard ","authors":["Ada Invented",""]},{"title":"\u200b","authors":["x"]},{"title":"` +
		strings.Repeat("é", 900) + `","authors":[]}]}`}
	svc := photo.NewService(pool, lib, model)

	// Nothing is sent unless the user was shown the host it goes to.
	if _, err := svc.Read(ctx, l.ID, "other.example.org", picture); !errors.Is(err, photo.ErrHostChanged) {
		t.Fatalf("other host: %v", err)
	}
	books, err := svc.Read(ctx, l.ID, "model.example.org", picture)
	if err != nil || len(books) != 2 {
		t.Fatalf("read: %v %+v", err, books)
	}
	if books[0].Title != "The Glass Orchard" || len(books[0].Authors) != 1 || books[0].Authors[0] != "Ada Invented" {
		t.Errorf("first: %+v", books[0])
	}
	if n := len(books[1].Title); n > 300 || !strings.HasPrefix(books[1].Title, "é") {
		t.Errorf("long title kept %d bytes", n)
	}
	if _, err := svc.Read(ctx, l.ID, "model.example.org", []byte("nope")); !errors.Is(err, imaging.ErrUnsupported) {
		t.Errorf("not an image: %v", err)
	}
	// Only someone who may add books here can spend the model on it.
	other, err := a.Register(context.Background(), "other@example.org", "tulips in the garden", "Other")
	if err != nil {
		t.Fatal(err)
	}
	octx := authz.With(context.Background(), &authz.Principal{UserID: other.ID, Via: "session"})
	if _, err := svc.Read(octx, l.ID, "model.example.org", picture); err == nil {
		t.Error("another user read into this library")
	}
	// Failed calls still cost, as does a file that is no picture, and there are only so many a day.
	model.err = errors.New("down")
	calls := model.calls
	for range photo.Daily {
		_, err = svc.Read(ctx, l.ID, "model.example.org", picture)
	}
	if !errors.Is(err, photo.ErrTooMany) || model.calls != calls+photo.Daily-2 {
		t.Errorf("limit: %v after %d calls", err, model.calls)
	}
	if _, err := photo.NewService(pool, lib, nil).Read(ctx, l.ID, "", picture); !errors.Is(err, photo.ErrOff) {
		t.Errorf("no model: %v", err)
	}
}
