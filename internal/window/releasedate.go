package window

import (
	"strings"
	"time"
)

// Spotify's release_date is "1981", "1981-12" or "1981-12-25", and
// release_date_precision says which (aria.fm-px0i). lib/releaseDate.ts,
// which says only as much as it was told and parses by hand, rather than
// letting a date type fill the parts that are not there.

var releaseMonths = [...]string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// precisionOf is how much of the date is usable: Spotify's own precision
// where it states one, otherwise the parts counted.
func precisionOf(date, stated string) string {
	if date == "" {
		return ""
	}
	switch stated {
	case "year", "month", "day":
		return stated
	}
	parts := strings.Split(date, "-")
	// A four-character first part is not a year — "nope" is four
	// characters. Digits, or this reports a precision it cannot read.
	if !isYear(parts[0]) {
		return ""
	}
	switch {
	case len(parts) >= 3:
		return "day"
	case len(parts) == 2:
		return "month"
	}
	return "year"
}

// formatReleaseDate is the fullest honest rendering of a release date:
// "December 25, 1981", "December 1981" or "1981". It returns "" rather
// than a partial guess for a shape it does not recognize.
func formatReleaseDate(date, stated string) string {
	precision := precisionOf(date, stated)
	if date == "" || precision == "" {
		return ""
	}
	parts := strings.Split(date, "-")
	y := parts[0]
	if !isYear(y) {
		return ""
	}
	if precision == "year" || len(parts) < 2 {
		return y
	}
	// A precision claiming more than the string carries is the response
	// disagreeing with itself. Fall back to what is actually there.
	mi := atoiOr(parts[1], 0) - 1
	if mi < 0 || mi >= len(releaseMonths) {
		return y
	}
	month := releaseMonths[mi]
	if precision == "month" || len(parts) < 3 {
		return month + " " + y
	}
	d := atoiOr(parts[2], 0)
	if d < 1 || d > 31 {
		return month + " " + y
	}
	return month + " " + itoa(d) + ", " + y
}

// releaseNote is what the day a release came out has to do with today:
// "Released this week" within seven days of it, "4 years ago today" on its
// birthday, and nothing on any other day (aria.fm-0hrx.16). Today is now's
// own calendar day, in now's zone; a release date is a day with no zone.
//
// It speaks only of a date given to the day. January 1 has no birthday:
// a release known only by its year is commonly filed under that day and
// called exact, and the line would be wrong for most of what it named.
func releaseNote(date, stated string, now time.Time) string {
	parts := strings.Split(date, "-")
	if precisionOf(date, stated) != "day" || len(parts) != 3 || !isYear(parts[0]) {
		return ""
	}
	y, m, d := atoiOr(parts[0], 0), atoiOr(parts[1], 0), atoiOr(parts[2], 0)
	released := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	// A day the calendar does not have comes back as another one.
	if y < 1 || released.Year() != y || int(released.Month()) != m || released.Day() != d {
		return ""
	}
	ty, tm, td := now.Date()
	days := int(time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC).Sub(released) / (24 * time.Hour))
	switch {
	case days < 0:
		return ""
	case days < 7:
		return "Released this week"
	case int(tm) == m && td == d && (m != 1 || d != 1):
		return plural(ty-y, "year") + " ago today"
	}
	return ""
}

func isYear(s string) bool {
	if len(s) != 4 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func atoiOr(s string, fallback int) int {
	n := 0
	if s == "" {
		return fallback
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return fallback
		}
		n = n*10 + int(r-'0')
	}
	return n
}
