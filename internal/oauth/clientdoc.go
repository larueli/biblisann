package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/safehttp"
)

// Fetcher downloads client ID metadata documents. *safehttp.Client satisfies it. Redirects are
// not followed: the address of the document is the identity of the client.
type Fetcher interface {
	GetDirect(ctx context.Context, url string) (*safehttp.Response, error)
}

const (
	maxClientIDLength  = 500
	maxClientDocument  = 16 << 10
	clientDocumentTime = 5 * time.Second
)

// isDocumentID tells whether a client_id is the address of a metadata document rather than an
// identifier this server gave out at registration.
func isDocumentID(id string) bool {
	u, err := url.Parse(id)
	return err == nil && strings.HasPrefix(id, "https://") && !strings.Contains(id, "#") && len(id) <= maxClientIDLength &&
		u.Host != "" && u.User == nil && len(u.Path) > 1 && path.Clean(u.Path) == strings.TrimSuffix(u.Path, "/")
}

// client returns the client behind a client_id, without writing anything. A client ID metadata
// document is read again at each authorization request, so a redirect address the publisher
// removes stops working; Approve stores it.
func (s *Service) client(ctx context.Context, id string) (dbsqlc.OauthClient, error) {
	if !isDocumentID(id) || s.Fetcher == nil {
		c, err := s.q.GetOAuthClient(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return c, ErrInvalidClient
		}
		return c, err
	}
	name, redirects, err := s.readClientDocument(ctx, id)
	return dbsqlc.OauthClient{ID: id, Name: name, RedirectUris: redirects}, err
}

func (s *Service) readClientDocument(ctx context.Context, id string) (string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, clientDocumentTime)
	defer cancel()
	unreadable := fmt.Errorf("%w: the client document cannot be read", ErrInvalidClient)
	resp, err := s.Fetcher.GetDirect(ctx, id)
	if err != nil {
		return "", nil, unreadable
	}
	defer func() { _ = resp.Body.Close() }()
	var doc struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if resp.Status != 200 || !isJSON(resp.Header.Get("Content-Type")) ||
		json.NewDecoder(io.LimitReader(resp.Body, maxClientDocument)).Decode(&doc) != nil {
		return "", nil, unreadable
	}
	name := strings.TrimSpace(doc.ClientName)
	if doc.ClientID != id || !validClient(name, doc.RedirectURIs) {
		return "", nil, fmt.Errorf("%w: the client document is not acceptable", ErrInvalidClient)
	}
	return name, doc.RedirectURIs, nil
}

// isJSON accepts JSON media types only: a looser match would let a trusted host's uploaded files
// pass for client documents.
func isJSON(contentType string) bool {
	t, _, err := mime.ParseMediaType(contentType)
	return err == nil && (t == "application/json" || strings.HasPrefix(t, "application/") && strings.HasSuffix(t, "+json"))
}
