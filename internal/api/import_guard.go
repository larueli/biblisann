package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/larueli/biblisann/internal/authz"
)

const (
	// importTimeout ends an import that does not finish, which also frees its slot.
	importTimeout = 5 * time.Minute
	// importUpload is how long the archive or file may take to arrive.
	importUpload = 2 * time.Minute
)

func isArchiveImport(path string) bool {
	return path == "/v1/libraries/import" || path == "/v1/me/import"
}

// isFileImport matches /v1/libraries/{id}/import/{source}.
func isFileImport(path string) bool {
	return strings.HasPrefix(path, "/v1/libraries/") && strings.Contains(path, "/import/")
}

// longRequest gives an import, or a search that waits on a language model, longer than the
// server's write timeout, so its answer can still be sent, and bounds the work itself.
func longRequest(w http.ResponseWriter, r *http.Request, next http.Handler) {
	// A writer that cannot move its deadline keeps the server's; the import is bounded either way.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(importTimeout + 30*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), importTimeout)
	defer cancel()
	next.ServeHTTP(w, r.WithContext(ctx))
}

// guardImports rejects unauthorized requests and limits concurrent buffered bodies before Huma
// reads them. The semaphore is shared by both archive import endpoints.
func guardImports(next http.Handler) http.Handler {
	active := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		longRequest(w, r, next)
	})
}
