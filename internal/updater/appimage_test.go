package updater

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"aead.dev/minisign"
)

// The updater took $APPIMAGE as the file to replace on the variable alone.
// Children inherit it, so an aria.fm that is not an AppImage, started from a
// program that is one, renamed its download over that program's file
// (aria.fm-i24e.21). Nothing here touches a real AppImage: the mounts are
// temp directories and the executable is stood in through the seam.

// imageTree is a temp tree shaped like a machine with two AppImages on it.
type imageTree struct {
	root       string
	mount      string // the runtime's mount of our image: holds exe
	exe        string
	image      string // our .AppImage, where a user keeps one
	otherMount string // another program's mount
	otherImage string // that program's .AppImage
	plainExe   string // aria.fm as a tarball install
}

const otherProgram = "another program's AppImage, every byte of it"

func newImageTree(t *testing.T) imageTree {
	t.Helper()
	// Resolved, as the kernel reports an executable: macOS's temp dir is
	// behind a symlink.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mk := func(parts ...string) string {
		p := filepath.Join(append([]string{root}, parts...)...)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	touch := func(p, body string) string {
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tr := imageTree{
		root:       root,
		mount:      mk("tmp", ".mount_aria.fXXXXXX"),
		otherMount: mk("tmp", ".mount_editorXXXXXX"),
	}
	tr.exe = touch(filepath.Join(tr.mount, "aria-fm"), "the executable inside the mount")
	touch(filepath.Join(tr.otherMount, "editor"), "the other program")
	tr.image = touch(filepath.Join(mk("Applications"), "aria.fm-0.9.0.AppImage"), "aria.fm 0.9.0")
	tr.otherImage = touch(filepath.Join(mk("Tools"), "editor.AppImage"), otherProgram)
	tr.plainExe = touch(filepath.Join(mk("aria-fm-tarball"), "aria-fm"), "aria.fm from a tarball")
	return tr
}

func (tr imageTree) link(t *testing.T, target string, at ...string) string {
	t.Helper()
	p := filepath.Join(append([]string{tr.root}, at...)...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	return p
}

// runAs stands in the running executable and its environment for one test.
// exeErr, when set, is what locating the executable fails with.
func runAs(t *testing.T, exe string, exeErr error, appImage, appDir string) {
	t.Helper()
	old := executable
	executable = func() (string, error) { return exe, exeErr }
	t.Cleanup(func() { executable = old })
	t.Cleanup(env(t, "APPIMAGE", appImage))
	t.Cleanup(env(t, "APPDIR", appDir))
}

// asAppImage presents the test as aria.fm running from the AppImage at
// image: the executable inside a mount, and APPIMAGE and APPDIR as the
// runtime sets them. image need not exist.
func asAppImage(t *testing.T, image string) {
	t.Helper()
	mount := filepath.Join(t.TempDir(), ".mount_aria.fXXXXXX")
	if err := os.MkdirAll(mount, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(mount, "aria-fm")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	runAs(t, exe, nil, image, mount)
}

func TestAppImageOf(t *testing.T) {
	tr := newImageTree(t)
	extracted := filepath.Join(tr.root, "tmp", "appimage_extracted_0123abcd")
	if err := os.MkdirAll(extracted, 0o755); err != nil {
		t.Fatal(err)
	}
	extractedExe := filepath.Join(extracted, "aria-fm")
	if err := os.WriteFile(extractedExe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A directory whose name our mount's name starts with.
	prefix := tr.mount[:len(tr.mount)-1]
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpLink := tr.link(t, filepath.Join(tr.root, "tmp"), "var-tmp")
	exeLink := tr.link(t, tr.exe, "bin", "aria.fm")
	imageLink := tr.link(t, tr.image, "bin", "aria.fm.AppImage")
	// Inside the other program's mount, a link to our executable: under its
	// APPDIR by name, and not in it.
	planted := tr.link(t, tr.plainExe, "tmp", ".mount_editorXXXXXX", "aria-fm")

	type vars map[string]string
	for _, c := range []struct {
		name string
		exe  string
		env  vars
		want string
	}{
		{"ours, mounted", tr.exe, vars{"APPIMAGE": tr.image, "APPDIR": tr.mount}, tr.image},
		{"ours, extracted and run", extractedExe, vars{"APPIMAGE": tr.image, "APPDIR": extracted}, tr.image},
		{"ours, with ARGV0 a name on PATH", tr.exe,
			vars{"APPIMAGE": tr.image, "APPDIR": tr.mount, "ARGV0": "aria.fm"}, tr.image},
		{"APPDIR built from a TMPDIR behind a symlink", tr.exe,
			vars{"APPIMAGE": tr.image, "APPDIR": filepath.Join(tmpLink, filepath.Base(tr.mount))}, tr.image},
		{"APPDIR with a trailing slash", tr.exe, vars{"APPIMAGE": tr.image, "APPDIR": tr.mount + "/"}, tr.image},
		{"the executable named through a symlink into the mount", exeLink,
			vars{"APPIMAGE": tr.image, "APPDIR": tr.mount}, tr.image},
		{"APPIMAGE a symlink to the image", tr.exe, vars{"APPIMAGE": imageLink, "APPDIR": tr.mount}, tr.image},
		{"the image moved away while running", tr.exe,
			vars{"APPIMAGE": filepath.Join(tr.root, "Downloads", "aria.fm.AppImage"), "APPDIR": tr.mount},
			filepath.Join(tr.root, "Downloads", "aria.fm.AppImage")},

		{"both inherited from another program's AppImage", tr.plainExe,
			vars{"APPIMAGE": tr.otherImage, "APPDIR": tr.otherMount, "ARGV0": "editor"}, ""},
		{"only APPIMAGE leaked", tr.plainExe, vars{"APPIMAGE": tr.otherImage}, ""},
		{"only APPIMAGE leaked, and it is our own image", tr.exe, vars{"APPIMAGE": tr.image}, ""},
		{"only APPDIR", tr.exe, vars{"APPDIR": tr.mount}, ""},
		{"neither", tr.exe, nil, ""},
		{"a link to our executable inside the other program's mount", planted,
			vars{"APPIMAGE": tr.otherImage, "APPDIR": tr.otherMount}, ""},
		{"our mount, another program's APPDIR", tr.exe, vars{"APPIMAGE": tr.otherImage, "APPDIR": tr.otherMount}, ""},
		{"a directory whose name our mount's starts with", tr.exe, vars{"APPIMAGE": tr.image, "APPDIR": prefix}, ""},
		{"APPDIR is the executable itself", tr.exe, vars{"APPIMAGE": tr.image, "APPDIR": tr.exe}, ""},
		{"APPDIR that isn't there", tr.exe,
			vars{"APPIMAGE": tr.image, "APPDIR": filepath.Join(tr.root, "tmp", ".mount_gone")}, ""},
		{"an executable that isn't there", filepath.Join(tr.mount, "gone"),
			vars{"APPIMAGE": tr.image, "APPDIR": tr.mount}, ""},
		{"no executable", "", vars{"APPIMAGE": tr.image, "APPDIR": tr.mount}, ""},
		{"APPIMAGE not absolute", tr.exe, vars{"APPIMAGE": "aria.fm-0.9.0.AppImage", "APPDIR": tr.mount}, ""},
	} {
		got := AppImageOf(c.exe, func(k string) string { return c.env[k] })
		if got != c.want {
			t.Errorf("%s: AppImageOf = %q, want %q", c.name, got, c.want)
		}
	}
}

// updateServer serves payload as a signed release asset and points the
// updater's key and URL pins at it. It returns the asset's URL.
func updateServer(t *testing.T, payload []byte) string {
	t.Helper()
	pub, priv, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	// The prehashed form, which is what downloadVerified accepts.
	sr := minisign.NewReader(bytes.NewReader(payload))
	if _, err := io.Copy(io.Discard, sr); err != nil {
		t.Fatal(err)
	}
	sig := sr.Sign(priv)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".minisig") {
			_, _ = w.Write(sig)
			return
		}
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)
	key, err := pub.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(swapKeyAndURLChecks(t, string(key), srv))
	return srv.URL + "/aria.fm-9.9.9.AppImage"
}

func requireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skipf("AppImages, and the rename-over apply, are linux's; this is %s", runtime.GOOS)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// The whole apply, download and signature included, in each way the
// variables can reach an aria.fm that is not that AppImage. The other
// program's file must come through untouched, with nothing left beside it.
func TestApplyNeverReplacesAnotherProgramsAppImage(t *testing.T) {
	requireLinux(t)
	const update = "aria.fm 9.9.9"
	for _, c := range []struct {
		name   string
		appDir func(imageTree) string
	}{
		{"APPIMAGE and APPDIR inherited", func(tr imageTree) string { return tr.otherMount }},
		{"only APPIMAGE leaked", func(imageTree) string { return "" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newImageTree(t)
			url := updateServer(t, []byte(update))
			runAs(t, tr.plainExe, nil, tr.otherImage, c.appDir(tr))

			if isAppImageInstall() {
				t.Error("isAppImageInstall() = true for a tarball install started from another program's AppImage")
			}
			if got := installKind(); got != "tarball" {
				t.Errorf("installKind() = %q, want tarball: an AppImage asset would be picked for it", got)
			}
			if got := RunningAppImage(); got != "" {
				t.Errorf("RunningAppImage() = %q, want none: \"Restart now\" would start that program", got)
			}

			replaced, err := DownloadAndApply(context.Background(), url)
			if got := mustRead(t, tr.otherImage); got != otherProgram {
				t.Fatalf("the update was written over the other program's AppImage: it now holds %q", got)
			}
			if left := names(t, filepath.Dir(tr.otherImage)); len(left) != 1 {
				t.Errorf("files left beside the other program's AppImage: %v", left)
			}
			if err != nil {
				t.Fatalf("DownloadAndApply: %v", err)
			}
			if replaced != tr.plainExe || mustRead(t, tr.plainExe) != update {
				t.Errorf("replaced %q, want this install's own executable %q", replaced, tr.plainExe)
			}
		})
	}
}

// What an AppImage install does is unchanged: the image is what gets
// replaced, and the executable in the mount is left alone.
func TestApplyReplacesTheRunningAppImage(t *testing.T) {
	requireLinux(t)
	const update = "aria.fm 9.9.9"
	tr := newImageTree(t)
	url := updateServer(t, []byte(update))
	// As the runtime leaves it when started from an AppImage's terminal:
	// its own values over the inherited ones.
	runAs(t, tr.exe, nil, tr.image, tr.mount)

	if !isAppImageInstall() || installKind() != "appimage" {
		t.Fatalf("isAppImageInstall() = %v, installKind() = %q for an AppImage", isAppImageInstall(), installKind())
	}
	if got := RunningAppImage(); got != tr.image {
		t.Fatalf("RunningAppImage() = %q, want %q", got, tr.image)
	}
	replaced, err := DownloadAndApply(context.Background(), url)
	if err != nil {
		t.Fatalf("DownloadAndApply: %v", err)
	}
	if replaced != tr.image || mustRead(t, tr.image) != update {
		t.Errorf("replaced %q holding %q, want the image %q holding the update", replaced, mustRead(t, tr.image), tr.image)
	}
	if got := mustRead(t, tr.exe); got != "the executable inside the mount" {
		t.Errorf("the executable inside the mount was written to: %q", got)
	}
	if got := mustRead(t, tr.otherImage); got != otherProgram {
		t.Errorf("the other program's AppImage was written to: %q", got)
	}
}

// With no executable to hold APPDIR against, nothing is known to be ours:
// not an AppImage, and nothing replaced.
func TestApplyReplacesNothingWhenTheExecutableIsUnknown(t *testing.T) {
	requireLinux(t)
	tr := newImageTree(t)
	url := updateServer(t, []byte("aria.fm 9.9.9"))
	runAs(t, "", errors.New("readlink /proc/self/exe: no such file"), tr.image, tr.mount)

	if isAppImageInstall() || RunningAppImage() != "" {
		t.Errorf("isAppImageInstall() = %v, RunningAppImage() = %q with no executable",
			isAppImageInstall(), RunningAppImage())
	}
	if _, err := updateTarget(); err == nil {
		t.Error("updateTarget() named a file with no executable to go by")
	}
	if _, err := DownloadAndApply(context.Background(), url); err == nil {
		t.Error("DownloadAndApply reported success with no executable to go by")
	}
	if got := mustRead(t, tr.image); got != "aria.fm 0.9.0" {
		t.Errorf("the image named by APPIMAGE was written to: %q", got)
	}
	if left := names(t, filepath.Dir(tr.image)); len(left) != 1 {
		t.Errorf("files left beside the image: %v", left)
	}
}

// An AppImage moved, renamed or deleted while it runs: APPIMAGE still names
// where it was. The update used to be downloaded and written there, a new
// file at a path the user had moved away from, and "Restart now" started it,
// while the file the user kept stayed the old version (aria.fm-i24e.33). It
// is refused, before anything is fetched, with the reason.
func TestApplyRefusesAnAppImageThatMovedAway(t *testing.T) {
	requireLinux(t)
	for _, c := range []struct {
		name string
		// gone makes the image at tr.image go, and returns where it is now
		// ("" when it is nowhere).
		gone func(*testing.T, imageTree) string
	}{
		{"moved to another directory", func(t *testing.T, tr imageTree) string {
			to := filepath.Join(tr.root, "Tools", "aria.fm.AppImage")
			if err := os.Rename(tr.image, to); err != nil {
				t.Fatal(err)
			}
			return to
		}},
		{"deleted", func(t *testing.T, tr imageTree) string {
			if err := os.Remove(tr.image); err != nil {
				t.Fatal(err)
			}
			return ""
		}},
		{"moved, and a directory made where it was", func(t *testing.T, tr imageTree) string {
			to := filepath.Join(tr.root, "Tools", "aria.fm.AppImage")
			if err := os.Rename(tr.image, to); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(tr.image, 0o755); err != nil {
				t.Fatal(err)
			}
			return to
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newImageTree(t)
			fetched := 0
			url := countingUpdateServer(t, []byte("aria.fm 9.9.9"), &fetched)
			runAs(t, tr.exe, nil, tr.image, tr.mount)
			now := c.gone(t, tr)
			was, _ := os.Lstat(tr.image)
			beside := names(t, filepath.Dir(tr.image))

			// Still an AppImage install: the tarball's asset is not what
			// this install would take once it is started again.
			if got := installKind(); got != "appimage" {
				t.Errorf("installKind() = %q for an AppImage whose file moved, want appimage", got)
			}

			replaced, err := DownloadAndApply(context.Background(), url)
			if err == nil {
				t.Fatalf("the update was applied to %q, where the AppImage no longer is", replaced)
			}
			var moved *AppImageMovedError
			if !errors.As(err, &moved) || moved.Path != tr.image {
				t.Errorf("DownloadAndApply failed with %v, want an AppImageMovedError for %q", err, tr.image)
			}
			for _, want := range []string{tr.image, "moved", "aria.fm"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal %q does not say %q", err, want)
				}
			}
			if strings.HasPrefix(err.Error(), "updater:") {
				t.Errorf("the refusal is what the toast shows and begins as a log line: %q", err)
			}
			if fetched != 0 {
				t.Errorf("%d requests were made for an update that can't be applied", fetched)
			}
			after, _ := os.Lstat(tr.image)
			if (was == nil) != (after == nil) || (after != nil && !os.SameFile(was, after)) {
				t.Errorf("something was written at %q, where the AppImage used to be", tr.image)
			}
			if got := names(t, filepath.Dir(tr.image)); !slices.Equal(got, beside) {
				t.Errorf("the directory the AppImage was in changed: %v, was %v", got, beside)
			}
			if now != "" && mustRead(t, now) != "aria.fm 0.9.0" {
				t.Errorf("the moved AppImage was written to: %q", mustRead(t, now))
			}
		})
	}
}

// countingUpdateServer is updateServer that counts the requests it serves.
func countingUpdateServer(t *testing.T, payload []byte, n *int) string {
	t.Helper()
	url := updateServer(t, payload)
	for _, c := range []*http.Client{httpClient, downloadClient} {
		prev := c.Transport
		c.Transport = countingTransport{prev, n}
		t.Cleanup(func() { c.Transport = prev })
	}
	return url
}

type countingTransport struct {
	next http.RoundTripper
	n    *int
}

func (c countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	*c.n++
	if c.next == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	return c.next.RoundTrip(r)
}
