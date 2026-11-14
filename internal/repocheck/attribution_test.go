package repocheck

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Attribution is Cmdly's, in the app and in every package. The AUR recipes'
// maintainer line and the RPM changelog named a person, and
// scripts/publish-copr.sh wrote that name into each new changelog entry
// (aria.fm-i24e.22). The lines carry no address: the repository has none
// for Cmdly, and the deb's maintainer field (mygo.json) is the bare name
// too.
const maintainer = "Cmdly"

func TestPackagesAreMaintainedByCmdly(t *testing.T) {
	// AUR: the comment lines makepkg ignores and the AUR's readers go by.
	credit := regexp.MustCompile(`(?m)^#\s*(Maintainer|Contributor|Packager):\s*(.*)$`)
	for _, rel := range []string{"packaging/aur/PKGBUILD", "packaging/aur-beta/PKGBUILD"} {
		lines := credit.FindAllStringSubmatch(read(t, rel), -1)
		if len(lines) == 0 {
			t.Errorf("%s has no Maintainer line", rel)
		}
		for _, m := range lines {
			if m[2] != maintainer {
				t.Errorf("%s: %s is %q, want %q", rel, m[1], m[2], maintainer)
			}
		}
	}

	// RPM: each %changelog entry opens "* <date> <who> - <version>-<release>".
	spec := read(t, "packaging/rpm/aria-fm.spec")
	_, changelog, ok := strings.Cut(spec, "\n%changelog\n")
	if !ok {
		t.Fatal("packaging/rpm/aria-fm.spec has no changelog section")
	}
	entry := regexp.MustCompile(`^\* \w{3} \w{3} +\d{1,2} \d{4} (.+) - \S+-\d+$`)
	entries := 0
	for _, line := range strings.Split(changelog, "\n") {
		if !strings.HasPrefix(line, "*") {
			continue
		}
		entries++
		if m := entry.FindStringSubmatch(line); m == nil {
			t.Errorf("the spec's changelog entry %q is not \"* <date> <who> - <version>-<release>\"", line)
		} else if m[1] != maintainer {
			t.Errorf("the spec's changelog entry %q is signed %q, want %q", line, m[1], maintainer)
		}
	}
	if entries == 0 {
		t.Error("the spec's changelog has no entries")
	}
	// And the next one, which publish-copr.sh writes.
	if want := `entry = f"* {long} ` + maintainer + ` - {ver}-1\n`; !strings.Contains(read(t, "scripts/publish-copr.sh"), want) {
		t.Errorf("scripts/publish-copr.sh does not sign the changelog entry it adds as %q (looked for %s)", maintainer, want)
	}

	// deb, the Windows installer and the macOS bundle: mygo build's fields.
	var mygo struct {
		Copyright string
		Publisher string
		Linux     struct{ Maintainer string }
	}
	if err := json.Unmarshal([]byte(read(t, "mygo.json")), &mygo); err != nil {
		t.Fatal(err)
	}
	if mygo.Publisher != maintainer || mygo.Linux.Maintainer != maintainer || !strings.HasPrefix(mygo.Copyright, maintainer) {
		t.Errorf("mygo.json: publisher %q, linux.maintainer %q, copyright %q, want %q in each",
			mygo.Publisher, mygo.Linux.Maintainer, mygo.Copyright, maintainer)
	}
}
