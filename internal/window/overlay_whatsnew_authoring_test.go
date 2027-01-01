package window

import (
	"io/fs"
	"strings"
	"testing"

	"aria.fm/docs/releases"
	"aria.fm/internal/whatsnew"
)

// e2e/whatsnew-authoring.spec.ts (aria.fm-a6ij): every authored release,
// rendered, shows each bullet as a headline and a description. It reads the
// real release files, since the defects live in authored copy.
func TestEveryAuthoredReleaseRenders(t *testing.T) {
	names, _ := fs.Glob(releases.FS, "v*.md")
	n := 0
	for _, name := range names {
		version := strings.TrimSuffix(name, ".md")
		notes := whatsnew.For(version)
		if notes == nil || len(notes.Bullets) == 0 {
			continue
		}
		n++
		t.Run(version, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 900, false)
			s.b.(*fixture).conn.notes = notes
			s.pendingWhatsNew()
			settle(tt)
			for _, b := range notes.Bullets {
				_, headline, body := splitBullet(b)
				body = sentence(body)
				if headline == "" || body == "" {
					t.Errorf("%q splits into no headline or no description", b)
					continue
				}
				for _, want := range []string{headline, body} {
					if !tt.HasText(want) {
						t.Errorf("%q isn't rendered", want)
					}
				}
			}
		})
	}
	// there are authored releases to check
	if n == 0 {
		t.Fatal("no authored releases: the loop checked nothing")
	}
}
