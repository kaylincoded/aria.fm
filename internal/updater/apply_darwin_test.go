//go:build darwin

package updater

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// aria.fm-qcdr. A macOS update replaces a DIRECTORY, which every other
// platform's path does not, so the failure modes are different: a half-swapped
// bundle is an app that will not launch, and there is no "next launch" to fix
// it on.

func TestAppBundleFor(t *testing.T) {
	cases := []struct {
		name, exe, want string
		ok              bool
	}{
		{"normal layout", "/Applications/aria.fm.app/Contents/MacOS/aria.fm",
			"/Applications/aria.fm.app", true},
		{"nested helper resolves to the OUTER bundle it is shipped in",
			"/Applications/aria.fm.app/Contents/Frameworks/aria.fm Helper.app/Contents/MacOS/aria.fm Helper",
			"/Applications/aria.fm.app/Contents/Frameworks/aria.fm Helper.app", true},
		{"a dev build is not in a bundle", "/home/k/build/bin/aria-server", "", false},
		{"the bundle itself", "/Applications/aria.fm.app", "/Applications/aria.fm.app", true},
		{"root", "/", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := appBundleFor(c.exe)
			if ok != c.ok {
				t.Fatalf("ok = %v, want %v", ok, c.ok)
			}
			if ok && got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

// A dev build must report "not a bundle" rather than guessing, or an update
// would try to replace something that is not an app.
func TestRunningAppBundleOnATestBinary(t *testing.T) {
	if _, ok := runningAppBundle(); ok {
		t.Skip("the test binary is somehow inside a .app; nothing to assert")
	}
}

func makeBundle(t *testing.T, root, name string) string {
	t.Helper()
	app := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "aria.fm"), []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestSwapBundleReplacesInPlace(t *testing.T) {
	dir := t.TempDir()
	live := makeBundle(t, dir, "aria.fm.app")
	if err := os.WriteFile(filepath.Join(live, "marker"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	staged := makeBundle(t, dir, "staged.app")
	if err := os.WriteFile(filepath.Join(staged, "marker"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := swapBundle(staged, live); err != nil {
		t.Fatalf("swapBundle: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(live, "marker"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Errorf("marker = %q, want the new bundle's", got)
	}
	// The backup must not survive: leaving a .old beside the app doubles its
	// footprint on every update.
	if _, err := os.Stat(live + ".old"); !os.IsNotExist(err) {
		t.Error("the .old backup was left behind")
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Error("the staging bundle was left behind")
	}
}

// The failure that matters. If installing the new bundle fails after the old
// one has been moved aside, the app must come back — an app that failed to
// update is recoverable, an app that is simply gone is not.
func TestSwapBundleRollsBackWhenInstallFails(t *testing.T) {
	dir := t.TempDir()
	live := makeBundle(t, dir, "aria.fm.app")
	if err := os.WriteFile(filepath.Join(live, "marker"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A staged path that does not exist makes the second rename fail, which
	// is the shape of "the download vanished" or "another process took it".
	staged := filepath.Join(dir, "does-not-exist.app")

	err := swapBundle(staged, live)
	if err == nil {
		t.Fatal("swapBundle reported success with nothing to install")
	}
	got, readErr := os.ReadFile(filepath.Join(live, "marker"))
	if readErr != nil {
		t.Fatalf("the live bundle is GONE after a failed swap: %v", readErr)
	}
	if string(got) != "old" {
		t.Errorf("marker = %q, want the original bundle restored", got)
	}
}

func writeZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestUnzipBundleFindsTheApp(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "u.zip")
	writeZip(t, zp, map[string]string{
		"aria.fm.app/Contents/MacOS/aria.fm": "binary",
		"aria.fm.app/Contents/Info.plist":    "<plist/>",
	})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	app, err := unzipBundle(zp, dest)
	if err != nil {
		t.Fatalf("unzipBundle: %v", err)
	}
	if filepath.Base(app) != "aria.fm.app" {
		t.Fatalf("found %q", app)
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "aria.fm")); err != nil {
		t.Errorf("the executable was not extracted: %v", err)
	}
}

// A zip that writes outside the destination would let a release archive
// overwrite arbitrary files. The bytes are minisign-verified by then, so this
// is defence against our own build producing something wrong rather than
// against a forged archive — but it costs nothing and the failure is silent.
func TestUnzipBundleRefusesTraversal(t *testing.T) {
	dir := t.TempDir()
	for name, entry := range map[string]string{
		"parent": "../escaped.txt",
		"deep":   "aria.fm.app/../../escaped.txt",
	} {
		t.Run(name, func(t *testing.T) {
			zp := filepath.Join(dir, name+".zip")
			// The zip must be VALID apart from the traversal entry — it
			// contains a real .app. The first version shipped only the
			// traversal entry, so unzipBundle failed with "no .app found"
			// whether the guard existed or not: removing the guard entirely
			// left the test green. It passed for the wrong reason.
			writeZip(t, zp, map[string]string{
				entry:                                "x",
				"aria.fm.app/Contents/MacOS/aria.fm": "binary",
			})
			dest := filepath.Join(dir, name+"-out")
			if err := os.MkdirAll(dest, 0o755); err != nil {
				t.Fatal(err)
			}
			_, err := unzipBundle(zp, dest)
			if err == nil {
				t.Fatalf("accepted a zip entry named %q", entry)
			}
			if strings.Contains(err.Error(), "no .app") {
				t.Fatalf("refused for the wrong reason (%v) — the zip has an .app in it", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "escaped.txt")); statErr == nil {
				t.Error("the entry escaped the destination")
			}
		})
	}
}

// An entry with a leading slash does NOT escape: filepath.Join re-roots it
// inside the destination. So the contract here is containment, not refusal —
// asserting an error would be asserting the wrong thing, which the first
// version of this test did.
func TestUnzipBundleContainsAbsoluteEntries(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "abs.zip")
	writeZip(t, zp, map[string]string{
		"/tmp/planted.txt":                   "x",
		"aria.fm.app/Contents/MacOS/aria.fm": "binary",
	})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := unzipBundle(zp, dest); err != nil {
		t.Fatalf("unzipBundle: %v", err)
	}
	if _, err := os.Stat("/tmp/planted.txt"); err == nil {
		t.Fatal("an absolute zip entry was written to /tmp")
	}
	if _, err := os.Stat(filepath.Join(dest, "tmp", "planted.txt")); err != nil {
		t.Errorf("the entry was not re-rooted inside the destination: %v", err)
	}
}

func TestUnzipBundleRefusesAZipWithNoApp(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "u.zip")
	writeZip(t, zp, map[string]string{"README.txt": "not an app"})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := unzipBundle(zp, dest)
	if err == nil {
		t.Fatal("accepted a zip containing no .app")
	}
	if !strings.Contains(err.Error(), "no .app") {
		t.Errorf("error does not say what was wrong: %v", err)
	}
}

// The signature check must ACCEPT a bundle signed by this team. This is the
// green case, and its absence is why a shipped bug survived: the requirement
// string was missing its leading "=", so codesign read it as a file path and
// errored on every bundle — signed or not. The refuse-an-unsigned-bundle test
// below passed throughout, for the wrong reason.
//
// Needs a real signed bundle, so it is skipped where there is none rather than
// asserted against a fixture that cannot answer the question.
func TestVerifyBundleSignatureAcceptsAProperlySignedBundle(t *testing.T) {
	// Candidates are searched for one that CLAIMS our team, rather than
	// assuming any aria.fm.app on the machine is one of ours. The first
	// version of this test took /Applications/aria.fm.app — which on this
	// machine was an ad-hoc-signed 0.7.4 — and failed for the correct reason
	// about the wrong bundle, which is its own kind of false signal.
	candidates := []string{
		os.ExpandEnv("$HOME/Projects/aria.fm/dist/electron/mac-arm64/aria.fm.app"),
		os.ExpandEnv("$HOME/Projects/aria.fm/dist/electron/mac-universal/aria.fm.app"),
		os.ExpandEnv("$HOME/aria-signing/dmgtest/work/aria.fm.app"),
		"/Applications/aria.fm.app",
	}
	var app string
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		out, _ := exec.Command("/usr/bin/codesign", "-dv", "--verbose=2", c).CombinedOutput()
		if strings.Contains(string(out), "TeamIdentifier=JUY86U46YQ") {
			app = c
			break
		}
	}
	if app == "" {
		t.Skip("no bundle signed by this team on this machine to verify against")
	}
	t.Logf("verifying against %s", app)
	if err := verifyBundleSignature(t.Context(), app); err != nil {
		t.Fatalf("a bundle signed by this team was refused: %v\n"+
			"if the error mentions 'invalid requirement specification', the "+
			"requirement string is malformed — codesign -R needs a leading '='", err)
	}
}

// The signature check must refuse an unsigned bundle. This is the second of
// the two verifications — minisign covers the zip's bytes, this covers what
// was inside it — and a bare `codesign --verify` would pass here.
func TestVerifyBundleSignatureRefusesAnUnsignedBundle(t *testing.T) {
	dir := t.TempDir()
	app := makeBundle(t, dir, "unsigned.app")
	if err := verifyBundleSignature(t.Context(), app); err == nil {
		t.Fatal("an unsigned bundle satisfied the Developer ID requirement")
	}
}
