package labels_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/labels"
	"github.com/larueli/biblisann/internal/library"
)

// A home library with one book on a shelf and in a list, its owner, an editor, a reader and a
// stranger with a library of their own.
type env struct {
	t                                        *testing.T
	pool                                     *pgxpool.Pool
	svc                                      *labels.Service
	owner, editor, reader, stranger          context.Context
	home, away                               uuid.UUID
	work, author, series, place, list, other uuid.UUID // other: a work in the stranger's library
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	lib := library.NewService(pool)
	cat := catalog.NewService(pool, catalog.Config{})
	e := &env{t: t, pool: pool, svc: labels.NewService(pool, lib)}
	user := func(email string) context.Context {
		var id uuid.UUID
		e.scan(&id, "INSERT INTO users (email) VALUES ($1) RETURNING id", email)
		return authz.With(ctx, &authz.Principal{UserID: id, Via: "session"})
	}
	e.owner, e.editor = user("owner@example.org"), user("editor@example.org")
	e.reader, e.stranger = user("reader@example.org"), user("stranger@example.org")
	newLibrary := func(who context.Context, name string) uuid.UUID {
		l, err := lib.CreateLibrary(who, name)
		if err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	e.home, e.away = newLibrary(e.owner, "Home"), newLibrary(e.stranger, "Away")
	for who, role := range map[context.Context]string{e.editor: "edit", e.reader: "read"} {
		e.exec("INSERT INTO library_members (library_id, user_id, role) VALUES ($1, $2, $3)", e.home, userOf(who), role)
	}
	add := func(who context.Context, libraryID uuid.UUID, title, author, series string) uuid.UUID {
		ed, _, err := cat.Create(ctx, userOf(who), catalog.EditionInput{Title: title, Authors: []string{author}, Series: series}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lib.AddInstance(who, libraryID, library.InstanceInput{EditionID: ed.ID}, ""); err != nil {
			t.Fatal(err)
		}
		return ed.WorkID
	}
	e.work = add(e.owner, e.home, "Harbour", "Marlowe Quintrell", "Tides")
	e.other = add(e.stranger, e.away, "Delta", "Imogen Vasquez", "")
	e.scan(&e.author, "SELECT id FROM authors WHERE name = 'Marlowe Quintrell'")
	e.scan(&e.series, "SELECT id FROM series WHERE name = 'Tides'")
	e.scan(&e.place, "INSERT INTO places (library_id, name) VALUES ($1, 'Shelf') RETURNING id", e.home)
	e.scan(&e.list, "INSERT INTO lists (library_id, name) VALUES ($1, 'Later') RETURNING id", e.home)
	return e
}

func userOf(ctx context.Context) uuid.UUID {
	p, _ := authz.From(ctx)
	return p.UserID
}

func (e *env) scan(dst any, query string, args ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(dst); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) create(who context.Context, name string, libraryID *uuid.UUID) uuid.UUID {
	e.t.Helper()
	l, err := e.svc.Create(who, name, "teal", libraryID)
	if err != nil {
		e.t.Fatal(err)
	}
	return l.ID
}

func (e *env) on(who context.Context, kind labels.Kind, target uuid.UUID) []string {
	e.t.Helper()
	found, err := e.svc.On(who, kind, target)
	if err != nil {
		e.t.Fatal(err)
	}
	out := []string{}
	for _, l := range found {
		out = append(out, l.Name)
	}
	return out
}

func TestSharedAndPrivateLabelsOnEveryKind(t *testing.T) {
	e := newEnv(t)
	shared := e.create(e.editor, "Signed", &e.home)
	private := e.create(e.reader, "Favourite", nil)
	for kind, target := range map[labels.Kind]uuid.UUID{
		labels.Works: e.work, labels.Authors: e.author, labels.Series: e.series, labels.Places: e.place, labels.Lists: e.list,
	} {
		t.Run(string(kind), func(t *testing.T) {
			e.t = t
			for range 2 { // applying twice is applying once
				if err := e.svc.Apply(e.editor, shared, kind, target); err != nil {
					t.Fatal(err)
				}
				if err := e.svc.Apply(e.reader, private, kind, target); err != nil {
					t.Fatal(err)
				}
			}
			if got := e.on(e.reader, kind, target); !slices.Equal(got, []string{"Favourite", "Signed"}) {
				t.Errorf("reader sees %v", got)
			}
			// A private label is its owner's alone, even from the library's administrator.
			if got := e.on(e.owner, kind, target); !slices.Equal(got, []string{"Signed"}) {
				t.Errorf("owner sees %v", got)
			}
			if _, err := e.svc.On(e.stranger, kind, target); !errors.Is(err, authz.ErrNotFound) {
				t.Errorf("stranger: %v", err)
			}
			if err := e.svc.Remove(e.editor, shared, kind, target); err != nil {
				t.Fatal(err)
			}
			if got := e.on(e.owner, kind, target); len(got) != 0 {
				t.Errorf("after removal %v", got)
			}
		})
	}
}

func TestLabelPermissions(t *testing.T) {
	e := newEnv(t)
	shared := e.create(e.owner, "Signed", &e.home)
	private := e.create(e.reader, "Favourite", nil)
	name, readOnly := "Other", authz.With(context.Background(), &authz.Principal{UserID: userOf(e.owner), Via: "token", Scopes: []string{"read"}})
	elsewhere := authz.With(context.Background(), &authz.Principal{UserID: userOf(e.owner), Via: "token", LibraryIDs: []uuid.UUID{e.away}})

	forbidden, notFound := authz.ErrForbidden, authz.ErrNotFound
	_, createByReader := e.svc.Create(e.reader, "Mine", "red", &e.home)
	_, createByStranger := e.svc.Create(e.stranger, "Mine", "red", &e.home)
	_, createByReadToken := e.svc.Create(readOnly, "Mine", "red", nil)
	_, createElsewhere := e.svc.Create(elsewhere, "Mine", "red", &e.home)
	for name, tc := range map[string]struct{ got, want error }{
		"a reader creates a shared label":   {createByReader, forbidden},
		"a stranger creates one":            {createByStranger, notFound},
		"a read token creates a label":      {createByReadToken, forbidden},
		"a token limited to another":        {createElsewhere, notFound},
		"a reader renames a shared label":   {e.svc.Update(e.reader, shared, &name, nil), forbidden},
		"a reader applies a shared label":   {e.svc.Apply(e.reader, shared, labels.Works, e.work), forbidden},
		"a reader deletes a shared label":   {e.svc.Delete(e.reader, shared), forbidden},
		"the administrator renames private": {e.svc.Update(e.owner, private, &name, nil), notFound},
		"the administrator applies private": {e.svc.Apply(e.owner, private, labels.Works, e.work), notFound},
		"the administrator deletes private": {e.svc.Delete(e.owner, private), notFound},
		"a stranger deletes a shared label": {e.svc.Delete(e.stranger, shared), notFound},
		"a shared label on another's book":  {e.svc.Apply(e.owner, shared, labels.Works, e.other), notFound},
		"a private label on an unseen book": {e.svc.Apply(e.reader, private, labels.Works, e.other), notFound},
		"a private label on nothing":        {e.svc.Apply(e.reader, private, labels.Places, uuid.New()), notFound},
		"a label that does not exist":       {e.svc.Apply(e.owner, uuid.New(), labels.Works, e.work), notFound},
		"a kind that does not exist":        {e.svc.Apply(e.owner, shared, "publishers", e.work), notFound},
	} {
		if !errors.Is(tc.got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, tc.got, tc.want)
		}
	}
}

func TestLabelsListedToTheirAudience(t *testing.T) {
	e := newEnv(t)
	e.create(e.owner, "Signed", &e.home)
	e.create(e.reader, "Favourite", nil)
	names := func(who context.Context) []string {
		all, err := e.svc.List(who)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, l := range all {
			out = append(out, l.Name)
		}
		return out
	}
	if got := names(e.reader); !slices.Equal(got, []string{"Favourite", "Signed"}) {
		t.Errorf("reader: %v", got)
	}
	if got := names(e.owner); !slices.Equal(got, []string{"Signed"}) {
		t.Errorf("owner: %v", got)
	}
	if got := names(e.stranger); len(got) != 0 {
		t.Errorf("stranger: %v", got)
	}
}

func TestLabelNamesAndColours(t *testing.T) {
	e := newEnv(t)
	l, err := e.svc.Create(e.owner, "  To  read\u200b again ", "red", &e.home)
	if err != nil || l.Name != "To read again" {
		t.Fatalf("cleaned name %q: %v", l.Name, err)
	}
	// Unique per owner, ignoring case, but each owner has their own names.
	if _, err := e.svc.Create(e.editor, "TO READ AGAIN", "blue", &e.home); !errors.Is(err, labels.ErrConflict) {
		t.Errorf("same name in the library: %v", err)
	}
	e.create(e.owner, "To read again", nil)
	e.create(e.reader, "To read again", nil)
	e.create(e.stranger, "To read again", &e.away)
	second := e.create(e.owner, "Second", &e.home)
	taken := "to read again"
	if err := e.svc.Update(e.owner, second, &taken, nil); !errors.Is(err, labels.ErrConflict) {
		t.Errorf("rename to a taken name: %v", err)
	}
	for _, tc := range []struct{ name, colour string }{
		{"", "red"}, {" \u200b", "red"}, {string(make([]byte, 101)), "red"}, {"a\x00b", "red"}, {"\xff", "red"}, {"Fine", "#ff0000"}, {"Fine", ""},
	} {
		if _, err := e.svc.Create(e.owner, tc.name, tc.colour, nil); !errors.Is(err, labels.ErrInvalid) {
			t.Errorf("%q %q: %v", tc.name, tc.colour, err)
		}
	}
	green := "green"
	if err := e.svc.Update(e.owner, l.ID, nil, &green); err != nil {
		t.Fatal(err)
	}
	all, _ := e.svc.List(e.owner)
	if !slices.ContainsFunc(all, func(x labels.Label) bool { return x.ID == l.ID && x.Color == "green" && x.Name == "To read again" }) {
		t.Errorf("after recolouring: %+v", all)
	}
}

func TestLabelsPerOwnerAreBounded(t *testing.T) {
	e := newEnv(t)
	e.exec("INSERT INTO labels (owner_id, name, color) SELECT $1, 'n' || g, 'red' FROM generate_series(1, $2::int) g", userOf(e.owner), labels.MaxPerOwner)
	if _, err := e.svc.Create(e.owner, "n"+strconv.Itoa(labels.MaxPerOwner+1), "red", nil); !errors.Is(err, labels.ErrInvalid) {
		t.Errorf("one label too many: %v", err)
	}
}

// The permission needed to take a label off depends on the kind named, so the kind must also
// decide which link goes.
func TestRemoveTakesOffOnlyTheKindNamed(t *testing.T) {
	e := newEnv(t)
	l, err := e.svc.Create(e.owner, "Signed", "red", &e.home)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Apply(e.owner, l.ID, labels.Works, e.work); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Remove(e.owner, l.ID, labels.Lists, e.work); err != nil {
		t.Fatal(err)
	}
	if on, err := e.svc.On(e.owner, labels.Works, e.work); err != nil || len(on) != 1 {
		t.Errorf("removed as a list: %v %v", on, err)
	}
}

func TestLinksAreBoundedPerOwner(t *testing.T) {
	e := newEnv(t)
	l, err := e.svc.Create(e.owner, "Signed", "red", &e.home)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Apply(e.owner, l.ID, labels.Works, e.work); err != nil {
		t.Fatal(err)
	}
	e.exec(`WITH made AS (INSERT INTO lists (library_id, name)
			SELECT $1, 'l' || g FROM generate_series(1, $3::int) g RETURNING id)
		INSERT INTO label_links (label_id, list_id) SELECT $2, id FROM made`, e.home, l.ID, labels.MaxLinksPerOwner-1)
	if err := e.svc.Apply(e.owner, l.ID, labels.Places, e.place); !errors.Is(err, labels.ErrInvalid) {
		t.Errorf("past the bound: %v", err)
	}
	if err := e.svc.Apply(e.owner, l.ID, labels.Works, e.work); err != nil {
		t.Errorf("applying again at the bound: %v", err)
	}
}
