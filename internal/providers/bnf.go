package providers

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// BnF queries the Bibliothèque nationale de France SRU service and reads UNIMARC.
type BnF struct {
	Fetcher Fetcher
	BaseURL string // default https://catalogue.bnf.fr/api/SRU
}

// Name implements Provider.
func (BnF) Name() string { return "bnf" }

type sruResponse struct {
	Records []struct {
		Data struct {
			Record unimarc `xml:"record"`
		} `xml:"recordData"`
	} `xml:"records>record"`
}

type unimarc struct {
	Data []struct {
		Tag string `xml:"tag,attr"`
		Sub []struct {
			Code  string `xml:"code,attr"`
			Value string `xml:",chardata"`
		} `xml:"subfield"`
	} `xml:"datafield"`
}

// price reads 010$d. A record can carry several 010, one per binding: only the one of the ISBN
// asked for counts, or a lone one that names no ISBN.
func (u unimarc) price(isbn13 string) Price {
	var lone []string
	fields := 0
	for _, f := range u.Data {
		if f.Tag != "010" {
			continue
		}
		fields++
		var isbn, price string
		for _, s := range f.Sub {
			switch s.Code {
			case "a":
				isbn = strings.ReplaceAll(clean(s.Value), "-", "")
			case "d":
				price = clean(s.Value)
			}
		}
		// The ISBN-10 of a 978 book is its middle digits and another check digit.
		if isbn == isbn13 || (len(isbn) == 10 && isbn13 == "978"+isbn[:9]+isbn13[len(isbn13)-1:]) {
			return ParsePrice(price)
		}
		if isbn == "" {
			lone = append(lone, price)
		}
	}
	if fields == 1 && len(lone) == 1 {
		return ParsePrice(lone[0])
	}
	return Price{}
}

func (u unimarc) sub(tag, code string) []string {
	var out []string
	for _, f := range u.Data {
		if f.Tag != tag {
			continue
		}
		for _, s := range f.Sub {
			if s.Code == code {
				out = append(out, clean(s.Value))
			}
		}
	}
	return out
}

func (u unimarc) first(tag, code string) string {
	if v := u.sub(tag, code); len(v) > 0 {
		return v[0]
	}
	return ""
}

var pagesRe = regexp.MustCompile(`(\d{1,5})\s*(p\.|pages|p\b)`)

// Lookup implements Provider.
func (b BnF) Lookup(ctx context.Context, isbn13 string) (*Record, error) {
	base := b.BaseURL
	if base == "" {
		base = "https://catalogue.bnf.fr/api/SRU"
	}
	q := url.Values{}
	q.Set("version", "1.2")
	q.Set("operation", "searchRetrieve")
	q.Set("query", fmt.Sprintf(`bib.isbn adj "%s"`, isbn13))
	q.Set("recordSchema", "unimarcxchange")
	q.Set("maximumRecords", "1")
	resp, err := b.Fetcher.Get(ctx, base+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("%w: bnf: %w", ErrUpstream, err)
	}
	if resp.Status != 200 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%w: bnf: status %d", ErrUpstream, resp.Status)
	}
	body, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("%w: bnf: %w", ErrUpstream, err)
	}
	return parseBnF(body, isbn13)
}

func parseBnF(body []byte, isbn13 string) (*Record, error) {
	var sru sruResponse
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	dec.Strict = false
	// encoding/xml never resolves external entities, so XXE is not possible.
	if err := dec.Decode(&sru); err != nil {
		return nil, fmt.Errorf("%w: bnf: bad XML", ErrUpstream)
	}
	if len(sru.Records) == 0 {
		return nil, nil
	}
	m := sru.Records[0].Data.Record
	title := m.first("200", "a")
	if title == "" {
		return nil, nil
	}
	// Recent records give the publication in 214, older ones in 210.
	publication := "214"
	if m.first(publication, "c") == "" && m.first(publication, "d") == "" {
		publication = "210"
	}
	r := &Record{
		Title:     title,
		Subtitle:  m.first("200", "e"),
		Publisher: m.first(publication, "c"),
		Language:  iso2(m.first("101", "a")),
	}
	if y := yearRe.FindString(m.first(publication, "d")); y != "" {
		r.Year, _ = strconv.Atoi(y)
	}
	if pm := pagesRe.FindStringSubmatch(m.first("215", "a")); pm != nil {
		r.Pages, _ = strconv.Atoi(pm[1])
	}
	r.ListPrice = m.price(isbn13)
	r.Description = m.first("330", "a")
	r.Series = m.first("225", "a")
	if v := m.first("225", "v"); v != "" {
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			r.SeriesPos = &n
		}
	}
	// 700/701/702: personal names, $a surname, $b forename and $4 the role.
	var people []person
	for _, f := range m.Data {
		if f.Tag != "700" && f.Tag != "701" && f.Tag != "702" {
			continue
		}
		var last, first string
		var roles []string
		for _, s := range f.Sub {
			switch s.Code {
			case "4":
				roles = append(roles, clean(s.Value))
			case "a":
				last = clean(s.Value)
			case "b":
				first = clean(s.Value)
			}
		}
		if name := strings.TrimSpace(first + " " + last); name != "" {
			people = append(people, person{name, roles})
		}
	}
	r.Authors, r.Contributors = sortPeople(people, unimarcRoles)
	return r, nil
}

// iso2 maps the common ISO 639-2 codes used by UNIMARC to ISO 639-1.
func iso2(code string) string {
	switch strings.ToLower(code) {
	case "fre", "fra":
		return "fr"
	case "eng":
		return "en"
	case "ger", "deu":
		return "de"
	case "spa":
		return "es"
	case "ita":
		return "it"
	case "por":
		return "pt"
	case "dut", "nld":
		return "nl"
	case "lat":
		return "la"
	}
	return ""
}
