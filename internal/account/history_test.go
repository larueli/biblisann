package account_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/reading"
)

func TestAccountExportCarriesTheReadingHistory(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", true)
	b, _ := e.user(t, "b@example.org", false)
	ed, _, err := e.cat.Create(a, aid, catalog.EditionInput{ISBN: "9780306406157", Title: "Dune", Authors: []string{"A. Writer"}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	date := func(y int) *time.Time { v := time.Date(y, 4, 1, 0, 0, 0, 0, time.UTC); return &v }
	for _, finished := range []*time.Time{date(2019), date(2022)} {
		if _, err := e.rd.SetStatus(a, ed.WorkID, "read", nil, finished); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := e.acc.ExportAccount(a, &buf); err != nil {
		t.Fatal(err)
	}
	for range 2 { // importing twice adds nothing the second time
		if _, err := e.acc.ImportAccount(b, bytes.NewReader(buf.Bytes())); err != nil {
			t.Fatal(err)
		}
	}
	page, err := e.rd.History(b, reading.HistoryInput{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("history: %+v %v", page.Items, err)
	}
	if page.Items[0].FinishedOn.Year() != 2022 || page.Items[1].FinishedOn.Year() != 2019 {
		t.Errorf("dates: %+v", page.Items)
	}
}

func TestImportKeepsAnUnknownFinishDate(t *testing.T) {
	e := newEnv(t)
	b, _ := e.user(t, "b@example.org", true)
	archive := importArchive(t, "account.ndjson", `{"format":"biblisann-account","version":1}
{"t":"past_reading","r":{"book":{"title":"Dune","authors":["A. Writer"]},"status":"read"}}
{"t":"reading","r":{"book":{"title":"Dune","authors":["A. Writer"]},"status":"read"}}
`)
	if _, err := e.acc.ImportAccount(b, bytes.NewReader(archive)); err != nil {
		t.Fatal(err)
	}
	page, err := e.rd.History(b, reading.HistoryInput{})
	if err != nil || len(page.Items) != 1 || page.Items[0].FinishedOn != nil {
		t.Fatalf("history: %+v %v", page.Items, err)
	}
}

// An import runs in one long transaction. New names are registered before it, so that nobody else
// adding a book by the same author waits for the import to finish: they survive its failure, and the
// cleanup job collects them.
func TestImportRegistersNamesBeforeItsTransaction(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.user(t, "me@example.org", false)
	lib := importArchive(t, "library.ndjson", `{"format":"biblisann-library","version":1}
{"t":"library","r":{"name":"Home"}}
{"t":"edition","r":{"key":"a","title":"One","authors":["Jane Doe"],"series_name":"Cycle"}}
{"t":"edition","r":{"key":"b","title":""}}
`)
	if _, err := e.acc.ImportLibrary(ctx, bytes.NewReader(lib)); err == nil {
		t.Fatal("an invalid row must fail the import")
	}
	var authors, series, books int
	if err := e.pool.QueryRow(context.Background(),
		"SELECT (SELECT count(*) FROM authors), (SELECT count(*) FROM series), (SELECT count(*) FROM editions)").Scan(&authors, &series, &books); err != nil {
		t.Fatal(err)
	}
	if authors != 1 || series != 1 || books != 0 {
		t.Errorf("authors=%d series=%d books=%d", authors, series, books)
	}
}
