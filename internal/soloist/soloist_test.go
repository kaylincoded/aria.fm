package soloist

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type file struct {
	name, body string
	kind       byte
}

func tarball(t *testing.T, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if f.kind != 0 {
			h.Typeflag, h.Linkname, h.Size, f.body = f.kind, "/etc/passwd", 0, ""
		}
		if err := errors.Join(w.WriteHeader(h), func() error { _, err := io.WriteString(w, f.body); return err }()); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// fake is a program that answers as Soloist 2.1.1 was seen to. It signs in
// when a file named "pick" is put in its data directory, stops with the code
// in "exit", and writes its arguments to "args".
func fake(built time.Time) string {
	return fmt.Sprintf(`#!/bin/sh
all="$*"
while [ $# -gt 0 ]; do [ "$1" = --data-dir ] && d=$2; shift; done
case "$all" in
--version) echo "soloist 9.9.9 build %d (20270101) (g0) (test)"; exit 0;;
setup-api-key*) cat > "$d/key"; echo "$all" > "$d/key-args"; exit 0;;
"ctl trace"*)
  echo "connected to ws://127.0.0.1:1"
  echo '1 {"type":"auth_state","logged_in":false,"is_active":false}'
  while [ ! -e "$d/pick" ]; do sleep 0.02; done
  echo '2 {"type":"playback_state"}'
  echo '3 {"type":"auth_state","logged_in":true,"is_active":true}'
  exec sleep 60;;
esac
case "$all" in ctl*) echo "$all" >> "$d/told"; exit 0;; esac
[ -e "$d/busy" ] && { echo 'Error: another session is running for data directory "x".'; exit 1; }
echo "$all" > "$d/args"; echo "$PIPEWIRE_PROPS" > "$d/props"; echo device-1 > "$d/.device_id"; echo 1 > "$d/ws.port"; echo $$ > "$d/soloist.pid"
trap 'exit 0' INT
while :; do [ -e "$d/say" ] && { mv "$d/say" "$d/said"; cat "$d/said"; }; [ -e "$d/exit" ] && exit $(cat "$d/exit"); sleep 0.02; done
`, built.Unix())
}

// served is a Home whose downloads are answered by h.
func served(t *testing.T, h http.HandlerFunc) Home {
	t.Helper()
	if runtime.GOOS == "windows" || !Supported() {
		t.Skip("the fake program is a shell script")
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return Home{Root: filepath.Join(t.TempDir(), "soloist"), from: srv.URL + "/"}
}

func installed(t *testing.T) (Home, Build) {
	t.Helper()
	pack := tarball(t, file{name: "soloist", body: fake(time.Now())}, file{name: "CHANGELOG.md", body: "x"}, file{name: "other", body: "x"})
	h := served(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pack) })
	b, err := h.Download(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return h, b
}

func TestDownloadMakesABuildCurrent(t *testing.T) {
	h, b := installed(t)
	if b.Version != "9.9.9" {
		t.Errorf("version %q", b.Version)
	}
	got, ok := h.Current()
	if !ok || got.Digest != b.Digest {
		t.Fatalf("current = %+v, %v", got, ok)
	}
	dir, _ := os.ReadDir(filepath.Join(h.Root, b.Digest))
	if len(dir) != 2 {
		t.Errorf("kept %v, want the program and its changelog", dir)
	}
	if left, _ := filepath.Glob(filepath.Join(h.Root, "staging-*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}

	// Changed on disk, it is not run again, and a download puts it right.
	if err := os.WriteFile(h.path(b), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Current(); ok {
		t.Error("a build that is not what was downloaded is still current")
	}
	if _, err := h.Download(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Current(); !ok {
		t.Error("the second download did not repair it")
	}
}

func TestABuildEndsAfterNinetyDaysAndIsRenewedBefore(t *testing.T) {
	h, b := installed(t)
	day := 24 * time.Hour
	at := func(d time.Duration) Home { h.now = func() time.Time { return b.Built.Add(d) }; return h }
	if _, ok := at(89 * day).Current(); !ok {
		t.Error("gone after 89 days")
	}
	if _, ok := at(90 * day).Current(); ok {
		t.Error("still current after 90 days")
	}
	for _, c := range []struct {
		age, since time.Duration
		due        bool
	}{{10 * day, 6 * day, false}, {10 * day, 7 * day, true}, {61 * day, 2 * time.Hour, false}, {61 * day, day, true}} {
		b := b
		b.Checked = b.Built.Add(c.age - c.since)
		if got := at(c.age).Due(b); got != c.due {
			t.Errorf("%v old, looked %v ago: due %v", c.age, c.since, got)
		}
	}

	old := tarball(t, file{name: "soloist", body: fake(time.Now().Add(-91 * day))})
	h = served(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(old) })
	if _, err := h.Download(t.Context(), nil); !errors.Is(err, ErrExpired) {
		t.Errorf("downloading an expired build: %v", err)
	}
	if _, ok := h.Current(); ok {
		t.Error("an expired download became current")
	}
}

func TestDownloadsThatAreNotTaken(t *testing.T) {
	elsewhere := httptest.NewServer(http.NotFoundHandler())
	defer elsewhere.Close()
	good := file{name: "soloist", body: "x"}
	for name, answer := range map[string]http.HandlerFunc{
		"another server": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, elsewhere.URL, http.StatusFound) },
		"an error":       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		"not an archive": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") },
	} {
		h := served(t, answer)
		if _, err := h.Download(t.Context(), nil); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	for name, files := range map[string][]file{
		"a path above":  {good, {name: "../soloist", body: "x"}},
		"a rooted path": {{name: "/tmp/soloist", body: "x"}},
		"a symlink":     {{name: "soloist", kind: tar.TypeSymlink}},
		"a hard link":   {{name: "soloist", kind: tar.TypeLink}},
		"two programs":  {good, {name: "x/soloist", body: "y"}},
		"no program":    {{name: "CHANGELOG.md", body: "x"}},
	} {
		if err := unpack(tarball(t, files...), false, t.TempDir(), "soloist"); err == nil {
			t.Errorf("%s: unpacked", name)
		}
	}
}

func TestAZipIsUnpacked(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("soloist.exe")
	_, _ = io.WriteString(w, "MZ")
	_ = z.Close()
	dir := t.TempDir()
	if err := unpack(b.Bytes(), true, dir, "soloist.exe"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "soloist.exe")); string(got) != "MZ" {
		t.Errorf("got %q", got)
	}
}

func TestTheKeyIsNeverAnArgument(t *testing.T) {
	h, b := installed(t)
	if err := h.SaveKey(t.Context(), b, " my-key\n"); err != nil {
		t.Fatal(err)
	}
	key, _ := os.ReadFile(filepath.Join(h.data(), "key"))
	args, _ := os.ReadFile(filepath.Join(h.data(), "key-args"))
	if string(key) != "my-key\n" || strings.Contains(string(args), "my-key") {
		t.Errorf("standard input %q, arguments %q", key, args)
	}
	for _, bad := range []string{"", " ", "two words", "é", strings.Repeat("k", 4097)} {
		if h.SaveKey(t.Context(), b, bad) == nil {
			t.Errorf("took %.20q as a key", bad)
		}
	}
}

func TestStatusAddsUpWhatTheEventsSay(t *testing.T) {
	// As ctl trace printed them on 2026-12-26 with 2.1.1.16, shortened.
	const trace = `connected to ws://127.0.0.1:44343
1 {"type":"auth_state","logged_in":true,"is_active":true,"device_name":"x"}
2 {"type":"playback_state","status":"paused","item":{"uri":"track:a","decorations":{"identity":{"name":"A"}}},"position":{"position_ms":1936,"timestamp_ms":1000,"speed":0},"volume":25,"is_active":true}
3 {"type":"volume_changed","volume":12}
4 {"type":"playback_changed","status":"playing"}
5 {"type":"position_sync","position":{"position_ms":30000,"timestamp_ms":2000,"speed":1}}
6 {"type":"queue_changed","previous":[]}
7 {"type":"track_changed","item":{"uri":"track:b","decorations":{"identity":{"name":"B"}}}}
8 {"type":"playback_changed","status":"buffering"}
9 {"type":"device_changed","is_active":false,"device_name":"x"}
`
	var got []Status
	readStatus(strings.NewReader(trace), func(s Status) { got = append(got, s) })
	want := []Status{
		{true, true, 0, "", "", "", 0, 0, 0},
		{true, true, 25, Paused, "track:a", "A", 1936, 1000, 0},
		{true, true, 12, Paused, "track:a", "A", 1936, 1000, 0},
		{true, true, 12, Playing, "track:a", "A", 1936, 1000, 0},
		{true, true, 12, Playing, "track:a", "A", 30000, 2000, 1},
		{true, true, 12, Playing, "track:b", "B", 0, 0, 0},
		{true, true, 12, Buffering, "track:b", "B", 0, 0, 0},
		{true, false, 12, Buffering, "track:b", "B", 0, 0, 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
	// Paused it stays; playing it goes on; a new song waits to load.
	for i, ms := range map[int]int{3: 1936, 4: 30500, 6: 0} {
		if got := want[i].Position(time.UnixMilli(2500)); got != ms {
			t.Errorf("status %d: at %d, want %d", i, got, ms)
		}
	}
}

func next(t *testing.T, c <-chan Status) Status {
	t.Helper()
	select {
	case s := <-c:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("no status")
		return Status{}
	}
}

func TestAPlayerSaysWhenItIsSignedInAndStops(t *testing.T) {
	h, b := installed(t)
	heard := make(chan Status, 9)
	p, err := h.Start(t.Context(), b, "aria.fm", Options{}, func(s Status) { heard <- s })
	if err != nil {
		t.Fatal(err)
	}
	if p.DeviceID != "device-1" {
		t.Errorf("device %q", p.DeviceID)
	}
	if s := next(t, heard); s.SignedIn {
		t.Error("signed in before anyone picked it")
	}
	_ = os.WriteFile(filepath.Join(h.data(), "pick"), nil, 0o600)
	if s := next(t, heard); !s.SignedIn || !s.Active {
		t.Errorf("after it was picked: %+v", s)
	}
	if err := errors.Join(p.Activate(), p.SetVolume(30), p.Seek(-5), p.Pause()); err != nil {
		t.Error(err)
	}
	told, _ := os.ReadFile(filepath.Join(h.data(), "told"))
	at := " --data-dir " + h.data() + "\n"
	if want := "ctl activate" + at + "ctl volume 30" + at + "ctl seek 0" + at + "ctl pause" + at; string(told) != want {
		t.Errorf("told it\n%s\nwant\n%s", told, want)
	}
	p.Stop()
	if err := p.Err(); err != nil {
		t.Errorf("stopped on purpose: %v", err)
	}
}

func TestWhyAPlayerEnded(t *testing.T) {
	h, b := installed(t)
	p, err := h.Start(t.Context(), b, "aria.fm", Options{}, func(Status) {})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(h.data(), "exit"), []byte("10"), 0o600)
	if err := p.Err(); !errors.Is(err, ErrExpired) {
		t.Errorf("exit 10: %v", err)
	}
	_ = os.Remove(filepath.Join(h.data(), "exit"))
	// The program goes on after a sign-in failed, so it is stopped. The key
	// is doubted only if it never worked.
	for said, want := range map[string]error{
		"waiting for login — connect to \"x\"\nlogin failed: make sure the API key is valid\n":                                                         ErrKeyRefused,
		"waiting for login — connect to \"x\"\nlogin failed: make sure --api-key is valid\n":                                                           ErrKeyRefused,
		"waiting for login — connect to \"x\"\nlogged in as x\n" + strings.Repeat("playing\n", 400) + "login failed: make sure the API key is valid\n": ErrSignIn,
		"restoring session\nlogin failed: make sure the API key is valid\n":                                                                            ErrSignIn,
	} {
		p, err := h.Start(t.Context(), b, "aria.fm", Options{}, func(Status) {})
		if err != nil {
			t.Fatal(err)
		}
		// Whole at once: the program looks for it as it is written.
		part := filepath.Join(h.data(), "part")
		_ = os.WriteFile(part, []byte(said), 0o600)
		_ = os.Rename(part, filepath.Join(h.data(), "say"))
		select {
		case <-p.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("it runs on after %q", said)
		}
		if err := p.Err(); !errors.Is(err, want) {
			t.Errorf("%.80q: %v, want %v", said, err, want)
		}
	}
	// The first one's files are still there, as while it runs.
	_ = os.WriteFile(filepath.Join(h.data(), "busy"), nil, 0o600)
	if _, err := h.Start(t.Context(), b, "aria.fm", Options{}, func(Status) {}); !errors.Is(err, ErrInUse) {
		t.Errorf("a second one: %v", err)
	}
}

// TestLive downloads the real program and runs it without a key's worth of
// anything: ARIA_SOLOIST_LIVE=1 go test ./internal/soloist -run Live -v
func TestLive(t *testing.T) {
	if os.Getenv("ARIA_SOLOIST_LIVE") == "" {
		t.Skip("set ARIA_SOLOIST_LIVE=1 to download and run the real one")
	}
	h := Home{Root: t.TempDir()}
	var done, total int64
	b, err := h.Download(t.Context(), func(d, n int64) { done, total = d, n })
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("version %s built %s, %d of %d bytes", b.Version, b.Built.UTC().Format(time.DateOnly), done, total)
	if err := h.SaveKey(t.Context(), b, "not-a-real-key"); err != nil {
		t.Fatal(err)
	}
	heard := make(chan Status, 9)
	start := time.Now()
	p, err := h.Start(t.Context(), b, "aria.fm check", Options{}, func(s Status) { heard <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ready in %v as %s", time.Since(start).Round(time.Millisecond), p.DeviceID)
	t.Logf("status %+v", next(t, heard))
	if _, err := h.Start(t.Context(), b, "aria.fm check 2", Options{}, func(Status) {}); !errors.Is(err, ErrInUse) {
		t.Errorf("a second one: %v", err)
	}
	p.Stop()
	if err := p.Err(); err != nil {
		t.Error(err)
	}
	if out, err := exec.CommandContext(context.Background(), h.path(b), "ctl", "status", "--data-dir", h.data()).CombinedOutput(); err == nil {
		t.Errorf("still running: %s", out)
	}
}
