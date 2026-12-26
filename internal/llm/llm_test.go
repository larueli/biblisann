package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/larueli/biblisann/internal/llm"
	"github.com/larueli/biblisann/internal/safehttp"
)

func TestAsk(t *testing.T) {
	var got struct {
		path   string
		header http.Header
		body   map[string]any
	}
	reply := ""
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path, got.header, got.body = r.URL.Path, r.Header, nil
		_ = json.NewDecoder(r.Body).Decode(&got.body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	doer, err := safehttp.NewEndpoint(safehttp.Options{}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	schema := map[string]any{"type": "object"}
	for _, tc := range []struct{ provider, path, auth, ok, cut string }{
		{llm.OpenAI, "/v1/chat/completions", "Authorization",
			`{"choices":[{"finish_reason":"stop","message":{"content":"{\"n\":1}"}}]}`,
			`{"choices":[{"finish_reason":"length","message":{"content":"{"}}]}`},
		{llm.Anthropic, "/v1/messages", "X-Api-Key",
			`{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":""},{"type":"text","text":"{\"n\":1}"}]}`,
			`{"stop_reason":"refusal","content":[]}`},
	} {
		c := &llm.Client{Provider: tc.provider, URL: srv.URL + "/v1", Model: "a-model", Key: "secret-key", HTTP: doer}
		var out struct {
			N int `json:"n"`
		}
		status, reply = 200, tc.ok
		if err := c.Ask(context.Background(), "be brief", "hello", schema, &out); err != nil || out.N != 1 {
			t.Fatalf("%s: %v %+v", tc.provider, err, out)
		}
		if got.path != tc.path || got.header.Get(tc.auth) == "" || got.body["model"] != "a-model" {
			t.Errorf("%s: %s %v %v", tc.provider, got.path, got.header, got.body)
		}
		for _, sampling := range []string{"temperature", "top_p", "tools"} {
			if _, sent := got.body[sampling]; sent {
				t.Errorf("%s: %s sent", tc.provider, sampling)
			}
		}
		reply = tc.cut
		if err := c.Ask(context.Background(), "", "hello", schema, &out); !errors.Is(err, llm.ErrAnswer) {
			t.Errorf("%s cut short: %v", tc.provider, err)
		}
		status, reply = 401, `secret-key is wrong`
		if err := c.Ask(context.Background(), "", "hello", schema, &out); !errors.Is(err, llm.ErrAnswer) || strings.Contains(err.Error(), "secret-key") {
			t.Errorf("%s refused: %v", tc.provider, err)
		}
	}
}
