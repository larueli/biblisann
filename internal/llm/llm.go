// Package llm asks the language model the operator configured (ADR 0036), in one of two request
// formats: OpenAI chat completions (OpenAI, LiteLLM, Ollama and compatible servers) or Anthropic
// Messages. The model gets no tools: it can only answer in the JSON shape asked for, and that
// answer is untrusted data.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/larueli/biblisann/internal/safehttp"
)

// Providers.
const (
	OpenAI    = "openai"
	Anthropic = "anthropic"
)

const (
	anthropicVersion = "2026-10-21"
	maxAnswerTokens  = 8000
)

// ErrAnswer wraps everything that keeps a model from giving a usable answer.
var ErrAnswer = errors.New("llm: no usable answer")

// Doer sends requests. A *safehttp.Client built with safehttp.NewEndpoint satisfies it.
type Doer interface {
	Do(*http.Request) (*safehttp.Response, error)
}

// Client talks to one model.
type Client struct {
	Provider string
	URL      string // API root, without trailing slash
	Model    string
	Key      string // may be empty for a local server
	HTTP     Doer
}

// Host names where data goes, for the consent screen.
func (c *Client) Host() string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// Ask sends a system and a user message and decodes the answer, constrained to schema, into out.
func (c *Client) Ask(ctx context.Context, system, user string, schema map[string]any, out any) error {
	var body map[string]any
	path := "/chat/completions"
	header := http.Header{"Content-Type": {"application/json"}}
	if c.Provider == Anthropic {
		path = "/messages"
		header.Set("x-api-key", c.Key)
		header.Set("anthropic-version", anthropicVersion)
		body = map[string]any{"model": c.Model, "max_tokens": maxAnswerTokens, "system": system,
			"messages":      []any{map[string]any{"role": "user", "content": user}},
			"output_config": map[string]any{"format": map[string]any{"type": "json_schema", "schema": schema}}}
	} else {
		if c.Key != "" {
			header.Set("Authorization", "Bearer "+c.Key)
		}
		body = map[string]any{"model": c.Model,
			"messages": []any{map[string]any{"role": "system", "content": system}, map[string]any{"role": "user", "content": user}},
			"response_format": map[string]any{"type": "json_schema",
				"json_schema": map[string]any{"name": "answer", "strict": true, "schema": schema}}}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("llm: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.URL, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("llm: request: %w", err)
	}
	req.Header = header
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAnswer, err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAnswer, err)
	}
	if resp.Status != http.StatusOK {
		// The body is not repeated: it may echo the request, or a key.
		return fmt.Errorf("%w: status %d", ErrAnswer, resp.Status)
	}
	text, err := c.text(answer)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		return fmt.Errorf("%w: not the JSON asked for", ErrAnswer)
	}
	return nil
}

// text extracts the answer, refusing one that was cut short or declined.
func (c *Client) text(raw []byte) (string, error) {
	var r struct {
		// Anthropic
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		// OpenAI
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("%w: unreadable response", ErrAnswer)
	}
	if c.Provider == Anthropic {
		if r.StopReason != "end_turn" {
			return "", fmt.Errorf("%w: stopped early (%.40q)", ErrAnswer, r.StopReason)
		}
		for i := len(r.Content) - 1; i >= 0; i-- {
			if r.Content[i].Type == "text" {
				return r.Content[i].Text, nil
			}
		}
		return "", fmt.Errorf("%w: empty", ErrAnswer)
	}
	if len(r.Choices) == 0 || r.Choices[0].FinishReason != "stop" || r.Choices[0].Message.Refusal != "" {
		return "", fmt.Errorf("%w: refused or cut short", ErrAnswer)
	}
	return r.Choices[0].Message.Content, nil
}
