package api_test

import (
	"testing"
)

func TestReadingHistoryAPI(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	if st, out := c.w("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden"}); st != 201 {
		t.Fatalf("register: %d %v", st, out)
	}
	c.login("me@example.org", "tulips in the garden")
	st, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	if st != 201 {
		t.Fatalf("library: %d %v", st, lib)
	}
	st, scanned := c.w("POST", "/v1/libraries/"+lib["id"].(string)+"/scan", map[string]string{"isbn": "9782070612758"}, "Idempotency-Key", "history-test-1")
	if st != 200 {
		t.Fatalf("scan: %d %v", st, scanned)
	}
	instance := scanned["instance"].(map[string]any)["id"].(string)
	work := scanned["edition"].(map[string]any)["work_id"].(string)

	st, added := c.w("POST", "/v1/works/"+work+"/readings", map[string]string{"status": "read", "finished_on": "2020-03-04"})
	if st != 201 || added["finished_on"] != "2020-03-04" {
		t.Fatalf("add: %d %v", st, added)
	}
	id := added["id"].(string)
	if st, out := c.w("POST", "/v1/works/"+work+"/readings", map[string]string{"status": "reading"}); st != 422 {
		t.Errorf("an unfinished reading is not added by hand: %d %v", st, out)
	}
	if st, out := c.w("PUT", "/v1/me/readings/"+id, map[string]string{"started_on": "2020-02-01", "finished_on": "2020-03-05"}); st != 200 || out["started_on"] != "2020-02-01" {
		t.Fatalf("update: %d %v", st, out)
	}

	st, page, _ := c.do("GET", "/v1/me/readings?work_id="+work+"&year=2020", nil, nil)
	items, _ := page["items"].([]any)
	if st != 200 || len(items) != 1 {
		t.Fatalf("list: %d %v", st, page)
	}
	entry := items[0].(map[string]any)
	if entry["title"] != "Le Petit Prince" || entry["instance_id"] != instance || entry["finished_on"] != "2020-03-05" {
		t.Errorf("entry: %v", entry)
	}
	_, states, _ := c.do("GET", "/v1/me/reading?status=read", nil, nil)
	if first := states["_array"].([]any)[0].(map[string]any); first["instance_id"] != instance {
		t.Errorf("status list carries the copy: %v", first)
	}
	_, stats, _ := c.do("GET", "/v1/me/stats", nil, nil)
	if stats["works_read"] != float64(1) {
		t.Errorf("stats: %v", stats)
	}

	if st, out := c.w("DELETE", "/v1/me/readings/"+id, nil); st != 204 {
		t.Fatalf("delete: %d %v", st, out)
	}
	if st, out := c.w("DELETE", "/v1/me/readings/"+id, nil); st != 404 {
		t.Errorf("delete again: %d %v", st, out)
	}
}
