package whatsnew

import (
	"strings"
	"testing"
	"unicode"

	"aria.fm/docs/releases"
)

// aria.fm-a6ij. v0.7.6 shipped a What's New modal where one bullet had a
// description and three did not, and nothing anywhere noticed.
//
// The shape is invisible from this side. The frontend splits each bullet on
// " — " into a headline and a body (WhatsNew.tsx, splitBullet), and takes the
// leading emoji off the front (splitLeadingEmoji). Neither is written down in
// the YAML: a bullet without the separator is not malformed, it just renders
// as a bare headline beside siblings that have two lines. Package whatsnew
// parses the front-matter and hands the strings through untouched, so every
// existing test here passes on notes that render wrong.
//
// These walk the authored files rather than a fixture, because the defect was
// in an authored file and a fixture would not have contained it.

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

// THE regression. A bullet without a description renders as a bare line
// beside siblings that have two, which reads as missing copy — because it is.
//
// Required rather than merely consistent, which is the stricter of the two and
// the one that matches how these are written: the separator is an ordinary em
// dash, so a bullet gets a description whenever its sentence happens to
// contain one. Three releases drifted that way before anything noticed. If
// every bullet must have one, there is nothing for the punctuation to decide.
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

// The frontend takes a leading emoji off every bullet and renders it in its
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
			// Deliberately loose: the point is to catch a bullet that starts
			// with a WORD, not to police which emoji is allowed.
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
