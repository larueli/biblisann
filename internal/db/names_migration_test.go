package db_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/larueli/biblisann/internal/db"
	"github.com/larueli/biblisann/migrations"
)

// Books added before authors and series were records are converted, under the most frequent
// spelling (ADR 0034).
func TestMigrationConvertsNames(t *testing.T) {
	ctx := context.Background()
	pool := newPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO libraries (id, name) VALUES ('00000000-0000-0000-0000-0000000000a1', 'Home')`)
	exec(`INSERT INTO works (id, title, authors) VALUES ('00000000-0000-0000-0000-0000000000b1', 'Book', '{"doe, jane"}')`)
	for _, spelling := range []string{"doe, jane", "Jane Doe", "Jane Doe"} {
		exec(`INSERT INTO editions (work_id, title, authors, series_name) VALUES ('00000000-0000-0000-0000-0000000000b1', 'Book', '{"` + spelling + `"}', 'Cycle')`)
	}
	exec(`INSERT INTO instances (library_id, edition_id) SELECT '00000000-0000-0000-0000-0000000000a1', id FROM editions WHERE authors = '{"doe, jane"}'`)
	exec(`INSERT INTO lists (id, library_id, name) VALUES ('00000000-0000-0000-0000-0000000000c1', '00000000-0000-0000-0000-0000000000a1', 'To buy')`)
	exec(`INSERT INTO list_items (list_id, title, authors, series_name) VALUES ('00000000-0000-0000-0000-0000000000c1', 'Other', '{"doe, jane","New Name"}', 'CYCLE')`)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	for query, want := range map[string]int{
		"SELECT count(*) FROM authors WHERE name = 'Jane Doe'":                                     1,
		"SELECT count(*) FROM authors":                                                             1,
		"SELECT count(*) FROM series WHERE name = 'Cycle'":                                         1,
		"SELECT count(*) FROM editions WHERE authors = '{\"Jane Doe\"}' AND series_id IS NOT NULL": 3,
		"SELECT count(*) FROM edition_authors":                                                     3,
		"SELECT count(*) FROM works WHERE authors = '{\"Jane Doe\"}'":                              1,
		// Offline clients learn about the book whose author changed.
		"SELECT count(*) FROM changes WHERE entity = 'instance' AND op = 'upsert'": 1,
	} {
		var got int
		if err := pool.QueryRow(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: got %d (%v), want %d", query, got, err, want)
		}
	}
	var authors []string
	var series string
	if err := pool.QueryRow(ctx, "SELECT authors, series_name FROM list_items").Scan(&authors, &series); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(authors, []string{"Jane Doe", "New Name"}) || series != "Cycle" {
		t.Errorf("list entry: %q %q", authors, series)
	}
}

// The C locale, CloudNativePG's default, knows only ASCII letters. Matching must not depend on it,
// or unrelated names in other scripts would be merged.
func TestNameKeysDoNotDependOnTheLocale(t *testing.T) {
	ctx := context.Background()
	admin := newPool(t)
	if _, err := admin.Exec(ctx, "CREATE DATABASE clocale TEMPLATE template0 ENCODING 'UTF8' LC_COLLATE 'C' LC_CTYPE 'C'"); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, strings.Replace(admin.Config().ConnString(), "/biblisann?", "/clocale?", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"進撃の巨人 1", "鬼滅の刃 1", false},
		{"Иван Иванов A", "Пётр Петров A", false},
		{"ИВАН ИВАНОВ", "иван иванов", true},
		{"Émile Zola", "émile zola", true},
	} {
		var same bool
		if err := pool.QueryRow(ctx, "SELECT name_key($1) = name_key($2)", tc.a, tc.b).Scan(&same); err != nil || same != tc.same {
			t.Errorf("name_key(%q) = name_key(%q): got %v (%v)", tc.a, tc.b, same, err)
		}
	}

	// pg_trgm counts only the letters the database locale knows: unrelated names in other scripts
	// must not be suggested as duplicates because their few ASCII characters agree.
	for _, name := range []string{"進撃の巨人 A", "鬼滅の刃 A", "Иван Иванов A", "Пётр Петров A"} {
		if _, err := pool.Exec(ctx, "SELECT resolve_authors(ARRAY[$1::text]), resolve_series($1::text)", name); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"author_candidates", "series_candidates"} {
		var pairs int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+fn+"(NULL)").Scan(&pairs); err != nil || pairs != 0 {
			t.Errorf("%s: %d unrelated pairs (%v)", fn, pairs, err)
		}
	}
}
