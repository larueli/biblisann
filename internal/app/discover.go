package app

import (
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/config"
	"github.com/larueli/biblisann/internal/discover"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/lists"
	"github.com/larueli/biblisann/internal/llm"
	"github.com/larueli/biblisann/internal/photo"
	"github.com/larueli/biblisann/internal/providers"
	"github.com/larueli/biblisann/internal/safehttp"
	"github.com/larueli/biblisann/internal/version"
)

// modelTimeout bounds one call to the language model; a local one can be slow.
const modelTimeout = 2 * time.Minute

// newDiscover builds the search for books to read or get: the catalogue search unless Open Library
// is disabled, and the language model only when the operator configured one.
func newDiscover(cfg config.Config, pool *pgxpool.Pool, lib *library.Service, fetcher providers.Fetcher, log *slog.Logger) (*discover.Service, error) {
	var catalogue discover.Catalogue
	if !slices.Contains(cfg.DisabledProviders, providers.OpenLibrary{}.Name()) {
		catalogue = providers.OpenLibrary{Fetcher: fetcher}
	}
	var model discover.Model
	if cfg.LLMProvider != "" {
		client, err := modelClient(cfg, cfg.LLMModel)
		if err != nil {
			return nil, err
		}
		model = client
	}
	svc := discover.NewService(pool, lib, lists.NewService(pool, lib), catalogue, model, cfg.ShopURL)
	svc.Log = log
	return svc, nil
}

// newPhoto builds the reading of shelf photos, off unless a vision model is named.
func newPhoto(cfg config.Config, pool *pgxpool.Pool, lib *library.Service) (*photo.Service, error) {
	var model photo.Model
	if cfg.LLMVisionModel != "" {
		client, err := modelClient(cfg, cfg.LLMVisionModel)
		if err != nil {
			return nil, err
		}
		model = client
	}
	return photo.NewService(pool, lib, model), nil
}

// modelClient talks to the operator's language model, the one outbound address allowed to be on a
// private network.
func modelClient(cfg config.Config, name string) (*llm.Client, error) {
	client, err := safehttp.NewEndpoint(safehttp.Options{Timeout: modelTimeout, UserAgent: "Biblisann/" + version.Version()}, cfg.LLMURL)
	if err != nil {
		return nil, fmt.Errorf("language model: %w", err)
	}
	return &llm.Client{Provider: cfg.LLMProvider, URL: cfg.LLMURL, Model: name, Key: cfg.LLMAPIKey.Reveal(), HTTP: client}, nil
}
