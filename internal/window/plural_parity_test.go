package window

import "testing"

// lib/plural.test.ts, case for case (aria.fm-cb0f.8). A count of one takes
// the singular (aria.fm-o27b).
//
// N/A: "renders a broken count rather than throwing mid-render". The count
// is an int here, which cannot be NaN.

func pluralCheck(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("plural = %q, want %q", got, want)
	}
}

// plural: agrees in number at the boundary
func TestPluralAgreesInNumberAtTheBoundary(t *testing.T) {
	pluralCheck(t, plural(1, "track"), "1 track")
	pluralCheck(t, plural(2, "track"), "2 tracks")
}

// plural: treats zero as plural, which is what English does
func TestPluralTreatsZeroAsPlural(t *testing.T) {
	pluralCheck(t, plural(0, "track"), "0 tracks")
}

// plural: groups large counts
func TestPluralGroupsLargeCounts(t *testing.T) {
	pluralCheck(t, plural(1234, "track"), "1,234 tracks")
}

// plural: covers the nouns the app actually counts
func TestPluralCoversTheNounsTheAppCounts(t *testing.T) {
	pluralCheck(t, plural(1, "album"), "1 album")
	pluralCheck(t, plural(1, "artist"), "1 artist")
	pluralCheck(t, plural(1, "playlist"), "1 playlist")
	pluralCheck(t, plural(3, "playlist"), "3 playlists")
}

// plural: takes an explicit plural for anything irregular
func TestPluralTakesAnExplicitPluralForIrregulars(t *testing.T) {
	pluralCheck(t, plural(1, "entry", "entries"), "1 entry")
	pluralCheck(t, plural(2, "entry", "entries"), "2 entries")
}
