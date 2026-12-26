package catalog_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/dbtest"
)

func namesEnv(t *testing.T) (*catalog.Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	pool := dbtest.Pool(t)
	var user uuid.UUID
	if err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email) VALUES ('names@example.org') RETURNING id").Scan(&user); err != nil {
		t.Fatal(err)
	}
	return catalog.NewService(pool, catalog.Config{}), pool, user
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Which spellings are one name, and which are two (ADR 0034).
func TestNameKeys(t *testing.T) {
	_, pool, _ := namesEnv(t)
	for _, tc := range []struct {
		fn, a, b string
		same     bool
	}{
		{"author_key", "Jane Doe", "  jane   DOE. ", true},
		{"author_key", "Jane Doe", "Doe, Jane", true},
		{"author_key", "José Núñez", "Jose Nunez", true},
		{"author_key", "J.R.R. Example", "J. R. R. Example", true},
		{"author_key", "Sam Doe, Jr.", "Jr. Sam Doe", false},
		{"author_key", "Jane Doe", "John Doe", false},
		{"author_key", "Jane Doe", "Doe Jane", false},
		{"author_key", "???", "!!!", false},
		// Not "Last, First": a suffix, or two people.
		{"author_key", "Jane Doe, M.D.", "M.D. Jane Doe", false},
		{"author_key", "Doe, M.D.", "M.D. Doe", false},
		{"author_key", "Jane Doe, John Roe", "John Roe Jane Doe", false},
		{"author_key", "Le Roe, Jane K.", "Jane K. Le Roe", true},
		// Invisible characters do not make a name.
		{"author_key", "Jane\u202e Doe\u200b", "Jane Doe", true},
		{"name_key", "Yes, Captain", "Captain Yes", false},
	} {
		var same bool
		query := "SELECT " + tc.fn + "($1) = " + tc.fn + "($2)"
		if err := pool.QueryRow(context.Background(), query, tc.a, tc.b).Scan(&same); err != nil {
			t.Fatal(err)
		}
		if same != tc.same {
			t.Errorf("%s(%q) = %s(%q): got %v", tc.fn, tc.a, tc.fn, tc.b, same)
		}
	}
}

func TestSameNameIsOneRecord(t *testing.T) {
	ctx := context.Background()
	cat, pool, user := namesEnv(t)
	first, _, err := cat.Create(ctx, user, catalog.EditionInput{Title: "One", Authors: []string{"Jane Doe"}, Series: "The Cycle"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := cat.Create(ctx, user, catalog.EditionInput{Title: "Two", Authors: []string{"doe, jane", "Jane  Doe", "Jon Doe"}, Series: "the cycle."}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Authors) != 2 || second.Authors[0] != "Jane Doe" || second.Authors[1] != "Jon Doe" {
		t.Errorf("authors shown under the record's name, once each: %q", second.Authors)
	}
	if first.SeriesName != "The Cycle" || second.SeriesName != "The Cycle" {
		t.Errorf("series: %q %q", first.SeriesName, second.SeriesName)
	}
	if n := count(t, pool, "SELECT count(*) FROM authors"); n != 2 {
		t.Errorf("authors: %d", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM series"); n != 1 {
		t.Errorf("series: %d", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM edition_authors WHERE edition_id = $1", second.ID); n != 2 {
		t.Errorf("links: %d", n)
	}
	// The same book typed with another spelling is the same work.
	other, _, err := cat.Create(ctx, user, catalog.EditionInput{Title: "One", Authors: []string{"DOE, Jane"}, Publisher: "Elsewhere"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if other.WorkID != first.WorkID {
		t.Error("a second work was created for another spelling of the author")
	}
}

func TestEditingABookMovesItsLinks(t *testing.T) {
	cat, pool, user := namesEnv(t)
	e, _, err := cat.Create(context.Background(), user, catalog.EditionInput{Title: "One", Authors: []string{"Jane Doe"}, Series: "Cycle"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.With(context.Background(), &authz.Principal{UserID: user, IsAdmin: true, Via: "session"})
	authors, series := []string{"John Roe", "Jane Doe"}, ""
	got, err := cat.Update(admin, e.ID, catalog.EditionPatch{Authors: &authors, Series: &series})
	if err != nil {
		t.Fatal(err)
	}
	if got.SeriesName != "" || got.SeriesID != nil {
		t.Errorf("series kept: %q %v", got.SeriesName, got.SeriesID)
	}
	n := count(t, pool, `SELECT count(*) FROM edition_authors ea JOIN authors a ON a.id = ea.author_id
		WHERE ea.edition_id = $1 AND ((a.name = 'John Roe' AND ea.position = 1) OR (a.name = 'Jane Doe' AND ea.position = 2))`, e.ID)
	if n != 2 {
		t.Errorf("links in order: %d", n)
	}
}

// Two scans at once bring the same new author.
func TestSameNewNameAtOnce(t *testing.T) {
	cat, pool, user := namesEnv(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			authors := []string{"Jane Doe", "John Roe"}
			if i%2 == 1 {
				authors = []string{"John Roe", "Jane Doe"}
			}
			if _, _, err := cat.Create(context.Background(), user, catalog.EditionInput{
				Title: uuid.NewString(), Authors: authors, Series: "Cycle"}, "", nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := count(t, pool, "SELECT count(*) FROM authors"); n != 2 {
		t.Errorf("authors: %d", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM series"); n != 1 {
		t.Errorf("series: %d", n)
	}
}

// A name's first spelling is shown in every library: it must not carry invisible characters.
func TestInvisibleCharactersAreNotStored(t *testing.T) {
	cat, pool, user := namesEnv(t)
	e, _, err := cat.Create(context.Background(), user, catalog.EditionInput{Title: "One",
		Authors: []string{"Jane\u202e Doe", "\u200b"}, Series: "\ufeffCycle"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Authors) != 1 || e.Authors[0] != "Jane Doe" || e.SeriesName != "Cycle" {
		t.Errorf("stored: %q %q", e.Authors, e.SeriesName)
	}
	if n := count(t, pool, "SELECT count(*) FROM authors"); n != 1 {
		t.Errorf("authors: %d", n)
	}
}
