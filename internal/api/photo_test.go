package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/larueli/biblisann/internal/api"
	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/photo"
	"github.com/larueli/biblisann/internal/tokens"
)

type seenShelf struct{}

func (seenShelf) Host() string { return "model.example.org" }

func (seenShelf) AskImage(_ context.Context, _, _ string, _ []byte, _ map[string]any, out any) error {
	return json.Unmarshal([]byte(`{"books":[{"title":"The Glass Orchard","authors":["Ada Invented"]}]}`), out)
}

func TestShelfPhotoOverAPI(t *testing.T) {
	pool := dbtest.Pool(t)
	authSvc, _ := auth.NewService(pool, auth.RegistrationOpen)
	lib := library.NewService(pool)
	tk := tokens.NewService(pool)
	h, _ := api.New(api.Deps{Version: "t", DB: pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		BaseURL: &url.URL{Scheme: "http", Host: "localhost:8080"}, Auth: authSvc, Library: lib, TokenSvc: tk, Tokens: tk,
		Photo: photo.NewService(pool, lib, seenShelf{})})
	srv := httptest.NewServer(h)
	defer srv.Close()
	c := &client{t: t, srv: srv}
	c.do("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden", "name": "Me"}, nil)
	c.login("me@example.org", "tulips in the garden")
	_, l := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	path := "/v1/libraries/" + l["id"].(string) + "/shelf-photo"

	if _, out, _ := c.do("GET", "/v1/shelf-photo", nil, nil); out["model_host"] != "model.example.org" {
		t.Errorf("host: %v", out)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	send := func(query string, header map[string]string, body []byte) (int, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+path+query, bytes.NewReader(body))
		req.Header.Set("Content-Type", "image/jpeg")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rs, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rs.Body.Close() }()
		var out map[string]any
		_ = json.NewDecoder(rs.Body).Decode(&out)
		return rs.StatusCode, out
	}
	signedIn := map[string]string{"Cookie": c.cookie.Name + "=" + c.cookie.Value, "X-CSRF-Token": c.csrf}
	st, out := send("?host=model.example.org", signedIn, picture.Bytes())
	if st != 200 || len(out["books"].([]any)) != 1 {
		t.Fatalf("read: %d %v", st, out)
	}
	if st, _ := send("?host=elsewhere.example.org", signedIn, picture.Bytes()); st != 409 {
		t.Errorf("moved model: %d", st)
	}
	if st, _ := send("?host=model.example.org", signedIn, []byte("not a picture")); st != 422 {
		t.Errorf("not an image: %d", st)
	}
	// Spending the model is for a signed-in person, not for tokens.
	c.stepUp()
	_, tok := c.w("POST", "/v1/me/tokens", map[string]any{"name": "agent", "scopes": []string{"read", "write"}})
	if secret, _ := tok["token"].(string); secret == "" {
		t.Fatalf("no token: %v", tok)
	} else if st, _ := send("?host=model.example.org", map[string]string{"Authorization": "Bearer " + secret}, picture.Bytes()); st != 403 {
		t.Errorf("token: %d", st)
	}
}
