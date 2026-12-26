package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/discover"
)

type pickBody struct {
	WorkID     uuid.UUID  `json:"work_id"`
	InstanceID uuid.UUID  `json:"instance_id"`
	LibraryID  uuid.UUID  `json:"library_id"`
	CoverID    *uuid.UUID `json:"cover_id,omitempty"`
	Title      string     `json:"title"`
	Authors    []string   `json:"authors" nullable:"false"`
	Why        string     `json:"why" doc:"The language model's words: show as plain text."`
}

type proposalBody struct {
	Source  string   `json:"source" enum:"series,author,model"`
	Title   string   `json:"title" doc:"The series name when source is series."`
	Authors []string `json:"authors" nullable:"false"`
	ISBN13  string   `json:"isbn13,omitempty"`
	Year    int      `json:"year,omitempty"`
	Volume  int      `json:"volume,omitempty" doc:"The missing volume, when source is series."`
	Why     string   `json:"why,omitempty" doc:"The liked author, or the language model's words."`
	ShopURL string   `json:"shop_url,omitempty"`
}

type discoveryBody struct {
	Read         []pickBody     `json:"read" nullable:"false" doc:"Unread books of yours the model suggests."`
	Get          []proposalBody `json:"get" nullable:"false" doc:"Books you do not have."`
	Warnings     []string       `json:"warnings" nullable:"false" doc:"catalogue_failed or model_failed."`
	ModelHost    string         `json:"model_host,omitempty" doc:"Where the configured language model is; absent without one."`
	ModelAllowed bool           `json:"model_allowed" doc:"You agreed to send your reading to model_host."`
	UpdatedAt    *time.Time     `json:"updated_at,omitempty"`
}

type discoveryOutput struct{ Body discoveryBody }

func toDiscovery(v discover.View) *discoveryOutput {
	b := discoveryBody{Read: make([]pickBody, len(v.Read)), Get: make([]proposalBody, len(v.Get)), Warnings: nonNil(v.Warnings),
		ModelHost: v.Model.Host, ModelAllowed: v.Model.Allowed, UpdatedAt: v.UpdatedAt}
	for i, p := range v.Read {
		b.Read[i] = pickBody(p)
		b.Read[i].Authors = nonNil(p.Authors)
	}
	for i, g := range v.Get {
		b.Get[i] = proposalBody(g)
		b.Get[i].Authors = nonNil(g.Authors)
	}
	return &discoveryOutput{Body: b}
}

// registerDiscover exposes books to read or get (ADR 0036). It is for the person themself, in the
// app: agreeing to send data out, and spending the model's budget, are not for access tokens.
func (s *Server) registerDiscover(a huma.API) {
	session := func(ctx context.Context) error {
		if SessionFrom(ctx) == nil {
			return huma.Error403Forbidden("a browser session is required")
		}
		return nil
	}
	answer := func(ctx context.Context) (*discoveryOutput, error) {
		v, err := s.Discover.View(ctx)
		if err != nil {
			return nil, mapError(s.Log, err)
		}
		return toDiscovery(v), nil
	}
	Register(a, huma.Operation{OperationID: "get-discoveries", Method: http.MethodGet, Path: "/v1/discover",
		Summary: "Books to read or get, from the last search", Tags: []string{"recommendations"}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*discoveryOutput, error) {
			if err := session(ctx); err != nil {
				return nil, err
			}
			return answer(ctx)
		})
	Register(a, huma.Operation{OperationID: "search-discoveries", Method: http.MethodPost, Path: "/v1/discover",
		Summary: "Search again (limited per day; may take a minute)", Tags: []string{"recommendations"}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*discoveryOutput, error) {
			if err := session(ctx); err != nil {
				return nil, err
			}
			v, err := s.Discover.Refresh(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			return toDiscovery(v), nil
		})
	Register(a, huma.Operation{OperationID: "set-discovery-consent", Method: http.MethodPut, Path: "/v1/discover/consent",
		Summary: "Agree, or stop agreeing, to send your reading to the language model", Tags: []string{"recommendations"}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Body struct {
				Model bool   `json:"model"`
				Host  string `json:"host,omitempty" maxLength:"300" doc:"The model_host you were shown; required to agree."`
			}
		}) (*discoveryOutput, error) {
			if err := session(ctx); err != nil {
				return nil, err
			}
			if err := s.Discover.Allow(ctx, in.Body.Model, in.Body.Host); err != nil {
				return nil, mapError(s.Log, err)
			}
			return answer(ctx)
		})
}
