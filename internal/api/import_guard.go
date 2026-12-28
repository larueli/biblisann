package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/larueli/biblisann/internal/authz"
)

const (
	// importTimeout ends an import that does not finish, which also frees its slot.
	importTimeout = 5 * time.Minute
	// importUpload is how long the archive or file may take to arrive.
	importUpload = 2 * time.Minute
	// photoUploads is how many shelf photos are held in memory at a time.
	photoUploads = 4
)

func isArchiveImport(path string) bool {
	return path == "/v1/libraries/import" || path == "/v1/me/import"
}

// isFileImport matches /v1/libraries/{id}/import/{source}.
func isFileImport(path string) bool {
	return strings.HasPrefix(path, "/v1/libraries/") && strings.Contains(path, "/import/")
}

// isShelfPhoto matches /v1/libraries/{id}/shelf-photo.
func isShelfPhoto(path string) bool {
	return strings.HasPrefix(path, "/v1/libraries/") && strings.HasSuffix(path, "/shelf-photo")
}

// isFileUpload matches /v1/instances/{id}/files and /v1/places/{id}/files.
func isFileUpload(path string) bool {
	return (strings.HasPrefix(path, "/v1/instances/") || strings.HasPrefix(path, "/v1/places/")) && strings.HasSuffix(path, "/files")
}

// longRequest gives an import, or a request that waits on a language model, longer than the
// server's write timeout, so its answer can still be sent, and bounds the work itself.
func longRequest(w http.ResponseWriter, r *http.Request, next http.Handler) {
	// A writer that cannot move its deadline keeps the server's; the import is bounded either way.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(importTimeout + 30*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), importTimeout)
	defer cancel()
	next.ServeHTTP(w, r.WithContext(ctx))
}

// guardImports rejects unauthorized requests and limits concurrent large bodies before they
// are read: archive imports, which share their slots, and shelf photos.
func guardImports(next http.Handler) http.Handler {
	active := make(chan struct{}, 2)
	photos := make(chan struct{}, photoUploads)
	uploads := make(chan struct{}, 2) // files are held in memory while they are stored
	var sending sync.Map              // the same for files
	var uploading sync.Map            // user id -> struct{}: one photo each, so nobody takes every slot
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && isShelfPhoto(r.URL.Path) {
			p, err := authz.From(r.Context())
			if err != nil {
				writeProblem(w, http.StatusUnauthorized, "authentication required")
				return
			}
			if SessionFrom(r.Context()) == nil {
				writeProblem(w, http.StatusForbidden, "a browser session is required")
				return
			}
			if _, busy := uploading.LoadOrStore(p.UserID, struct{}{}); busy {
				writeProblem(w, http.StatusServiceUnavailable, "your previous photo is still being read")
				return
			}
			defer uploading.Delete(p.UserID)
			select {
			case photos <- struct{}{}:
				defer func() { <-photos }()
			default:
				writeProblem(w, http.StatusServiceUnavailable, "too many photos at once")
				return
			}
			longRequest(w, r, next)
			return
		}
		if r.Method == http.MethodPost && isFileUpload(r.URL.Path) {
			p, err := authz.From(r.Context())
			if err != nil {
				writeProblem(w, http.StatusUnauthorized, "authentication required")
				return
			}
			if !p.HasScope("write") {
				writeProblem(w, http.StatusForbidden, "forbidden")
				return
			}
			if _, busy := sending.LoadOrStore(p.UserID, struct{}{}); busy {
				writeProblem(w, http.StatusServiceUnavailable, "your previous file is still being received")
				return
			}
			defer sending.Delete(p.UserID)
			select {
			case uploads <- struct{}{}:
				defer func() { <-uploads }()
			default:
				writeProblem(w, http.StatusServiceUnavailable, "too many uploads at once; try again")
				return
			}
			longRequest(w, r, next)
			return
		}
		if r.Method != http.MethodPost || !isArchiveImport(r.URL.Path) {
			if r.Method == http.MethodPost && (isFileImport(r.URL.Path) || r.URL.Path == "/v1/discover") {
				longRequest(w, r, next)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		p, err := authz.From(r.Context())
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if !p.HasScope("write") {
			writeProblem(w, http.StatusForbidden, "forbidden")
			return
		}
		select {
		case active <- struct{}{}:
			defer func() { <-active }()
		default:
			writeProblem(w, http.StatusServiceUnavailable, "too many imports")
			return
		}
		if r.ContentLength > maxImportBytes {
			writeProblem(w, http.StatusRequestEntityTooLarge, "the archive is too large")
			return
		}
		// The import reads the body itself, as it arrives: bound its size and its time here.
		r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(importUpload))
		longRequest(w, r, next)
	})
}
