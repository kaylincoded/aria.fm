package whatsnew

import (
	"slices"
	"testing"
)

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

// Front matter that isn't YAML costs the announcement, never the launch.
func TestParseToleratesBrokenYAML(t *testing.T) {
	if n := parse("v9.9.9", []byte("---\nwhatsnew: [\"🎚️ Gains\"\n---\nbody\n")); n != nil {
		t.Errorf("broken YAML parsed as %+v; want nil", n)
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

func versions(notes []*Notes) []string {
	var out []string
	for _, n := range notes {
		out = append(out, n.Version)
	}
	return out
}

func TestHistoryIsNewestFirstUpToTheRunningVersion(t *testing.T) {
	// 0.10 is above 0.9: as text it would sort under 0.6.
	got := versions(History("v0.10.0"))
	if len(got) < 3 || !slices.Equal(got[:3], []string{"v0.10.0", "v0.9.1", "v0.9.0"}) {
		t.Errorf("History(v0.10.0) starts %q", got)
	}
	// A candidate is before its release, whose notes may be written already.
	if got := versions(History("v0.10.0-rc1")); got[0] != "v0.9.1" {
		t.Errorf("History(v0.10.0-rc1) starts with %s", got[0])
	}
}

func TestPendingSince(t *testing.T) {
	for _, c := range []struct {
		name, seen, running string
		want                []string
	}{
		{"one update", "v0.12.0", "v0.12.1", []string{"v0.12.1"}},
		{"releases passed over", "v0.9.1", "v0.12.0", []string{"v0.12.0", "v0.11.0", "v0.10.0"}},
		{"nothing known to be seen", "", "v0.12.1", []string{"v0.12.1"}},
		{"from a dev build", "0.0.0-dev", "v0.12.1", []string{"v0.12.1"}},
		{"a release with no notes", "v0.6.4", "v0.6.5", nil},
		{"nothing known, and no notes", "", "v0.6.5", nil},
		{"gone back a version", "v0.12.1", "v0.11.0", nil},
		{"a dev build", "v0.12.1", "0.0.0-dev", nil},
	} {
		got := versions(PendingSince(c.seen, c.running))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q to %q shows %q, want %q", c.name, c.seen, c.running, got, c.want)
		}
	}
}
