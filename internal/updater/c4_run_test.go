package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// The C-4 contract: an install at N-1 can update itself to N (aria.fm-8l18).
//
// The REAL run, nothing stubbed: the published v0.7.4 manifest and artifact,
// both minisign-verified with the embedded key, swapped over a real v0.7.3
// AppImage. Only the environment of a running AppImage (asAppImage) stands
// in for a user.
//
// Skipped unless ARIA_C4_RUN=1 (network, ~250 MB); CI must not depend on
// gitlab.com.
//
//	ARIA_C4_RUN=1 go test -run TestC4 -v -timeout 20m ./internal/updater/
//
// It does not prove the swapped AppImage RUNS (that needs FUSE and a
// display); launching it stays a human step.
func TestC4AppImageUpdateRun(t *testing.T) {
	if os.Getenv("ARIA_C4_RUN") != "1" {
		t.Skip("set ARIA_C4_RUN=1 to perform a real update against the live registry")
	}
	if runtime.GOOS != "linux" {
		t.Skipf("the AppImage lane is linux-only; this is %s", runtime.GOOS)
	}

	const (
		fromVersion = "0.7.3"
		wantVersion = "v0.7.4"
		// The published N-1 artifact, fetched directly rather than built, so
		// this starts from exactly what a user would have installed.
		n1URL = "https://gitlab.com/cmdly/aria.fm/-/releases/v0.7.3/downloads/aria.fm-0.7.3.AppImage"
		// The published N artifact, used only to identify what we ended up
		// with. The updater is not told about this.
		nURL = "https://gitlab.com/cmdly/aria.fm/-/releases/v0.7.4/downloads/aria.fm-0.7.4.AppImage"
	)

	dir := t.TempDir()
	target := filepath.Join(dir, "aria.fm.AppImage")

	t.Logf("fetching the N-1 artifact: %s", n1URL)
	n1Sum := download(t, n1URL, target)
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Logf("N-1 in place: %s (sha256 %s…)", target, n1Sum[:16])

	// Present as an AppImage install. isAppImageInstall() keys off this, and
	// updateTarget() replaces exactly this path.
	asAppImage(t, target)
	if !isAppImageInstall() {
		t.Fatal("presented as an AppImage but isAppImageInstall() says no — the run would replace the test binary")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	info, err := CheckForUpdate(ctx, fromVersion, EffectiveChannel("", fromVersion))
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	t.Logf("check: available=%v version=%s status=%s method=%s",
		info.Available, info.Version, info.Status, info.Method)

	if !info.Available {
		t.Fatalf("no update offered from %s — status %s. A published N with a "+
			"manifest must be applyable from N-1, which is the whole contract.",
			fromVersion, info.Status)
	}
	if info.Version != wantVersion {
		t.Fatalf("offered %s, want %s", info.Version, wantVersion)
	}
	if info.DownloadURL == "" {
		t.Fatal("no download URL")
	}
	t.Logf("applying: %s", info.DownloadURL)

	applied, err := DownloadAndApply(ctx, info.DownloadURL)
	if err != nil {
		t.Fatalf("DownloadAndApply: %v", err)
	}
	if applied != target {
		t.Fatalf("replaced %q, but this install is %q", applied, target)
	}

	gotSum := sum(t, target)
	if gotSum == n1Sum {
		t.Fatal("the file on disk is unchanged — the swap reported success and did nothing")
	}

	// Identify what landed, rather than trusting that "something changed".
	wantSum := download(t, nURL, filepath.Join(dir, "expected-N"))
	if gotSum != wantSum {
		t.Fatalf("the applied artifact is not the published v0.7.4 AppImage\n"+
			" got  %s\n want %s", gotSum, wantSum)
	}

	info2, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info2.Mode().Perm()&0o111 == 0 {
		t.Errorf("the applied AppImage is not executable (mode %v)", info2.Mode().Perm())
	}
	t.Logf("N-1 → N complete: %s is now the published %s (sha256 %s…)",
		target, wantVersion, gotSum[:16])
}

func download(t *testing.T, url, dest string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sum(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}
