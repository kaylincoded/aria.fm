package repocheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Debian package's maintainer script, packaging/deb/postinst
// (aria.fm-i24e.25). The 0.8.x packages registered /usr/bin/aria-shell as an
// alternative and their postrm names the wrong path, so an upgrade left the
// link dangling with its record; MyGo's package has no scripts, so nothing
// cleared it. These tests run the real script on a temp root, through
// dpkg's own DPKG_ROOT, with a stand-in update-alternatives that records
// how it was called: nothing under the real /usr, /etc or /var is touched.

const debPostinst = "packaging/deb/postinst"

// debRoot is a temp filesystem root and a PATH holding only what the script
// may call.
type debRoot struct {
	t    *testing.T
	root string
	bin  string
	log  string
}

func newDebRoot(t *testing.T, withAlternatives bool) *debRoot {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a POSIX shell script")
	}
	d := &debRoot{t: t, root: filepath.Join(t.TempDir(), "root"), bin: filepath.Join(t.TempDir(), "bin")}
	d.log = filepath.Join(d.bin, "update-alternatives.log")
	for _, dir := range []string{"usr/bin", "etc/alternatives", "var/lib/dpkg/alternatives", "opt"} {
		if err := os.MkdirAll(filepath.Join(d.root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(d.bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"readlink", "rm"} {
		real, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("no %s here", tool)
		}
		if err := os.Symlink(real, filepath.Join(d.bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	if withAlternatives {
		// What the real one does for `--remove <name> <path>` when that
		// path is the group's last alternative: both links and the record
		// go. Anything else it is asked is recorded and refused.
		fake := `#!/bin/sh
echo "$*" >> "` + d.log + `"
if [ "$1" = --remove ] && [ "$2" = aria-shell ] && [ "$3" = /opt/aria.fm/aria-shell ]; then
    rm -f "$DPKG_ROOT/usr/bin/aria-shell" "$DPKG_ROOT/etc/alternatives/aria-shell" "$DPKG_ROOT/var/lib/dpkg/alternatives/aria-shell"
    exit 0
fi
exit 2
`
		if err := os.WriteFile(filepath.Join(d.bin, "update-alternatives"), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func (d *debRoot) link(target, at string) {
	d.t.Helper()
	if err := os.Symlink(target, filepath.Join(d.root, at)); err != nil {
		d.t.Fatal(err)
	}
}

func (d *debRoot) file(at, body string) {
	d.t.Helper()
	p := filepath.Join(d.root, at)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		d.t.Fatal(err)
	}
}

// electronLeftover lays down what an upgrade from a 0.8.x package leaves:
// the two links and the record, and no /opt/aria.fm.
func (d *debRoot) electronLeftover() {
	d.link("/etc/alternatives/aria-shell", "usr/bin/aria-shell")
	d.link("/opt/aria.fm/aria-shell", "etc/alternatives/aria-shell")
	d.file("var/lib/dpkg/alternatives/aria-shell", "auto\n/usr/bin/aria-shell\n\n/opt/aria.fm/aria-shell\n100\n\n")
}

// run runs the script as dpkg does, under each POSIX shell found: Debian's
// /bin/sh is dash, and a bashism would pass under bash alone.
func (d *debRoot) run(sh string, args ...string) {
	d.t.Helper()
	cmd := exec.Command(sh, append([]string{filepath.Join(root, debPostinst)}, args...)...)
	cmd.Env = []string{"PATH=" + d.bin, "DPKG_ROOT=" + d.root}
	if out, err := cmd.CombinedOutput(); err != nil {
		d.t.Fatalf("%s postinst %s: %v\n%s", sh, strings.Join(args, " "), err, out)
	}
}

func (d *debRoot) there(at string) bool {
	_, err := os.Lstat(filepath.Join(d.root, at))
	return err == nil
}

func (d *debRoot) calls() string {
	b, _ := os.ReadFile(d.log)
	return string(b)
}

// shells are the POSIX shells to run the script under.
func shells(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, sh := range []string{"sh", "dash", "busybox"} {
		if p, err := exec.LookPath(sh); err == nil {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		t.Skip("no POSIX shell here")
	}
	return out
}

func eachShell(t *testing.T, fn func(t *testing.T, run func(d *debRoot, args ...string))) {
	for _, sh := range shells(t) {
		t.Run(filepath.Base(sh), func(t *testing.T) {
			fn(t, func(d *debRoot, args ...string) {
				if filepath.Base(sh) == "busybox" {
					d.t.Helper()
					cmd := exec.Command(sh, append([]string{"sh", filepath.Join(root, debPostinst)}, args...)...)
					cmd.Env = []string{"PATH=" + d.bin, "DPKG_ROOT=" + d.root}
					if out, err := cmd.CombinedOutput(); err != nil {
						d.t.Fatalf("busybox sh postinst: %v\n%s", err, out)
					}
					return
				}
				d.run(sh, args...)
			})
		})
	}
}

// Upgrading from a 0.8.x package: the dangling command and its record go,
// through update-alternatives, by the path the old package registered.
func TestDebPostinstClearsTheElectronAlternative(t *testing.T) {
	eachShell(t, func(t *testing.T, run func(d *debRoot, args ...string)) {
		d := newDebRoot(t, true)
		d.electronLeftover()
		d.link("../../opt/aria-fm/aria-fm", "usr/bin/aria-fm")
		run(d, "configure", "0.8.2")
		if got, want := d.calls(), "--remove aria-shell /opt/aria.fm/aria-shell\n"; got != want {
			t.Errorf("update-alternatives was called with %q, want %q", got, want)
		}
		for _, gone := range []string{"usr/bin/aria-shell", "etc/alternatives/aria-shell", "var/lib/dpkg/alternatives/aria-shell"} {
			if d.there(gone) {
				t.Errorf("/%s is still there after the upgrade", gone)
			}
		}
		if !d.there("usr/bin/aria-fm") {
			t.Error("the package's own /usr/bin/aria-fm was removed")
		}
	})
}

// Where update-alternatives is missing the old package made a plain link,
// and a record removed by hand leaves the links: both go by themselves.
func TestDebPostinstClearsALinkWithNoRecord(t *testing.T) {
	eachShell(t, func(t *testing.T, run func(d *debRoot, args ...string)) {
		d := newDebRoot(t, false)
		d.link("/opt/aria.fm/aria-shell", "usr/bin/aria-shell")
		run(d, "configure", "0.8.2")
		if d.there("usr/bin/aria-shell") {
			t.Error("the plain dangling /usr/bin/aria-shell is still there")
		}

		d = newDebRoot(t, true)
		d.link("/etc/alternatives/aria-shell", "usr/bin/aria-shell")
		d.link("/opt/aria.fm/aria-shell", "etc/alternatives/aria-shell")
		run(d, "configure", "0.8.2")
		if d.calls() != "" {
			t.Errorf("update-alternatives was asked about a group it has no record of: %q", d.calls())
		}
		if d.there("usr/bin/aria-shell") || d.there("etc/alternatives/aria-shell") {
			t.Error("the dangling links with no record are still there")
		}
	})
}

// It removes that leftover and nothing else: not on a fresh install, not a
// command of that name that is someone else's, not while the old program
// is still there, and not for any step but configure.
func TestDebPostinstLeavesEverythingElse(t *testing.T) {
	eachShell(t, func(t *testing.T, run func(d *debRoot, args ...string)) {
		// A fresh install: nothing to do, nothing asked.
		d := newDebRoot(t, true)
		run(d, "configure", "")
		if d.calls() != "" {
			t.Errorf("a fresh install called update-alternatives: %q", d.calls())
		}

		// The user's own aria-shell: a real file, and a link to elsewhere.
		d = newDebRoot(t, true)
		d.file("usr/bin/aria-shell", "#!/bin/sh\necho mine\n")
		run(d, "configure", "0.8.2")
		if !d.there("usr/bin/aria-shell") {
			t.Error("a regular file at /usr/bin/aria-shell was removed")
		}
		d = newDebRoot(t, true)
		d.link("/usr/local/bin/somewhere-else", "usr/bin/aria-shell")
		run(d, "configure", "0.8.2")
		if !d.there("usr/bin/aria-shell") {
			t.Error("a link at /usr/bin/aria-shell that the old package did not make was removed")
		}

		// An aria-shell alternative that now names another program.
		d = newDebRoot(t, true)
		d.link("/etc/alternatives/aria-shell", "usr/bin/aria-shell")
		d.link("/usr/lib/other/aria-shell", "etc/alternatives/aria-shell")
		run(d, "configure", "0.8.2")
		if !d.there("usr/bin/aria-shell") || !d.there("etc/alternatives/aria-shell") {
			t.Error("an aria-shell alternative pointing at another program was removed")
		}

		// The old program is still installed (the upgrade did not replace
		// it after all): its command stays.
		d = newDebRoot(t, true)
		d.electronLeftover()
		d.file("opt/aria.fm/aria-shell", "the Electron app")
		run(d, "configure", "0.8.2")
		if d.calls() != "" || !d.there("usr/bin/aria-shell") || !d.there("var/lib/dpkg/alternatives/aria-shell") {
			t.Errorf("the alternative was removed with /opt/aria.fm/aria-shell still there (calls %q)", d.calls())
		}

		// dpkg's other calls of a postinst.
		for _, step := range []string{"abort-upgrade", "abort-remove", "abort-deconfigure", "triggered"} {
			d = newDebRoot(t, true)
			d.electronLeftover()
			run(d, step, "0.9.0")
			if d.calls() != "" || !d.there("usr/bin/aria-shell") {
				t.Errorf("postinst %s removed the alternative (calls %q)", step, d.calls())
			}
		}
	})
}

// The script reaches the package: package-native.sh finishes the deb MyGo
// wrote with it, and gives the deb's desktop entry the keys of the entry
// the tarball ships, after those keys are added and before anything reads
// the package.
func TestTheDebIsFinishedWithItsScriptAndKeys(t *testing.T) {
	info, err := os.Stat(filepath.Join(root, debPostinst))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("%s is not executable", debPostinst)
	}
	if body := read(t, debPostinst); !strings.HasPrefix(body, "#!/bin/sh\n") || !strings.Contains(body, "\nset -e\n") {
		t.Errorf("%s does not start with #!/bin/sh and set -e", debPostinst)
	}

	script := read(t, "scripts/package-native.sh")
	finish := strings.Index(script, "\n  go run ./cmd/finish-deb -deb \"dist/aria-fm_${BARE}_${GOARCH}.deb\" \\\n")
	if finish < 0 {
		t.Fatal("scripts/package-native.sh does not run cmd/finish-deb on the deb it puts in dist/")
	}
	call, _, _ := strings.Cut(script[finish+1:], "\n\n")
	for _, arg := range []string{"-script " + debPostinst, `-keys-from "$BUILT/aria-fm.desktop"`} {
		if !strings.Contains(call, arg) {
			t.Errorf("the finish-deb call lacks %q:\n%s", arg, call)
		}
	}
	keys := strings.LastIndex(script, "\n  desktop_key \"$BUILT/aria-fm.desktop\" ")
	copied := strings.Index(script, "\n  cp \"$BUILT\"/aria-fm_*_\"${GOARCH}\".deb \"dist/aria-fm_${BARE}_${GOARCH}.deb\"\n")
	if keys < 0 || copied < 0 || !(keys < copied && copied < finish) {
		t.Errorf("order in package-native.sh: the entry's keys at %d, the deb copied at %d, finished at %d; want them in that order", keys, copied, finish)
	}
}

// MyGo files every app under "Section: utils", writes no Homepage and
// installs no copyright file (aria.fm-i24e.33). finish-deb can set all
// three (its own tests); this holds the release script to asking for them,
// with the section the Electron releases' package was in, the homepage the
// AppStream metadata gives, and the copyright file made from the two files
// every other package ships.
func TestTheDebIsFinishedWithItsSectionHomepageAndCopyright(t *testing.T) {
	script := read(t, "scripts/package-native.sh")
	finish := strings.Index(script, "\n  go run ./cmd/finish-deb -deb \"dist/aria-fm_${BARE}_${GOARCH}.deb\" \\\n")
	if finish < 0 {
		t.Fatal("scripts/package-native.sh does not run cmd/finish-deb on the deb it puts in dist/")
	}
	call, _, _ := strings.Cut(script[finish+1:], "\n\n")
	for _, arg := range []string{
		"-field 'Section: sound'",
		"-field 'Homepage: https://aria.fm'",
		"-license LICENSE",
		`-notices "$NOTICES"`,
		"-upstream-name aria.fm",
		"-upstream-contact https://aria.fm/support",
		"-source https://gitlab.com/cmdly/aria.fm",
	} {
		if !strings.Contains(call, arg) {
			t.Errorf("the finish-deb call lacks %q:\n%s", arg, call)
		}
	}
	// Every line of the call but the last continues it: an argument after
	// a line with no backslash would be run as a command of its own.
	lines := strings.Split(call, "\n")
	for i, l := range lines {
		if (i < len(lines)-1) != strings.HasSuffix(l, " \\") {
			t.Errorf("line %d of the finish-deb call: %q", i+1, l)
		}
	}
	// The homepage and the contact are the ones the AppStream metadata
	// publishes, so the deb and the other packages name the same places.
	meta := read(t, "packaging/flatpak/fm.aria.Client.metainfo.xml")
	for _, url := range []string{`<url type="homepage">https://aria.fm</url>`, `<url type="bugtracker">https://aria.fm/support</url>`, `<url type="vcs-browser">https://gitlab.com/cmdly/aria.fm</url>`} {
		if !strings.Contains(meta, url) {
			t.Errorf("the metainfo no longer has %s; the deb's fields name what it had", url)
		}
	}
}
