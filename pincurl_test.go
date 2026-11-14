package ariafm

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// scripts/pin-librespot-ffi.sh downloaded with plain curl, so every request
// was anonymous, and GitLab limits anonymous traffic per address: a day of
// local CI and packaging got this machine refused for 45 minutes, twice
// (aria.fm-a4dg). The fetch script was moved to gitlab_curl then; the pin
// script, which downloads six files in a row, was not (aria.fm-i24e.33).
// These run it against a local registry that records how each request was
// authenticated. No network, and the machine's own GitLab login is never
// read: the credential is given through ARIA_GITLAB_TOKEN, which wins.

// pinRegistry serves dir as the package registry and records, per request,
// the file asked for and the credential it came with ("anon" for none).
// With refuse set, a request carrying any credential is answered 403, as
// GitLab answers a token that has expired.
type pinRegistry struct {
	*httptest.Server
	mu     sync.Mutex
	seen   []string
	refuse bool
}

func newPinRegistry(t *testing.T, dir string, refuse bool) *pinRegistry {
	t.Helper()
	r := &pinRegistry{refuse: refuse}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		who := "anon"
		if a := req.Header.Get("Authorization"); a != "" {
			who = a
		}
		r.mu.Lock()
		r.seen = append(r.seen, path.Base(req.URL.Path)+" "+who)
		r.mu.Unlock()
		if r.refuse && who != "anon" {
			http.Error(w, "403 Forbidden", http.StatusForbidden)
			return
		}
		http.ServeFile(w, req, filepath.Join(dir, path.Base(req.URL.Path)))
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *pinRegistry) requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen)
}

// runPinAt runs the pin script in tree against a registry at url, signed in
// with token.
func runPinAt(t *testing.T, tree, url, token string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "scripts/pin-librespot-ffi.sh")
	cmd.Dir = tree
	cmd.Env = append(os.Environ(), "LIBRESPOT_FFI_BASE_URL="+url, "ARIA_GITLAB_TOKEN="+token, "ARIA_GITLAB_ANON=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

var pinnedLibraries = []string{
	"liblibrespot_ffi-darwin-arm64.dylib", "liblibrespot_ffi-darwin-x86_64.dylib",
	"liblibrespot_ffi-linux-aarch64.so", "liblibrespot_ffi-linux-x86_64.so", "librespot_ffi.dll",
}

func TestPinDownloadsWithTheGitLabCredential(t *testing.T) {
	tree, dir := pinTree(t)
	notices := "librespot-ffi: third-party crates\n\naes 0.8.4 (MIT OR Apache-2.0)\n"
	if err := os.WriteFile(filepath.Join(dir, crateNoticesArtifact), []byte(notices), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := newPinRegistry(t, dir, false)
	out, err := runPinAt(t, tree, reg.URL, "t0ken")
	if err != nil {
		t.Fatalf("pin: %v\n%s", err, out)
	}
	var want []string
	for _, f := range append(slices.Clone(pinnedLibraries), crateNoticesArtifact) {
		want = append(want, f+" Bearer t0ken")
	}
	if got := reg.requests(); !slices.Equal(got, want) {
		t.Errorf("the registry saw\n %q\nwant every download made with the credential, once:\n %q", got, want)
	}
	pins := pinLines(t, tree)
	for _, f := range pinnedLibraries {
		if want := fmt.Sprintf("%x", sha256.Sum256([]byte("the bytes of "+f))); pins[f] != want {
			t.Errorf("the pin for %s is %q, want %s", f, pins[f], want)
		}
	}
	if want := fmt.Sprintf("%x", sha256.Sum256([]byte(notices))); pins[crateNoticesArtifact] != want {
		t.Errorf("the pin for %s is %q, want %s", crateNoticesArtifact, pins[crateNoticesArtifact], want)
	}
	if strings.Contains(out, "t0ken") {
		t.Errorf("the script printed the credential:\n%s", out)
	}
}

// A credential the registry refuses must not stop a bump: the files are
// public, so each download is tried again without it, the crates' notices
// included, and "not published" is still told apart from a failure.
func TestPinFallsBackWhenTheCredentialIsRefused(t *testing.T) {
	for _, published := range []bool{true, false} {
		tree, dir := pinTree(t)
		notices := "librespot-ffi: third-party crates\n\naes 0.8.4 (MIT OR Apache-2.0)\n"
		if published {
			if err := os.WriteFile(filepath.Join(dir, crateNoticesArtifact), []byte(notices), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// A list made for this version, so that "none published" keeps it.
		local := filepath.Join(tree, crateNotices)
		if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(local, []byte(crateNoticesHeading(ffiVersion(t))+"\n\nmade here\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		reg := newPinRegistry(t, dir, true)
		out, err := runPinAt(t, tree, reg.URL, "expired")
		if err != nil {
			t.Fatalf("published=%v: a refused credential stopped the pin: %v\n%s", published, err, out)
		}
		var want []string
		for _, f := range append(slices.Clone(pinnedLibraries), crateNoticesArtifact) {
			want = append(want, f+" Bearer expired", f+" anon")
		}
		if got := reg.requests(); !slices.Equal(got, want) {
			t.Errorf("published=%v: the registry saw\n %q\nwant each download tried with the credential, then without:\n %q", published, got, want)
		}
		pins := pinLines(t, tree)
		_, pinned := pins[crateNoticesArtifact]
		if pinned != published || len(pins) != map[bool]int{true: 6, false: 5}[published] {
			t.Errorf("published=%v: pins = %v", published, pins)
		}
		got, _ := os.ReadFile(local)
		if published && string(got) != notices {
			t.Errorf("the published notices did not reach the tree: %q", got)
		}
		if !published && !strings.Contains(out, "publishes no "+crateNoticesArtifact) {
			t.Errorf("a version with no notices was not reported as such:\n%s", out)
		}
	}
}
