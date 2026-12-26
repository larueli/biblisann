package mcpserver_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/larueli/biblisann/internal/api"
	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/mcpserver"
	"github.com/larueli/biblisann/internal/oauth"
	"github.com/larueli/biblisann/internal/safehttp"
)

const redirectURI = "http://127.0.0.1:7777/callback"

// documents serves client ID metadata documents without a network.
type documents map[string]string

func (d documents) GetDirect(_ context.Context, u string) (*safehttp.Response, error) {
	body, ok := d[u]
	if !ok {
		return &safehttp.Response{Status: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &safehttp.Response{Status: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

type oauthFixture struct {
	url     string
	session *auth.Session
	consent func(context.Context, *sdkauth.AuthorizationArgs) (*sdkauth.AuthorizationResult, error)
}

func newOAuthFixture(t *testing.T, docs documents) oauthFixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.Pool(t)
	a, _ := auth.NewService(pool, auth.RegistrationOpen)
	u, _ := a.Register(ctx, "me@example.org", "tulips in the garden", "Me")
	session, err := a.OpenSessionFor(ctx, u.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	base := "http://" + srv.Listener.Addr().String()
	svc := oauth.New(pool, base)
	svc.Fetcher = docs
	lib := library.NewService(pool)
	h, _ := api.New(api.Deps{Version: "t", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		BaseURL: &url.URL{Scheme: "http", Host: srv.Listener.Addr().String()}, Auth: a, Library: lib,
		Tokens: api.MultiResolver{svc}, OAuth: svc,
		MCP: mcpserver.Handler(mcpserver.Deps{Version: "t", Library: lib,
			ResourceMetadataURL: base + "/.well-known/oauth-protected-resource/mcp"})})
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)

	// The user consents in a browser: here the service is called as the consent screen does.
	consent := func(ctx context.Context, args *sdkauth.AuthorizationArgs) (*sdkauth.AuthorizationResult, error) {
		au, err := url.Parse(args.URL)
		if err != nil {
			return nil, err
		}
		q := au.Query()
		r := oauth.Request{ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"), CodeChallenge: q.Get("code_challenge"),
			CodeChallengeMethod: q.Get("code_challenge_method"), State: q.Get("state"), Scope: q.Get("scope"), Resource: q.Get("resource")}
		_, scopes, err := svc.Validate(ctx, r)
		if err != nil {
			return nil, err
		}
		to, err := svc.Approve(ctx, u.ID, session.Token, r, scopes, nil)
		if err != nil {
			return nil, err
		}
		back, err := url.Parse(to)
		if err != nil {
			return nil, err
		}
		b := back.Query()
		return &sdkauth.AuthorizationResult{Code: b.Get("code"), State: b.Get("state"), Iss: b.Get("iss")}, nil
	}
	return oauthFixture{url: base, session: session, consent: consent}
}

// useTools connects the official SDK client, which starts from nothing but the endpoint URL.
func useTools(t *testing.T, f oauthFixture, cfg sdkauth.AuthorizationCodeHandlerConfig) {
	t.Helper()
	ctx := context.Background()
	cfg.RedirectURL = redirectURI
	cfg.AuthorizationCodeFetcher = f.consent
	handler, err := sdkauth.NewAuthorizationCodeHandler(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	sess, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: f.url + "/mcp", OAuthHandler: handler}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "list_libraries"})
	if err != nil || res.IsError {
		t.Fatalf("call: %v %+v", err, res)
	}
}

func TestOAuthWithDynamicRegistration(t *testing.T) {
	useTools(t, newOAuthFixture(t, nil), sdkauth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &sdkauth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "Test client", RedirectURIs: []string{redirectURI}, TokenEndpointAuthMethod: "none"}},
	})
}

