package whatsnew

import "testing"

func TestForReturnsAuthoredBullets(t *testing.T) {
	n := For("v0.6.4")
	if n == nil {
		t.Fatal("For(v0.6.4) = nil; docs/releases/v0.6.4.md front-matter not found")
	}
	if n.Version != "v0.6.4" {
		t.Errorf("Version = %q, want v0.6.4", n.Version)
	}
	if len(n.Bullets) == 0 || len(n.Bullets) > 5 {
		t.Errorf("len(Bullets) = %d, want 1-5", len(n.Bullets))
	}
	for i, b := range n.Bullets {
		if b == "" {
			t.Errorf("Bullets[%d] is empty", i)
		}
	}
	if n.ChangelogURL == "" {
		t.Error("ChangelogURL is empty")
	}
}

func TestForUnknownVersionReturnsNil(t *testing.T) {
	if n := For("v9.9.9"); n != nil {
		t.Errorf("For(v9.9.9) = %+v, want nil", n)
	}
}

func TestForDevVersionReturnsNil(t *testing.T) {
	// Dev builds report 0.0.0-dev; the modal must no-op silently.
	if n := For("0.0.0-dev"); n != nil {
		t.Errorf("For(0.0.0-dev) = %+v, want nil", n)
	}
	if n := For(""); n != nil {
		t.Errorf("For(\"\") = %+v, want nil", n)
	}
}

func TestParseRequiresFrontMatter(t *testing.T) {
	if n := parse("v1.0.0", []byte("### ✨ Features\n\n- stuff\n")); n != nil {
		t.Errorf("parse without front-matter = %+v, want nil", n)
	}
}

func TestParseToleratesUnclosedOrMalformedFrontMatter(t *testing.T) {
	if n := parse("v1.0.0", []byte("---\nwhatsnew: [unclosed\n")); n != nil {
		t.Errorf("parse malformed = %+v, want nil", n)
	}
	if n := parse("v1.0.0", []byte("---\nno bullets here\n---\nbody\n")); n != nil {
		t.Errorf("parse without whatsnew key = %+v, want nil", n)
	}
}

func TestParseExtractsBullets(t *testing.T) {
	doc := "---\nwhatsnew:\n  - \"📻 Radio on anything\"\n  - \"🍏 Media keys on macOS\"\n---\n\n### ✨ Features\n\n- technical detail\n"
	n := parse("v1.0.0", []byte(doc))
	if n == nil {
		t.Fatal("parse = nil, want notes")
	}
	if len(n.Bullets) != 2 || n.Bullets[0] != "📻 Radio on anything" {
		t.Errorf("Bullets = %#v", n.Bullets)
	}
}
