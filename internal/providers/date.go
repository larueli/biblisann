package providers

import (
	"strconv"
	"strings"
	"time"
)

// Ways providers write a publication date, with whether the day is part of it.
var dateLayouts = []struct {
	layout string
	day    bool
}{
	{"2006-01-02", true}, {"January 2, 2006", true}, {"Jan 2, 2006", true}, {"2 January 2006", true}, {"2 Jan 2006", true},
	{"2006-01", false}, {"January 2006", false}, {"Jan 2006", false},
}

// ParseDate reads a publication date as precisely as it is written. Zero means unknown: text that
// is not a plain date still gives its year.
func ParseDate(s string) (year, month, day int) {
	s = strings.TrimSpace(s)
	year, _ = strconv.Atoi(yearRe.FindString(s))
	if year == 0 {
		return 0, 0, 0
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l.layout, s); err == nil && t.Year() == year {
			if l.day {
				return year, int(t.Month()), t.Day()
			}
			return year, int(t.Month()), 0
		}
	}
	return year, 0, 0
}

// ValidDate says whether the parts make a date: a month needs a year, a day needs a month, and the
// day must exist in that month.
func ValidDate(year, month, day int) bool {
	switch {
	case year < 0 || month < 0 || month > 12 || day < 0:
		return false
	case month == 0:
		return day == 0
	case year == 0:
		return false
	}
	// Day 0 of the next month is the last day of this one.
	return day <= time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
