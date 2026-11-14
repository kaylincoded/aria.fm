package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Release notes written ahead of their tag (aria.fm-i24e.25). The fix run
// drafted the first native release's notes as docs/releases/v0.9.0.md,
// named the AppImage assets with that number inside them, and pointed
// docs/RELEASING.md at the file by name. The number is the release
// manager's to choose, and everything that reads the notes looks for the
// exact tag: with another tag the draft would be passed over silently, and
// once renamed it would still tell people to download a file that does not
// exist.
//
// A file's name has to be some tag, so the name stays a working title. What
// is held here is that nothing else repeats it: the rename is then the
// whole change.

var releaseVersion = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

func versionOf(t *testing.T, v string) [3]int {
	t.Helper()
	m := releaseVersion.FindStringSubmatch(v)
	if m == nil {
		t.Fatalf("%q is not a release version", v)
	}
	var out [3]int
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

func newer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// pendingNotes are the notes of releases that have not shipped: versions
// above the one README.md calls the current release.
func pendingNotes(t *testing.T) []string {
	t.Helper()
	current := regexp.MustCompile(`\*\*(v\d+\.\d+\.\d+) is the current release`).FindStringSubmatch(read(t, "README.md"))
	if current == nil {
		t.Fatal("README.md no longer says which version is the current release; this check reads it from there")
	}
	entries, err := os.ReadDir(filepath.Join(root, "docs/releases"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		v := strings.TrimSuffix(e.Name(), ".md")
		if releaseVersion.MatchString(v) && newer(versionOf(t, v), versionOf(t, current[1])) {
			out = append(out, v)
		}
	}
	return out
}

func TestPendingReleaseNotesDoNotStateTheirVersion(t *testing.T) {
	for _, v := range pendingNotes(t) {
		file := "docs/releases/" + v + ".md"
		bare := strings.TrimPrefix(v, "v")
		for i, line := range strings.Split(read(t, file), "\n") {
			if strings.Contains(line, bare) {
				t.Errorf("%s:%d states its own version, which is not chosen until the tag is: %s", file, i+1, strings.TrimSpace(line))
			}
		}
		// The release guide may use the number in an example ("e.g."), and
		// may not send a reader to the draft by its name.
		for i, line := range strings.Split(read(t, "docs/RELEASING.md"), "\n") {
			if strings.Contains(line, file) && !strings.Contains(line, "e.g.") {
				t.Errorf("docs/RELEASING.md:%d points at %s by name: %s", i+1, file, strings.TrimSpace(line))
			}
		}
	}
}
