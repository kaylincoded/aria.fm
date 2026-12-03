package window

import (
	"regexp"
	"strings"
	"testing"
)

// lib/releaseDate.test.ts, case for case (aria.fm-cb0f.8). The failure these
// prevent is an invented date: "1981" rendered as "January 1, 1981"
// (aria.fm-px0i). The 0.8.x app's undefined and null are "" here.

func releaseDateCheck(t *testing.T, date, stated, want string) {
	t.Helper()
	if got := formatReleaseDate(date, stated); got != want {
		t.Errorf("formatReleaseDate(%q, %q) = %q, want %q", date, stated, got, want)
	}
}

// formatReleaseDate: renders the fullest form it was actually given
func TestFormatReleaseDateRendersTheFullestFormGiven(t *testing.T) {
	releaseDateCheck(t, "1981-12-25", "day", "December 25, 1981")
	releaseDateCheck(t, "1981-12", "month", "December 1981")
	releaseDateCheck(t, "1981", "year", "1981")
}

// formatReleaseDate: never invents a month or a day
func TestFormatReleaseDateNeverInventsAMonthOrADay(t *testing.T) {
	if got := formatReleaseDate("1981", "year"); strings.Contains(got, "January") {
		t.Errorf("year-only renders %q", got)
	}
	if got := formatReleaseDate("1981-12", "month"); regexp.MustCompile(`\d{1,2},`).MatchString(got) {
		t.Errorf("month-only renders %q", got)
	}
}

// formatReleaseDate: does not drift a day across the timezone boundary
func TestFormatReleaseDateDoesNotDriftADay(t *testing.T) {
	if got := formatReleaseDate("1981-12-25", "day"); !strings.Contains(got, "25") {
		t.Errorf("formatReleaseDate(1981-12-25) = %q", got)
	}
	releaseDateCheck(t, "2020-01-01", "day", "January 1, 2020")
}

// formatReleaseDate: falls back to counting parts when precision is absent
func TestFormatReleaseDateCountsPartsWithoutPrecision(t *testing.T) {
	releaseDateCheck(t, "1981-12-25", "", "December 25, 1981")
	releaseDateCheck(t, "1981-12", "", "December 1981")
	releaseDateCheck(t, "1981", "", "1981")
}

// formatReleaseDate: believes the string over a precision that claims more than it carries
func TestFormatReleaseDateBelievesTheStringOverPrecision(t *testing.T) {
	releaseDateCheck(t, "1981", "day", "1981")
	releaseDateCheck(t, "1981-12", "day", "December 1981")
}

// formatReleaseDate: renders nothing rather than a guess for junk
func TestFormatReleaseDateRendersNothingForJunk(t *testing.T) {
	for _, v := range []string{"", "not-a-date", "81", "19811225"} {
		releaseDateCheck(t, v, "", "")
	}
	releaseDateCheck(t, "1981-13-01", "day", "1981")
	releaseDateCheck(t, "1981-12-99", "day", "December 1981")
}

// precisionOf: prefers what Spotify said
func TestPrecisionOfPrefersWhatSpotifySaid(t *testing.T) {
	if got := precisionOf("1981-12-25", "year"); got != "year" {
		t.Errorf("precisionOf(1981-12-25, year) = %q", got)
	}
	if got := precisionOf("1981", "day"); got != "day" {
		t.Errorf("precisionOf(1981, day) = %q", got)
	}
}

// precisionOf: infers from the shape when unstated, and rejects nonsense
func TestPrecisionOfInfersFromShapeAndRejectsNonsense(t *testing.T) {
	for date, want := range map[string]string{"1981-12-25": "day", "1981-12": "month", "1981": "year", "nope": "", "": ""} {
		if got := precisionOf(date, ""); got != want {
			t.Errorf("precisionOf(%q) = %q, want %q", date, got, want)
		}
	}
}

// releaseYear: is the year of any shape, or nothing
func TestReleaseYearIsTheYearOfAnyShapeOrNothing(t *testing.T) {
	for date, want := range map[string]string{"1981-12-25": "1981", "1981": "1981", "junk": "", "": ""} {
		if got := releaseYear(date); got != want {
			t.Errorf("releaseYear(%q) = %q, want %q", date, got, want)
		}
	}
}
