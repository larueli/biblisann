package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
)

// A photo is several megabytes: nothing of it is read for someone who may not send one, and only
// a few are held at a time.
func TestShelfPhotoGuard(t *testing.T) {
	entered := make(chan struct{}, 8)
	release := make(chan struct{})
	h := guardImports(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}), maxImportBytes)
	send := func(ctx context.Context) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/libraries/x/shelf-photo", nil))
		return w.Code
	}
	anonymous := context.Background()
	token := authz.With(anonymous, &authz.Principal{Via: "token", Scopes: []string{"write"}})
	person := func() context.Context {
		return context.WithValue(authz.With(anonymous, &authz.Principal{UserID: uuid.New(), Via: "session"}), sessionKey{}, &auth.Session{})
	}
	signedIn := person()
	if st := send(anonymous); st != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", st)
	}
	if st := send(token); st != http.StatusForbidden {
		t.Fatalf("token: %d", st)
	}
	done := make(chan struct{}, photoUploads)
	go func() { send(signedIn); done <- struct{}{} }()
	<-entered
	// One person cannot take the other slots.
	if st := send(signedIn); st != http.StatusServiceUnavailable {
		t.Errorf("second upload of one person: %d", st)
	}
	for range photoUploads - 1 {
		ctx := person()
		go func() { send(ctx); done <- struct{}{} }()
		<-entered
	}
	if st := send(person()); st != http.StatusServiceUnavailable {
		t.Errorf("saturation: %d", st)
	}
	close(release)
	for range photoUploads {
		<-done
	}
}
