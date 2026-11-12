package repocheck

import (
	"regexp"
	"strings"
	"testing"
)

// `task lint` runs a pinned golangci-lint that it builds itself
// (aria.fm-i24e.25). It ran whatever `golangci-lint` was on PATH, with no
// version anywhere in the repo, and the linter refuses a module whose go
// line is newer than the Go it was built with: the installed v2.11.4, built
// with go1.26, stopped at exit 3 before linting anything. `go run …@vX.Y.Z`
// compiles the pinned release with this module's own toolchain, so that
// cannot happen, and adds nothing to go.mod.
func TestLintIsPinnedAndBuiltWithTheRepoToolchain(t *testing.T) {
	pinned := regexp.MustCompile(`(?m)^      - (go run github\.com/golangci/golangci-lint/v2/cmd/golangci-lint@v\d+\.\d+\.\d+ run \./\.\.\.)$`)
	task := read(t, "Taskfile.yml")
	_, lint, ok := strings.Cut(task, "\n  lint:\n")
	if !ok {
		t.Fatal("Taskfile.yml has no lint task")
	}
	lint, _, _ = strings.Cut(lint, "\n\n")
	m := pinned.FindStringSubmatch(lint)
	if m == nil {
		t.Fatalf("Taskfile.yml's lint task does not run a pinned golangci-lint through go run:\n%s", lint)
	}
	if regexp.MustCompile(`(?m)^      - golangci-lint `).MatchString(lint) {
		t.Errorf("Taskfile.yml's lint task still runs the golangci-lint on PATH:\n%s", lint)
	}
	// Run, not required: the linter and its hundreds of dependencies stay
	// out of this module's graph.
	if strings.Contains(read(t, "go.mod"), "golangci") {
		t.Error("go.mod names golangci-lint; the pin is the go run line in Taskfile.yml")
	}
	// The guide gives the command the task runs, version and all, so the
	// two cannot drift apart unseen.
	if guide := read(t, "docs/development-guide.md"); !strings.Contains(guide, m[1]) {
		t.Errorf("docs/development-guide.md does not give the lint command the task runs: %s", m[1])
	}
}
