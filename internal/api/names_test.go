package api_test

import (
	"context"
	"net/url"
	"testing"
)

func TestNamesAPI(t *testing.T) {
	srv, _, pool := newServerWithPool(t)
	c := &client{t: t, srv: srv}
	if st, out := c.w("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden"}); st != 201 {
		t.Fatalf("register: %d %v", st, out)
	}
	c.login("me@example.org", "tulips in the garden")
	_, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	library := lib["id"].(string)

	// A book with no copy anywhere, spelled almost like the one scanned next.
	st, other := c.w("POST", "/v1/editions", map[string]any{"title": "Elsewhere", "authors": []string{"Saint-Exupérie"}, "series_name": "Harbours"})
	if st != 201 {
		t.Fatalf("create: %d %v", st, other)
	}
	st, scanned := c.w("POST", "/v1/libraries/"+library+"/scan", map[string]string{"isbn": "9782070612758"}, "Idempotency-Key", "names-test-1")
	if st != 200 {
		t.Fatalf("scan: %d %v", st, scanned)
	}
	if similar, _ := scanned["similar_names"].([]any); len(similar) != 1 || similar[0] != "Saint-Exupéry" {
		t.Errorf("scan hint: %v", scanned["similar_names"])
	}

	names := func(path string) (out []string) {
		t.Helper()
		st, body, _ := c.do("GET", path, nil, nil)
		if st != 200 {
			t.Fatalf("%s: %d %v", path, st, body)
		}
		for _, n := range body["_array"].([]any) {
			out = append(out, n.(map[string]any)["name"].(string))
		}
		return out
	}
	if got := names("/v1/authors?q=saint"); len(got) != 2 {
		t.Errorf("an administrator is offered every author: %v", got)
	}
	if got := names("/v1/series?q=harb"); len(got) != 1 {
		t.Errorf("series: %v", got)
	}

	st, page, _ := c.do("GET", "/v1/admin/names/authors/duplicates", nil, nil)
	pairs, _ := page["_array"].([]any)
	if st != 200 || len(pairs) != 1 {
		t.Fatalf("duplicates: %d %v", st, page)
	}
	pair := pairs[0].(map[string]any)
	ids := map[string]string{}
	for _, side := range []string{"a", "b"} {
		record := pair[side].(map[string]any)
		ids[record["name"].(string)] = record["id"].(string)
	}
	keep, gone := ids["Saint-Exupéry"], ids["Saint-Exupérie"]
	base := "/v1/admin/names/authors/" + keep

	if st, out := c.w("PATCH", base, map[string]string{"name": "Saint-Exupérie"}); st != 409 {
		t.Errorf("a taken name: %d %v", st, out)
	}
	if st, out := c.w("PATCH", base, map[string]string{"name": "Antoine de Saint-Exupéry"}); st != 204 {
		t.Fatalf("rename: %d %v", st, out)
	}
	if st, out := c.w("POST", base+"/merge", map[string]string{"other_id": gone}); st != 204 {
		t.Fatalf("merge: %d %v", st, out)
	}
	st, record, _ := c.do("GET", base, nil, nil)
	if st != 200 || record["name"] != "Antoine de Saint-Exupéry" || record["books"] != float64(2) {
		t.Fatalf("record: %d %v", st, record)
	}
	spelling := "?name=" + url.QueryEscape("Saint-Exupérie")
	if st, out := c.w("DELETE", base+"/spellings"+spelling, nil); st != 204 {
		t.Errorf("remove spelling: %d %v", st, out)
	}
	if st, out := c.w("DELETE", base+"/spellings?name="+url.QueryEscape("Antoine de Saint-Exupéry"), nil); st != 422 {
		t.Errorf("remove the current name: %d %v", st, out)
	}
	if st, out := c.w("POST", base+"/not-same", map[string]string{"other_id": gone}); st != 404 {
		t.Errorf("not the same as a merged record: %d %v", st, out)
	}
	if st, _, _ := c.do("GET", "/v1/admin/names/publishers/duplicates", nil, nil); st != 422 {
		t.Errorf("unknown kind: %d", st)
	}

	// The same account without administration: the screen does not exist for it, and it is offered
	// only the names of books it can see.
	c.w("POST", "/v1/editions", map[string]any{"title": "Unseen", "authors": []string{"Saint Nobody"}})
	if _, err := pool.Exec(context.Background(), "UPDATE users SET is_admin = false"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/admin/names/authors/duplicates", base} {
		if st, _, _ := c.do("GET", path, nil, nil); st != 404 {
			t.Errorf("%s: %d", path, st)
		}
	}
	if st, out := c.w("PATCH", base, map[string]string{"name": "Mine"}); st != 404 {
		t.Errorf("rename by a member: %d %v", st, out)
	}
	if got := names("/v1/authors?q=saint"); len(got) != 1 || got[0] != "Antoine de Saint-Exupéry" {
		t.Errorf("visible authors: %v", got)
	}
}
