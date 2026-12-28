package api_test

import (
	"fmt"
	"slices"
	"testing"
)

// contributorsOf reads an edition and lists who took part in it, as "role name label".
func contributorsOf(t *testing.T, c *client, edition string) []string {
	t.Helper()
	st, out, _ := c.do("GET", edition, nil, nil)
	if st != 200 {
		t.Fatalf("read: %d %v", st, out)
	}
	var got []string
	list, _ := out["contributors"].([]any)
	for _, v := range list {
		m := v.(map[string]any)
		label, _ := m["label"].(string)
		got = append(got, fmt.Sprintf("%s %s %s", m["role"], m["name"], label))
	}
	return got
}

func TestContributorsHaveRolesAndShareAuthorRecords(t *testing.T) {
	srv, _ := newServer(t)
	c := &client{t: t, srv: srv}
	c.do("POST", "/v1/auth/register", map[string]string{"email": "admin@example.org", "password": "tulips in the garden"}, nil)
	c.login("admin@example.org", "tulips in the garden")

	st, out := c.w("POST", "/v1/editions", map[string]any{"title": "The Glass Orchard", "authors": []string{"Ada Invented"},
		"contributors": []map[string]any{{"name": "Turner, Tess", "role": "translator"}, {"name": "Ada Invented", "role": "illustrator"},
			{"name": "Mo Maker", "role": "other", "label": "Maps"}}})
	if st >= 300 {
		t.Fatalf("create: %d %v", st, out)
	}
	path := "/v1/editions/" + out["id"].(string)
	want := []string{"translator Tess Turner ", "illustrator Ada Invented ", "other Mo Maker Maps"}
	if got := contributorsOf(t, c, path); !slices.Equal(got, want) {
		t.Errorf("after creation: %q", got)
	}

	for name, bad := range map[string]map[string]any{
		"unknown role":     {"name": "X", "role": "wizard"},
		"no name":          {"name": "  ", "role": "translator"},
		"other, unlabeled": {"name": "X", "role": "other"},
	} {
		if st, _ := c.w("PATCH", path, map[string]any{"contributors": []map[string]any{bad}}); st != 422 {
			t.Errorf("%s: %d", name, st)
		}
	}

	// a translator is a person like an author: found by name, renamed and merged the same way
	st, found, _ := c.do("GET", "/v1/authors?q=turner", nil, nil)
	people := found["_array"].([]any)
	if st != 200 || len(people) != 1 {
		t.Fatalf("search: %d %v", st, found)
	}
	turner := "/v1/admin/names/authors/" + people[0].(map[string]any)["id"].(string)
	_, record, _ := c.do("GET", turner, nil, nil)
	if record["books"] != float64(1) {
		t.Errorf("books of a translator: %v", record)
	}
	if st, out := c.w("PATCH", turner, map[string]string{"name": "Teresa Turner"}); st != 204 {
		t.Fatalf("rename: %d %v", st, out)
	}
	if got := contributorsOf(t, c, path); got[0] != "translator Teresa Turner " {
		t.Errorf("after rename: %q", got)
	}
	_, other := c.w("POST", "/v1/editions", map[string]any{"title": "Another", "authors": []string{"Tessa Turner"}})
	_, ed, _ := c.do("GET", "/v1/editions/"+other["id"].(string), nil, nil)
	keep := ed["author_records"].([]any)[0].(map[string]any)["id"].(string)
	gone := people[0].(map[string]any)["id"].(string)
	if st, out := c.w("POST", "/v1/admin/names/authors/"+keep+"/merge", map[string]string{"other_id": gone}); st != 204 {
		t.Fatalf("merge: %d %v", st, out)
	}
	if got := contributorsOf(t, c, path); got[0] != "translator Tessa Turner " {
		t.Errorf("after merge: %q", got)
	}

	// an edit replaces the list; an empty one removes everybody
	if st, out := c.w("PATCH", path, map[string]any{"contributors": []map[string]any{{"name": "Cy Colour", "role": "colorist"}}}); st != 200 {
		t.Fatalf("edit: %d %v", st, out)
	}
	if got := contributorsOf(t, c, path); !slices.Equal(got, []string{"colorist Cy Colour "}) {
		t.Errorf("after edit: %q", got)
	}
	c.w("PATCH", path, map[string]any{"contributors": []map[string]any{}})
	if got := contributorsOf(t, c, path); len(got) != 0 {
		t.Errorf("after clearing: %q", got)
	}
}
