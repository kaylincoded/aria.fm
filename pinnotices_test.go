package ariafm

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// scripts/pin-librespot-ffi.sh and the crates' notices (aria.fm-i24e.25).
// The license texts of the Rust crates inside the cdylib are made from
// librespot-ffi's Cargo.lock. When a version publishes them beside its libraries
// the pin script pins the file and puts its text in the tree, which is
// where the app's notices are generated from; when it doesn't, there is no
// pin line, and the copy scripts/gen-crate-notices.sh made for that version
// stays. The script runs here on a temp copy of the three
// files it touches and the helper it sources, against a file:// registry: no network, and the real
// pin file is not written. (Here and not in internal/repocheck: lines that
// name the playback library count as provider coupling under internal/.)

// readRepo reads a file of the repository.
func readRepo(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// pinTree is a copy of what the pin script reads and writes, and a registry
// directory serving the five libraries.
func pinTree(t *testing.T) (tree, registry string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a bash script")
	}
	for _, tool := range []string{"bash", "curl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s here", tool)
		}
	}
	tree, registry = filepath.Join(t.TempDir(), "tree"), filepath.Join(t.TempDir(), "registry")
	for _, dir := range []string{filepath.Join(tree, "scripts"), registry} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"scripts/pin-librespot-ffi.sh", "scripts/gitlab-curl.sh", "librespot-ffi.version", "librespot-ffi.sha256"} {
		if err := os.WriteFile(filepath.Join(tree, f), []byte(readRepo(t, f)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, lib := range []string{
		"liblibrespot_ffi-darwin-arm64.dylib", "liblibrespot_ffi-darwin-x86_64.dylib",
		"liblibrespot_ffi-linux-aarch64.so", "liblibrespot_ffi-linux-x86_64.so", "librespot_ffi.dll",
	} {
		if err := os.WriteFile(filepath.Join(registry, lib), []byte("the bytes of "+lib), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tree, registry
}

func runPin(t *testing.T, tree, registry string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "scripts/pin-librespot-ffi.sh")
	cmd.Dir = tree
	// Anonymous: a file:// registry takes no credential, and a test has no
	// business reading the machine's GitLab login to find one.
	cmd.Env = append(os.Environ(), "LIBRESPOT_FFI_BASE_URL=file://"+registry, "ARIA_GITLAB_ANON=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func pinLines(t *testing.T, tree string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tree, "librespot-ffi.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(line, "#") {
			pins[f[1]] = f[0]
		}
	}
	return pins
}

// A version that publishes the crates' notices: pinned with the libraries,
// and its text lands in the tree, byte for byte.
func TestPinTakesTheCratesNoticesWhenPublished(t *testing.T) {
	tree, registry := pinTree(t)
	notices := "librespot-ffi: third-party crates\n\naes 0.8.4 (MIT OR Apache-2.0)\n...\n"
	if err := os.WriteFile(filepath.Join(registry, crateNoticesArtifact), []byte(notices), 0o644); err != nil {
		t.Fatal(err)
	}
	// A copy made here for the same version is in the way: the published
	// one wins.
	local := filepath.Join(tree, crateNotices)
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte(crateNoticesHeading(ffiVersion(t))+"\n\nmade here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runPin(t, tree, registry)
	if err != nil {
		t.Fatalf("pin: %v\n%s", err, out)
	}
	pins := pinLines(t, tree)
	if want := fmt.Sprintf("%x", sha256.Sum256([]byte(notices))); pins[crateNoticesArtifact] != want {
		t.Errorf("the pin for %s is %q, want %s\n%s", crateNoticesArtifact, pins[crateNoticesArtifact], want, out)
	}
	if len(pins) != 6 {
		t.Errorf("%d pins, want the five libraries and the notices: %v", len(pins), pins)
	}
	got, err := os.ReadFile(filepath.Join(tree, crateNotices))
	if err != nil || string(got) != notices {
		t.Errorf("%s = %q, %v", crateNotices, got, err)
	}
	if !strings.Contains(out, "go test . -run TestNoticesAreCurrent -update") {
		t.Errorf("the script does not say to regenerate the app's notices:\n%s", out)
	}
}

// A version that publishes none (every one up to now). The copy in the tree
// was made here, from that version's Cargo.lock: one made for the version
// being pinned is kept as it is, and one left from another version is
// removed, since it would be shipped as this version's.
func TestPinWithNoCratesNoticesPublished(t *testing.T) {
	version := ffiVersion(t)
	for _, tc := range []struct {
		name    string
		heading string
		kept    bool
	}{
		{"made for the pinned version", crateNoticesHeading(version), true},
		{"left from another version", crateNoticesHeading("v0.0.1"), false},
		{"not a list at all", "some other file", false},
	} {
		tree, registry := pinTree(t)
		local := filepath.Join(tree, crateNotices)
		if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			t.Fatal(err)
		}
		body := tc.heading + "\n\naes 0.8.4 (MIT OR Apache-2.0)\n"
		if err := os.WriteFile(local, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runPin(t, tree, registry)
		if err != nil {
			t.Fatalf("%s: pin: %v\n%s", tc.name, err, out)
		}
		pins := pinLines(t, tree)
		if _, ok := pins[crateNoticesArtifact]; ok || len(pins) != 5 {
			t.Errorf("%s: pins = %v, want the five libraries alone", tc.name, pins)
		}
		got, err := os.ReadFile(local)
		switch {
		case tc.kept && (err != nil || string(got) != body):
			t.Errorf("%s: the tracked copy was removed or changed (%v): the notices would lose the crates' licenses\n%s", tc.name, err, out)
		case !tc.kept && err == nil:
			t.Errorf("%s: the copy was left in the tree and would ship as %s's", tc.name, version)
		case !tc.kept && !strings.Contains(out, "scripts/gen-crate-notices.sh"):
			t.Errorf("%s: the script does not say how to make the list:\n%s", tc.name, out)
		}
		if !strings.Contains(out, "publishes no "+crateNoticesArtifact) {
			t.Errorf("%s: the script does not say the version publishes no notices:\n%s", tc.name, out)
		}
	}
}

// Published but empty is an error, not "none": the pin file is left as it
// was.
func TestPinRefusesEmptyCratesNotices(t *testing.T) {
	tree, registry := pinTree(t)
	if err := os.WriteFile(filepath.Join(registry, crateNoticesArtifact), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	before := readRepo(t, "librespot-ffi.sha256")
	out, err := runPin(t, tree, registry)
	if err == nil {
		t.Fatalf("an empty %s was accepted:\n%s", crateNoticesArtifact, out)
	}
	after, _ := os.ReadFile(filepath.Join(tree, "librespot-ffi.sha256"))
	if string(after) != before {
		t.Error("the pin file was rewritten by a run that failed")
	}
}

// The script writes the two names the notices generator reads
// (crateNoticesArtifact, crateNotices in notices_test.go).
func TestPinAndNoticesNameTheSameFiles(t *testing.T) {
	script := readRepo(t, "scripts/pin-librespot-ffi.sh")
	for _, name := range []string{crateNoticesArtifact, crateNotices} {
		if !strings.Contains(script, `"`+name+`"`) {
			t.Errorf("scripts/pin-librespot-ffi.sh does not name %s", name)
		}
	}
}

// The list in the tree is what scripts/gen-crate-notices.sh makes from its
// configuration as both stand now: the script refuses a crate with an
// unknown or unaccepted license and a Cargo.lock that would change, covers
// the five targets a library is published for, and the file's own header
// names the accepted licenses and the cargo-about version it was made with.
// Changing the configuration without making the list again fails here.
func TestCrateNoticesMatchTheirGenerator(t *testing.T) {
	script := readRepo(t, "scripts/gen-crate-notices.sh")
	config := readRepo(t, "scripts/crate-notices/about.toml")
	readRepo(t, "scripts/crate-notices/about.hbs")
	if !strings.Contains(script, "cargo about generate --locked --fail ") {
		t.Error("scripts/gen-crate-notices.sh no longer runs cargo-about with --locked and --fail: a crate with an unknown license would be left out, not refused")
	}
	if !strings.Contains(script, `DEST="`+crateNotices+`"`) {
		t.Errorf("scripts/gen-crate-notices.sh does not write %s", crateNotices)
	}
	for _, target := range []string{
		"x86_64-unknown-linux-gnu", "aarch64-unknown-linux-gnu", "x86_64-pc-windows-gnu",
		"aarch64-apple-darwin", "x86_64-apple-darwin",
	} {
		if !strings.Contains(config, `"`+target+`"`) {
			t.Errorf("scripts/crate-notices/about.toml does not cover %s, a target a library is published for", target)
		}
	}
	for _, key := range []string{"ignore-build-dependencies = true", "ignore-dev-dependencies = true"} {
		if !strings.Contains(config, "\n"+key+"\n") {
			t.Errorf("scripts/crate-notices/about.toml lacks %q", key)
		}
	}

	// accepted = [ … ], in order, comments aside.
	_, list, ok := strings.Cut(config, "\naccepted = [\n")
	if !ok {
		t.Fatal("scripts/crate-notices/about.toml has no accepted list")
	}
	list, _, _ = strings.Cut(list, "\n]\n")
	var accepted []string
	for _, line := range strings.Split(list, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			accepted = append(accepted, strings.Trim(line, `",`))
		}
	}
	// A copy the pinned version published itself was made by that
	// project's pipeline, with its own configuration; TestCrateNoticesAre
	// ThePinnedVersions holds it to its sha256 instead.
	if strings.Contains(readRepo(t, "librespot-ffi.sha256"), "  "+crateNoticesArtifact+"\n") {
		return
	}
	body := readRepo(t, crateNotices)
	if want := "\n" + strings.Join(accepted, ", ") + ".\n"; !strings.Contains(body, want) {
		t.Errorf("%s was not made with the accepted licenses about.toml has now (%s): run scripts/gen-crate-notices.sh", crateNotices, strings.Join(accepted, ", "))
	}
	version := regexp.MustCompile(`(?m)^CARGO_ABOUT_VERSION="([0-9.]+)"$`).FindStringSubmatch(script)
	if version == nil {
		t.Fatal("scripts/gen-crate-notices.sh pins no cargo-about version")
	}
	if want := "\ncargo-about " + version[1] + ".\n"; !strings.Contains(body, want) {
		t.Errorf("%s was not made by cargo-about %s, the version the script pins", crateNotices, version[1])
	}
}
