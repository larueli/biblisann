package api_test

import "testing"

func TestAddByTitleOverAPI(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	c.do("POST", "/v1/auth/register", map[string]string{"email": "me@example.org", "password": "tulips in the garden", "name": "Me"}, nil)
	c.login("me@example.org", "tulips in the garden")
	_, lib := c.w("POST", "/v1/libraries", map[string]string{"name": "Home"})
	base := "/v1/libraries/" + lib["id"].(string)

	book := map[string]any{"title": "The Glass Orchard", "authors": []string{"Ada Invented"}}
	st, out := c.w("POST", base+"/books", book, "Idempotency-Key", "request-0001")
	if st != 200 || out["status"] != "added" {
		t.Fatalf("add: %d %v", st, out)
	}
	inst := out["instance"].(map[string]any)
	if inst["to_check"] != true {
		t.Errorf("not marked to check: %v", inst)
	}
	if st, out := c.w("POST", base+"/books", book, "Idempotency-Key", "request-0002"); st != 200 || out["status"] != "already_owned" {
		t.Errorf("duplicate: %d %v", st, out)
	}
	if st, _ := c.w("POST", base+"/books", map[string]any{"title": "Alone", "authors": []string{}}, "Idempotency-Key", "request-0003"); st != 422 {
		t.Errorf("no author: %d", st)
	}

	count := func(query string) int {
		_, page, _ := c.do("GET", base+"/instances"+query, nil, nil)
		return len(page["items"].([]any))
	}
	if count("?to_check=true") != 1 {
		t.Errorf("to check: %d", count("?to_check=true"))
	}
	st, done := c.w("PUT", "/v1/instances/"+inst["id"].(string), map[string]any{"edition_id": inst["edition_id"], "to_check": false})
	if st != 200 || done["to_check"] != false {
		t.Fatalf("checked: %d %v", st, done)
	}
	if count("?to_check=true") != 0 || count("") != 1 {
		t.Errorf("after checking: %d of %d", count("?to_check=true"), count(""))
	}
}
