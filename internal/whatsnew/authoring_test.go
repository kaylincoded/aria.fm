package whatsnew

import (
	"strings"
	"testing"
	"unicode"

	"aria.fm/docs/releases"
)

// aria.fm-a6ij. The UI splits each bullet on " — " into a headline and
// a body (splitBullet in cmd/aria.fm/whatsnew.go) and takes the leading emoji off the
// front (splitLeadingEmoji). The YAML doesn't encode that shape, so these
// walk the authored files and enforce it.

const sep = " — "

// authored returns every real release's bullets. README.md is documentation,
// not a release, and a version with no front-matter yields nil by design.
func authored(t *testing.T) map[string][]string {
	t.Helper()
	entries, err := releases.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".md") {
			continue
		}
		version := strings.TrimSuffix(name, ".md")
		if n := For(version); n != nil && len(n.Bullets) > 0 {
			out[version] = n.Bullets
		}
	}
	if len(out) == 0 {
		t.Fatal("no authored release notes found — this test would pass vacuously")
	}
	return out
}

// Every bullet needs a description, not just consistency between siblings:
// the separator is an ordinary em dash, so requiring it leaves nothing for
// incidental punctuation to decide.
func TestEveryBulletHasADescription(t *testing.T) {
	for version, bullets := range authored(t) {
		var missing []string
		for _, b := range bullets {
			if !strings.Contains(b, sep) {
				missing = append(missing, b)
			}
		}
		if len(missing) > 0 {
			t.Errorf("%s: %d of %d bullet(s) have no %q description, so the modal "+
				"renders them as bare lines beside the ones that do.\n  missing: %q",
				version, len(missing), len(bullets), sep, missing)
		}
	}
}

// The UI takes a leading emoji off every bullet and renders it in its
// own column. A bullet without one leaves a hole in that column, and the
// first word moves into it.
func TestEveryBulletLeadsWithAnEmoji(t *testing.T) {
	for version, bullets := range authored(t) {
		for _, b := range bullets {
			r := []rune(b)
			if len(r) == 0 {
				t.Errorf("%s: empty bullet", version)
				continue
			}
			// Letters, digits and ASCII punctuation are text, not an emoji.
			// Loose on purpose: it catches a bullet that starts with a word.
			if unicode.IsLetter(r[0]) || unicode.IsDigit(r[0]) || r[0] < 128 {
				t.Errorf("%s: bullet does not lead with an emoji, so the icon column "+
					"is empty for it: %q", version, b)
			}
		}
	}
}

// Both halves of a split have to be non-empty. "🔊 Title — " renders a
// headline and then an empty line under it, which looks like a truncation.
func TestSplitBulletsHaveBothHalves(t *testing.T) {
	for version, bullets := range authored(t) {
		for _, b := range bullets {
			i := strings.Index(b, sep)
			if i < 0 {
				continue
			}
			head := strings.TrimSpace(b[:i])
			body := strings.TrimSpace(b[i+len(sep):])
			// The headline still carries its emoji at this point, so a
			// headline of "🔊" alone is one rune of text and no words.
			if body == "" {
				t.Errorf("%s: bullet has a separator and nothing after it: %q", version, b)
			}
			if head == "" || len([]rune(head)) < 2 {
				t.Errorf("%s: bullet has a separator and nothing before it: %q", version, b)
			}
		}
	}
}

// A second separator means the split lands in a place the author did not
// choose — splitBullet takes the FIRST one, so the rest of the line becomes
// body text with a stray dash in it.
func TestBulletsHaveAtMostOneSeparator(t *testing.T) {
	for version, bullets := range authored(t) {
		for _, b := range bullets {
			if strings.Count(b, sep) > 1 {
				t.Errorf("%s: bullet has %d %q separators; the split takes the first "+
					"and the rest becomes body text: %q",
					version, strings.Count(b, sep), sep, b)
			}
		}
	}
}

// The list of releases shows each one's day (aria.fm-obkg), and a later
// version is never an earlier day.
func TestEveryReleaseHasItsDay(t *testing.T) {
	rels := History("0.0.0-dev")
	if len(rels) != len(authored(t)) {
		t.Errorf("the history has %d releases of %d authored", len(rels), len(authored(t)))
	}
	for i, n := range rels {
		if n.Date.IsZero() {
			t.Errorf("%s: no `date: YYYY-MM-DD` in its front-matter", n.Version)
		}
		if i > 0 && n.Date.After(rels[i-1].Date) {
			t.Errorf("%s is dated %s, after %s on %s", n.Version, n.Date.Format("2006-01-02"),
				rels[i-1].Version, rels[i-1].Date.Format("2006-01-02"))
		}
	}
}
