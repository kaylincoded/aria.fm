package repocheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shipped are the targets CI can only compile: go test runs on linux/amd64
// and nowhere else before a merge.
var shipped = []struct{ goos, goarch string }{
	{"darwin", "amd64"},
	{"darwin", "arm64"},
	{"windows", "amd64"},
}

// CI's cross gates type-check the test files (aria.fm-i24e.19.52). They were
// `go build ./...`, which never reads a _test.go file, so `go test ./...`
// had stopped compiling on macOS and Windows with every gate green.
func TestCrossGatesVetTheTestFiles(t *testing.T) {
	ci := read(t, ".gitlab-ci.yml")
	for _, target := range shipped {
		env := "GOOS=" + target.goos + " GOARCH=" + target.goarch + " CGO_ENABLED=0 "
		for _, cmd := range []string{"go build ./...", "go vet ./..."} {
			if !strings.Contains(ci, "\n    - "+env+cmd+"\n") {
				t.Errorf(".gitlab-ci.yml's check job has no `%s%s`", env, cmd)
			}
		}
	}
}

// internal/mpris's tests compile where its server doesn't exist: propSpec
// is in a linux-only file, and a test that used it carried no constraint.
// The cross gates cover every package; this holds the one that broke, from
// inside the suite.
func TestMPRISTestsCompileOffLinux(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go vet for two other targets")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("no go tool on PATH to vet with: %v", err)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, goos := range []string{"darwin", "windows"} {
		cmd := exec.Command(goTool, "vet", "./internal/mpris")
		cmd.Dir = abs
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS=")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("GOOS=%s go vet ./internal/mpris: %v\n%s", goos, err, out)
		}
	}
}

// The check job runs the whole of go vet for linux too (aria.fm-i24e.25).
// It ran `go test ./...`, whose built-in vet is a subset, and the full one
// only under GOOS=darwin and GOOS=windows: a linux-only file (the MPRIS
// server, the GTK program name, the ALSA backend) was never seen by
// copylocks, lostcancel or unusedresult. After go test, which like vet
// needs the embedded cdylib fetched first and already is.
func TestTheCheckJobVetsLinux(t *testing.T) {
	ci := read(t, ".gitlab-ci.yml")
	vet := strings.Index(ci, "\n    - go vet ./...\n")
	if vet < 0 {
		t.Fatal(".gitlab-ci.yml's check job has no `go vet ./...` for the runner's own target")
	}
	// The test line carries flags and a log (aria.fm-i24e.36, .37), and may
	// run the suite through the shard runner (aria.fm-2uga); its position is
	// what matters here, so match the command, not the rest.
	test := -1
	if m := regexp.MustCompile(`\n    - [^\n]*(go test [^\n]*\./\.\.\.|scripts/go-test-shards\.sh)[^\n]*\n`).FindStringIndex(ci); m != nil {
		test = m[0]
	}
	build := strings.Index(ci, "\nbuild:\n")
	if test < 0 || build < 0 || test >= vet || vet >= build {
		t.Errorf("`go vet ./...` is at %d; want it in the check job after `go test ./...` (%d) and before the build job (%d)", vet, test, build)
	}
}
