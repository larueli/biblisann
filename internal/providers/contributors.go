package providers

import "slices"

// Contributor is someone who took part in a book in a role other than writing it.
type Contributor struct {
	Name  string `json:"name"`
	Role  string `json:"role"`            // one of Roles
	Label string `json:"label,omitempty"` // what an "other" contributor did
}

// Roles lists the roles of a contributor. "other" needs a label.
var Roles = []string{"translator", "illustrator", "colorist", "cover_artist", "preface", "editor", "other"}

// Relator codes of UNIMARC (BnF list, annex C) and MARC 21. A code mapped to "" is not recorded,
// and makes its holder an author only of a book that has no other.
var (
	unimarcRoles = map[string]string{
		"730": "translator", "080": "preface", "075": "preface", "440": "illustrator", "410": "colorist",
		"140": "cover_artist", "340": "editor", "220": "editor", "651": "",
	}
	marcRoles = map[string]string{
		"trl": "translator", "wpr": "preface", "aui": "preface", "aft": "preface", "ill": "illustrator",
		"clr": "colorist", "cov": "cover_artist", "edt": "editor", "com": "editor",
	}
)

type person struct {
	name  string
	roles []string // relator codes
}

// sortPeople tells authors from contributors. Illustrators are both: on a comic album they are one
// of the authors. Translators and preface writers are never authors. Editors, colorists and cover
// artists are authors only when nobody else is, so that an anthology is still filed under a name.
func sortPeople(people []person, table map[string]string) (authors []string, contributors []Contributor) {
	var fallback []string
	for _, p := range people {
		isAuthor, mayBe := len(p.roles) == 0, false
		for _, code := range p.roles {
			role, known := table[code]
			switch {
			case !known || role == "illustrator":
				isAuthor = true
			case role != "translator" && role != "preface":
				mayBe = true
			}
			if c := (Contributor{Name: p.name, Role: role}); role != "" && !slices.Contains(contributors, c) {
				contributors = append(contributors, c)
			}
		}
		if isAuthor {
			authors = append(authors, p.name)
		} else if mayBe {
			fallback = append(fallback, p.name)
		}
	}
	if len(authors) == 0 {
		authors = fallback
	}
	return authors, contributors
}
