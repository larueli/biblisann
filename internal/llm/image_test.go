package llm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/larueli/biblisann/internal/llm"
	"github.com/larueli/biblisann/internal/safehttp"
)

func TestAskImage(t *testing.T) {
	var sent []byte
	reply := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent, _ = json.Marshal(body.Messages[len(body.Messages)-1].Content)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	doer, err := safehttp.NewEndpoint(safehttp.Options{}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ provider, ok, want string }{
		{llm.OpenAI, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"n\":1}"}}]}`,
			`[{"image_url":{"detail":"high","url":"data:image/jpeg;base64,anBlZw=="},"type":"image_url"},{"text":"look","type":"text"}]`},
		{llm.Anthropic, `{"stop_reason":"end_turn","content":[{"type":"text","text":"{\"n\":1}"}]}`,
			`[{"source":{"data":"anBlZw==","media_type":"image/jpeg","type":"base64"},"type":"image"},{"text":"look","type":"text"}]`},
	} {
		c := &llm.Client{Provider: tc.provider, URL: srv.URL + "/v1", Model: "a-model", Key: "k", HTTP: doer}
		var out struct {
			N int `json:"n"`
		}
		reply = tc.ok
		if err := c.AskImage(context.Background(), "be brief", "look", []byte("jpeg"), map[string]any{"type": "object"}, &out); err != nil || out.N != 1 {
			t.Fatalf("%s: %v", tc.provider, err)
		}
		if strings.TrimSpace(string(sent)) != tc.want {
			t.Errorf("%s sent %s", tc.provider, sent)
		}
	}
}