func TestOAuthWithClientMetadataDocument(t *testing.T) {
	const id = "https://client.example.org/oauth/client.json"
	f := newOAuthFixture(t, documents{id: `{"client_id":"` + id + `","client_name":"Test client","redirect_uris":["` + redirectURI + `"]}`})
	useTools(t, f, sdkauth.AuthorizationCodeHandlerConfig{ClientIDMetadataDocumentConfig: &sdkauth.ClientIDMetadataDocumentConfig{URL: id}})

	// The user can still revoke a client whose identifier is an address.
	req, err := http.NewRequest("DELETE", f.url+"/v1/me/authorized-apps/"+url.PathEscape(id), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "bb_session", Value: f.session.Token})
	req.Header.Set("X-CSRF-Token", f.session.CSRFToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Errorf("revoke: %d", resp.StatusCode)
	}
}

func TestMCPRefusalsFollowTheSpec(t *testing.T) {
	f := newOAuthFixture(t, nil)
	do := func(method, path string, header http.Header) (int, http.Header) {
		t.Helper()
		req, err := http.NewRequest(method, f.url+path, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header = header
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode, resp.Header
	}
	status, header := do("POST", "/mcp", http.Header{"Authorization": {"Bearer bb_oat_expired"}})
	got := header.Get("WWW-Authenticate")
	for _, want := range []string{`resource_metadata="`, `error="invalid_token"`, `scope="read write"`} {
		if status != 401 || !strings.Contains(got, want) {
			t.Errorf("expired token: %d %q lacks %s", status, got, want)
		}
	}
	if code, _ := do("POST", "/mcp", http.Header{"Origin": {"https://evil.example.org"}}); code != 403 {
		t.Errorf("foreign origin: %d", code)
	}
	if code, h := do("GET", "/.well-known/oauth-protected-resource/mcp", http.Header{}); code != 200 || h.Get("Content-Type") != "application/json" {
		t.Errorf("metadata at the path of the resource: %d %q", code, h.Get("Content-Type"))
	}
}

func TestClientDocumentIsStoredOnlyOnApproval(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	const id = "https://client.example.org/oauth/client.json"
	svc := oauth.New(pool, "https://books.example.org")
	svc.Fetcher = documents{id: `{"client_id":"` + id + `","client_name":"Test client","redirect_uris":["` + redirectURI + `"]}`}
	r := oauth.Request{ClientID: id, RedirectURI: redirectURI, CodeChallenge: strings.Repeat("a", 43), CodeChallengeMethod: "S256"}
	if _, _, err := svc.Validate(ctx, r); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM oauth_clients").Scan(&n); err != nil || n != 0 {
		t.Errorf("%d clients stored before consent (%v)", n, err)
	}
	for _, bad := range []string{"HTTPS://client.example.org/oauth/client.json", id + "#", "https://client.example.org/a/../oauth/client.json"} {
		r.ClientID = bad
		if _, _, err := svc.Validate(ctx, r); !errors.Is(err, oauth.ErrInvalidClient) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestClientDocumentMustBeServedAsJSON(t *testing.T) {
	const id = "https://files.example.org/upload"
	svc := oauth.New(nil, "https://books.example.org")
	for contentType, want := range map[string]bool{
		"application/json; charset=utf-8": true, "application/oauth-client+json": true,
		`text/plain; name="x.json"`: false, "text/json-ish": false, "": false,
	} {
		svc.Fetcher = served{contentType, `{"client_id":"` + id + `","client_name":"Test client","redirect_uris":["` + redirectURI + `"]}`}
		_, _, err := svc.Validate(context.Background(), oauth.Request{ClientID: id, RedirectURI: redirectURI,
			CodeChallenge: strings.Repeat("a", 43), CodeChallengeMethod: "S256"})
		if (err == nil) != want {
			t.Errorf("%q: %v", contentType, err)
		}
	}
}

type served struct{ contentType, body string }

func (s served) GetDirect(context.Context, string) (*safehttp.Response, error) {
	return &safehttp.Response{Status: 200, Header: http.Header{"Content-Type": {s.contentType}}, Body: io.NopCloser(strings.NewReader(s.body))}, nil
}
