package providers

import "testing"

func TestParseDate(t *testing.T) {
	cases := map[string][3]int{
		"2004-05-12":       {2004, 5, 12},
		"2004-05":          {2004, 5, 0},
		"2004":             {2004, 0, 0},
		"May 12, 2004":     {2004, 5, 12},
		"12 May 2004":      {2004, 5, 12},
		"May 2004":         {2004, 5, 0},
		"Sep 2004":         {2004, 9, 0},
		"DL 2019":          {2019, 0, 0},
		"2004-02-31":       {2004, 0, 0},
		"printed in [?]":   {0, 0, 0},
		"  2004-05-12   ":  {2004, 5, 12},
		"c2001, repr. ...": {2001, 0, 0},
	}
	for in, want := range cases {
		if y, m, d := ParseDate(in); [3]int{y, m, d} != want {
			t.Errorf("ParseDate(%q) = %d-%d-%d, want %v", in, y, m, d, want)
		}
	}
}

func TestValidDate(t *testing.T) {
	for _, ok := range [][3]int{{0, 0, 0}, {1999, 0, 0}, {1999, 12, 0}, {2000, 2, 29}} {
		if !ValidDate(ok[0], ok[1], ok[2]) {
			t.Errorf("%v refused", ok)
		}
	}
	for _, bad := range [][3]int{{0, 5, 0}, {1999, 0, 3}, {1999, 13, 0}, {1999, 2, 29}, {1999, -1, 0}} {
		if ValidDate(bad[0], bad[1], bad[2]) {
			t.Errorf("%v accepted", bad)
		}
	}
}
