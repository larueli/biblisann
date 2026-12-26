package safehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEndpointReachesOnlyItsOrigin(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	c, err := NewEndpoint(Options{}, srv.URL+"/v1")
	if err != nil {
		t.Fatal(err)
	}
	// Loopback is allowed for the configured service, and its redirect is not followed.
	resp, err := c.Get(context.Background(), srv.URL+"/v1/x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.Status != http.StatusFound {
		t.Errorf("status %d", resp.Status)
	}
	if _, err := c.Get(context.Background(), other.URL); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("another origin: %v", err)
	}
	raw, err := c.Std().Get(other.URL) //nolint:noctx // checks the client itself
	if err == nil {
		_ = raw.Body.Close()
	}
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("another origin through Std: %v", err)
	}
	meta, _ := NewEndpoint(Options{}, "http://[fd00:ec2::254]/")
	if _, err := meta.Get(context.Background(), "http://[fd00:ec2::254]/"); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("metadata: %v", err)
	}
	link, _ := NewEndpoint(Options{}, "http://169.254.169.254/latest")
	if _, err := link.Get(context.Background(), "http://169.254.169.254/latest"); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("link-local: %v", err)
	}
}
