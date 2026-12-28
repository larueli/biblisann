package providers

import (
	"context"
	"slices"
	"testing"
)

// The shape of a recent record: the publication is in 214, and each name carries its role.
const bnfRolesXML = `<srw:searchRetrieveResponse xmlns:srw="x" xmlns:mxc="y"><srw:records><srw:record><srw:recordData><mxc:record>
   <mxc:datafield tag="200"><mxc:subfield code="a">The Glass Orchard</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="214"><mxc:subfield code="c">Glass Press</mxc:subfield><mxc:subfield code="d">DL 2018</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="214"><mxc:subfield code="a">printed elsewhere</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="700"><mxc:subfield code="a">Invented</mxc:subfield><mxc:subfield code="b">Ada</mxc:subfield><mxc:subfield code="4">070</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="702"><mxc:subfield code="a">Turner</mxc:subfield><mxc:subfield code="b">Tess</mxc:subfield><mxc:subfield code="4">730</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="702"><mxc:subfield code="a">Preface</mxc:subfield><mxc:subfield code="b">Paul</mxc:subfield><mxc:subfield code="4">080</mxc:subfield></mxc:datafield>
   <mxc:datafield tag="701"><mxc:subfield code="a">Drawer</mxc:subfield><mxc:subfield code="b">Dan</mxc:subfield><mxc:subfield code="4">440</mxc:subfield></mxc:datafield>
</mxc:record></srw:recordData></srw:record></srw:records></srw:searchRetrieveResponse>`

func TestBnFLeavesTranslatorsOutOfAuthors(t *testing.T) {
	r, err := (BnF{Fetcher: &fakeFetcher{status: 200, body: bnfRolesXML}}).Lookup(context.Background(), "9780306406157")
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	if r.Publisher != "Glass Press" || r.Year != 2018 {
		t.Errorf("publication %q %d", r.Publisher, r.Year)
	}
	// The illustrator stays: on a comic album they are one of the authors.
	if want := []string{"Ada Invented", "Dan Drawer"}; !slices.Equal(r.Authors, want) {
		t.Errorf("authors %v", r.Authors)
	}
}

func TestMarcLeavesTranslatorsOutOfAuthors(t *testing.T) {
	body := `<searchRetrieveResponse><records><record><recordData><record>
	  <datafield tag="245"><subfield code="a">The Glass Orchard</subfield></datafield>
	  <datafield tag="100"><subfield code="a">Invented, Ada</subfield><subfield code="4">aut</subfield></datafield>
	  <datafield tag="700"><subfield code="a">Turner, Tess</subfield><subfield code="4">trl</subfield></datafield>
	</record></recordData></record></records></searchRetrieveResponse>`
	r, err := (SRUMarc{Fetcher: &fakeFetcher{status: 200, body: body}, Query: "https://example.org/?q=%s"}).Lookup(context.Background(), "9780306406157")
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	if want := []string{"Ada Invented"}; !slices.Equal(r.Authors, want) {
		t.Errorf("authors %v", r.Authors)
	}
}
