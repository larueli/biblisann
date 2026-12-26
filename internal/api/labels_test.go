package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLabelsAPI(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	if st, out := c.w("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden"}); st != 201 {
		t.Fatalf("register: %d %v", st, out)
	}
	c.login("me@example.org", "tulips in the garden")
	_, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	library := lib["id"].(string)
	_, scanned := c.w("POST", "/v1/libraries/"+library+"/scan", map[string]string{"isbn": "9782070612758"}, "Idempotency-Key", "labels-test-1")
	work := scanned["edition"].(map[string]any)["work_id"].(string)

	// The edition names its author and series records, so that they can be labelled.
	_, ed, _ := c.do("GET", "/v1/editions/"+scanned["edition"].(map[string]any)["id"].(string), nil, nil)
	records, _ := ed["author_records"].([]any)
	if len(records) == 0 || records[0].(map[string]any)["id"] == "" || records[0].(map[string]any)["name"] == "" {
		t.Errorf("author records: %v", ed)
	}

	st, shared := c.w("POST", "/v1/labels", map[string]string{"name": "Signed", "color": "red", "library_id": library})
	if st != 201 || shared["library_id"] != library {
		t.Fatalf("create shared: %d %v", st, shared)
	}
	st, private := c.w("POST", "/v1/labels", map[string]string{"name": "Favourite", "color": "teal"})
	if _, has := private["library_id"]; st != 201 || has {
		t.Fatalf("create private: %d %v", st, private)
	}
	if st, out := c.w("POST", "/v1/labels", map[string]string{"name": "signed", "color": "red", "library_id": library}); st != 409 {
		t.Errorf("same name: %d %v", st, out)
	}
	if st, out := c.w("POST", "/v1/labels", map[string]string{"name": "Odd", "color": "#123456"}); st != 422 {
		t.Errorf("unknown colour: %d %v", st, out)
	}
	id := private["id"].(string)
	if st, out := c.w("PATCH", "/v1/labels/"+id, map[string]string{"name": "Loved"}); st != 204 {
		t.Fatalf("rename: %d %v", st, out)
	}

	names := func(path string) (out []string) {
		t.Helper()
		st, body, _ := c.do("GET", path, nil, nil)
		if st != 200 {
			t.Fatalf("%s: %d %v", path, st, body)
		}
		items, _ := body["_array"].([]any)
		for _, l := range items {
			out = append(out, l.(map[string]any)["name"].(string))
		}
		return out
	}
	if got := names("/v1/labels"); len(got) != 2 || got[0] != "Loved" {
		t.Errorf("list: %v", got)
	}
	// A shared label travels with its library, and the report says so.
	if st, out := c.w("PUT", "/v1/labels/"+shared["id"].(string)+"/targets/works/"+work, nil); st != 204 {
		t.Fatalf("apply shared: %d %v", st, out)
	}
	get, _ := http.NewRequest("GET", srv.URL+"/v1/libraries/"+library+"/export", nil)
	get.AddCookie(c.cookie)
	exported, err := http.DefaultClient.Do(get)
	if err != nil || exported.StatusCode != 200 {
		t.Fatalf("export: %v %v", err, exported)
	}
	defer func() { _ = exported.Body.Close() }()
	post, _ := http.NewRequest("POST", srv.URL+"/v1/libraries/import", exported.Body)
	post.AddCookie(c.cookie)
	post.Header.Set("X-CSRF-Token", c.csrf)
	post.Header.Set("Content-Type", "application/x-tar")
	imported, err := http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = imported.Body.Close() }()
	var report struct {
		Labels int `json:"labels"`
	}
	if err := json.NewDecoder(imported.Body).Decode(&report); err != nil || imported.StatusCode != 200 || report.Labels != 1 {
		t.Errorf("import: %d labels=%d %v", imported.StatusCode, report.Labels, err)
	}

	listed := func(query string) int {
		t.Helper()
		st, out, _ := c.do("GET", "/v1/libraries/"+library+"/instances?"+query, nil, nil)
		if st != 200 {
			t.Fatalf("list %s: %d %v", query, st, out)
		}
		return len(out["items"].([]any))
	}
	if n := listed("label_id=" + shared["id"].(string)); n != 1 {
		t.Errorf("filtered by the label on the book: %d", n)
	}
	if n := listed("label_id=" + id); n != 0 {
		t.Errorf("filtered by an unused label: %d", n)
	}

	target := "/v1/labels/" + id + "/targets/works/" + work
	for range 2 {
		if st, out := c.w("PUT", target, nil); st != 204 {
			t.Fatalf("apply: %d %v", st, out)
		}
	}
	if got := names("/v1/targets/works/" + work + "/labels"); len(got) != 3 {
		t.Errorf("on the book: %v", got)
	}
	if st, out := c.w("DELETE", target, nil); st != 204 {
		t.Errorf("remove: %d %v", st, out)
	}
	if st, out := c.w("PUT", "/v1/labels/"+id+"/targets/publishers/"+work, nil); st != 422 {
		t.Errorf("unknown kind: %d %v", st, out)
	}
	if st, out := c.w("DELETE", "/v1/labels/"+id, nil); st != 204 {
		t.Errorf("delete: %d %v", st, out)
	}
	if st, out := c.w("DELETE", "/v1/labels/"+id, nil); st != 404 {
		t.Errorf("delete again: %d %v", st, out)
	}
}
