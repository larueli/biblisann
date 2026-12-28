package api_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

// upload posts raw bytes, as the web app does.
func (c *client) upload(path string, data []byte, csrf string) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, c.srv.URL+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/octet-stream")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	res, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestFilesAreOnlyEverDownloaded(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	c.do("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden", "name": "Me"}, nil)
	c.login("me@example.org", "tulips in the garden")
	_, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	_, place := c.w("POST", "/v1/libraries/"+lib["id"].(string)+"/places", map[string]string{"name": "Study"})
	path := "/v1/places/" + place["id"].(string) + "/files"

	page := []byte("<script>alert(1)</script>")
	if st, _ := c.upload(path+"?name=page.html", page, ""); st != 403 {
		t.Errorf("without the CSRF token: %d", st)
	}
	if st, _ := (&client{t: t, srv: srv}).upload(path+"?name=page.html", page, ""); st != 401 {
		t.Errorf("anonymous: %d", st)
	}
	if st, body := c.upload(path+"?name=big.bin", make([]byte, 2<<20), c.csrf); st != 413 {
		t.Errorf("too large: %d %s", st, body)
	}
	st, body := c.upload(path+"?name=page.html", page, c.csrf)
	if st != 201 {
		t.Fatalf("upload: %d %s", st, body)
	}
	_, list, _ := c.do("GET", path, nil, nil)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %v", list)
	}
	id := items[0].(map[string]any)["id"].(string)

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/files/"+id+"/content", nil)
	req.AddCookie(c.cookie)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Equal(got, page) {
		t.Fatalf("download: %d %q", res.StatusCode, got)
	}
	h := res.Header
	if h.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Security-Policy"), "sandbox") ||
		h.Get("Cache-Control") != "no-store" {
		t.Errorf("headers: %v", h)
	}
	if st, _, _ := (&client{t: t, srv: srv}).do("GET", "/v1/files/"+id+"/content", nil, nil); st != 401 {
		t.Errorf("anonymous download: %d", st)
	}
	if st, _ := c.w("DELETE", "/v1/files/"+id, nil); st != 204 {
		t.Errorf("delete: %d", st)
	}
}

// A shelf shows its spines again and again: the browser may keep those, and no other file.
func TestOnlyCoverPhotosAreCached(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	c.do("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden", "name": "Me"}, nil)
	c.login("me@example.org", "tulips in the garden")
	_, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	_, inst, _ := c.do("POST", "/v1/libraries/"+lib["id"].(string)+"/books", map[string]any{"title": "Zine", "authors": []string{"Me"}},
		map[string]string{"Idempotency-Key": "a-book-to-photograph", "X-CSRF-Token": c.csrf})
	id, ok := inst["instance"].(map[string]any)
	if !ok {
		t.Fatalf("add: %v", inst)
	}
	path := "/v1/instances/" + id["id"].(string) + "/files"
	var photo bytes.Buffer
	_ = png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 8)))
	for role, want := range map[string]string{"spine": "private, max-age=86400", "file": "no-store"} {
		st, body := c.upload(path+"?name=side.png&role="+role, photo.Bytes(), c.csrf)
		var f struct{ ID string }
		if st != 201 || json.Unmarshal([]byte(body), &f) != nil {
			t.Fatalf("upload: %d %s", st, body)
		}
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/files/"+f.ID+"/content", nil)
		req.AddCookie(c.cookie)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if got := res.Header.Get("Cache-Control"); got != want {
			t.Errorf("%s: %q, want %q", role, got, want)
		}
	}
}
