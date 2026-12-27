package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

// An archive is read as it arrives, never held whole first: the server has little memory.
func TestImportReadsTheArchiveAsItArrives(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	if st, out := c.w("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden"}); st != 201 {
		t.Fatalf("register: %d %v", st, out)
	}
	c.login("me@example.org", "tulips in the garden")

	send := func(path string, body io.Reader, length int64) int {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+path, body)
		req.ContentLength = length
		req.Header.Set("Content-Type", "application/x-tar")
		req.Header.Set("X-CSRF-Token", c.csrf)
		req.AddCookie(c.cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	for _, path := range []string{"/v1/libraries/import", "/v1/me/import"} {
		// Not a tar header, then nothing: the answer must not wait for the rest.
		pr, pw := io.Pipe()
		go func() { _, _ = pw.Write(bytes.Repeat([]byte("x"), 1024)) }()
		stop := time.AfterFunc(10*time.Second, func() { _ = pw.CloseWithError(io.ErrUnexpectedEOF) })
		if st := send(path, pr, 1<<20); st != 422 || !stop.Stop() {
			t.Errorf("%s stalled junk: %d", path, st)
		}
		_ = pw.Close()
		// Too large, whether the client says so or not.
		if st := send(path, bytes.NewReader(make([]byte, 65<<20)), 65<<20); st != 413 {
			t.Errorf("%s declared too large: %d", path, st)
		}
		if st := send(path, io.LimitReader(zeros{}, 65<<20), -1); st != 413 {
			t.Errorf("%s too large: %d", path, st)
		}
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
