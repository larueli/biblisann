package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/larueli/biblisann/internal/authz"
)

func TestImportGuard(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	h := guardImports(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}), maxImportBytes)
	request := func(p *authz.Principal) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v1/me/import", nil)
		if p != nil {
			r = r.WithContext(authz.With(context.Background(), p))
		}
		return r
	}
	for _, tc := range []struct {
		p      *authz.Principal
		status int
	}{
		{nil, http.StatusUnauthorized},
		{&authz.Principal{Scopes: []string{"read"}}, http.StatusForbidden},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(tc.p))
		if w.Code != tc.status {
			t.Fatalf("got status %d, want %d", w.Code, tc.status)
		}
	}
	p := &authz.Principal{Scopes: []string{"write"}}
	done := make(chan struct{}, 2)
	for range 2 {
		go func() { h.ServeHTTP(httptest.NewRecorder(), request(p)); done <- struct{}{} }()
	}
	<-entered
	<-entered
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request(p))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("saturation: %d", w.Code)
	}
	close(release)
	<-done
	<-done
}

// An import gets longer than the server's usual write timeout, and not for ever.
func TestImportsHaveADeadline(t *testing.T) {
	var left time.Duration
	h := guardImports(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		left = 0
		if end, ok := r.Context().Deadline(); ok {
			left = time.Until(end)
		}
	}), maxImportBytes)
	ctx := authz.With(context.Background(), &authz.Principal{Scopes: []string{"write"}})
	for path, limited := range map[string]bool{
		"/v1/me/import": true, "/v1/libraries/import": true, "/v1/libraries/x/import/goodreads": true,
		"/v1/libraries/x/instances": false,
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil).WithContext(ctx))
		if got := left > time.Minute && left <= importUpload+importTimeout; got != limited {
			t.Errorf("%s: %v left", path, left)
		}
	}
}

// Attached files make archives large: the time to send one grows with it, up to the limit.
func TestArchiveUploadTimeGrowsWithSize(t *testing.T) {
	const largest = 1 << 30
	for _, tc := range []struct {
		length int64
		want   time.Duration
	}{
		{0, importUpload},
		{600 << 20, importUpload + 600*time.Second},
		{-1, importUpload + 1024*time.Second},
	} {
		if got := archiveUploadTime(tc.length, largest); got != tc.want {
			t.Errorf("length %d: got %v, want %v", tc.length, got, tc.want)
		}
	}
}
