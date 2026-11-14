package repocheck

import (
	"strings"
	"testing"
)

// noticesFile is the generated notices, where scripts/package-native.sh
// takes them from (notices.go at the root embeds the same file).
const noticesFile = "THIRD-PARTY-NOTICES.txt"

// Every package ships the app's license and the third-party notices as
// files (aria.fm-i24e.19.52). The packages carried no notices at all, and
// the deb not even LICENSE. This reads the recipes; what the built
// artifacts hold was checked by building them (the commit says how).
func TestEveryPackageShipsTheLicenseFiles(t *testing.T) {
	if !exists(noticesFile) {
		t.Fatalf("%s does not exist", noticesFile)
	}
	script := read(t, "scripts/package-native.sh")
	if !strings.Contains(script, "\nNOTICES="+noticesFile+"\n") {
		t.Fatalf("scripts/package-native.sh does not take the notices from %s", noticesFile)
	}

	// mygo ships resources/ with the app on every platform, which is how
	// the deb, the Windows installer and the macOS bundle get the files:
	// both have to be staged before the first build.
	build := strings.Index(script, "\n  mygo build ")
	if build < 0 {
		t.Fatal("scripts/package-native.sh no longer runs mygo build; this check needs rewriting")
	}
	for _, stage := range []string{
		`install -m644 LICENSE resources/LICENSE`,
		`install -m644 "$NOTICES" "resources/$NOTICES_NAME"`,
	} {
		at := strings.Index(script, "\n"+stage+"\n")
		switch {
		case at < 0:
			t.Errorf("package-native.sh does not run `%s`", stage)
		case at > build:
			t.Errorf("package-native.sh runs `%s` after the first mygo build", stage)
		}
	}
	// The staged copies are untracked build inputs and leave with the run.
	if !strings.Contains(script, `rm -f resources/LICENSE "resources/$NOTICES_NAME"`) {
		t.Errorf("package-native.sh's cleanup leaves the staged license files in resources/")
	}
	// The two artifacts the script assembles itself.
	for _, dest := range []string{`"$STAGE/"`, `"$APPDIR/"`} {
		ok := false
		for _, line := range strings.Split(script, "\n") {
			if strings.Contains(line, "install -m644") && strings.HasSuffix(strings.TrimSpace(line), dest) &&
				strings.Contains(line, " LICENSE ") && strings.Contains(line, ` "$NOTICES" `) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("package-native.sh does not install LICENSE and the notices into %s", dest)
		}
	}

	// The packages built from the tarball install the notices where their
	// format keeps licenses.
	for file, want := range map[string]string{
		"packaging/aur/PKGBUILD":               `install -Dm644 THIRD-PARTY-NOTICES.txt "${pkgdir}/usr/share/licenses/${pkgname}/THIRD-PARTY-NOTICES.txt"`,
		"packaging/aur-beta/PKGBUILD":          `install -Dm644 THIRD-PARTY-NOTICES.txt "${pkgdir}/usr/share/licenses/${pkgname}/THIRD-PARTY-NOTICES.txt"`,
		"packaging/rpm/aria-fm.spec":           "\n%license THIRD-PARTY-NOTICES.txt\n",
		"packaging/flatpak/fm.aria.Client.yml": "install -Dm644 aria-app/THIRD-PARTY-NOTICES.txt /app/share/licenses/fm.aria.Client/THIRD-PARTY-NOTICES.txt",
	} {
		if !strings.Contains(read(t, file), want) {
			t.Errorf("%s does not install the third-party notices", file)
		}
	}
}
