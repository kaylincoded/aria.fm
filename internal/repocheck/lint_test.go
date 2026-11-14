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
// with go1.26, stopped at exit 3 before linting anything. `go install
// …@vX.Y.Z` into build/tools compiles the pinned release with this module's
// own toolchain, so that cannot happen, and adds nothing to go.mod. It was
// `go run`, which under GOOS=darwin or windows builds a linter for that
// target, one this machine cannot execute; the task now lints those too
// (aria.fm-i24e.29).
func TestLintIsPinnedAndBuiltWithTheRepoToolchain(t *testing.T) {
	pinned := regexp.MustCompile(`(?m)^      - GOBIN="\{\{\.ROOT_DIR\}\}/build/tools" (go install github\.com/golangci/golangci-lint/v2/cmd/golangci-lint@v\d+\.\d+\.\d+)$`)
	task := read(t, "Taskfile.yml")
	_, lint, ok := strings.Cut(task, "\n  lint:\n")
	if !ok {
		t.Fatal("Taskfile.yml has no lint task")
	}
	lint, _, _ = strings.Cut(lint, "\n\n")
	m := pinned.FindStringSubmatch(lint)
	if m == nil {
		t.Fatalf("Taskfile.yml's lint task does not build a pinned golangci-lint into build/tools:\n%s", lint)
	}
	if regexp.MustCompile(`(?m)^      - golangci-lint `).MatchString(lint) {
		t.Errorf("Taskfile.yml's lint task still runs the golangci-lint on PATH:\n%s", lint)
	}
	// Installed, not required: the linter and its hundreds of dependencies stay
	// out of this module's graph.
	if strings.Contains(read(t, "go.mod"), "golangci") {
		t.Error("go.mod names golangci-lint; the pin is the go install line in Taskfile.yml")
	}
	// The guide gives the command the task runs, version and all, so the
	// two cannot drift apart unseen.
	if guide := read(t, "docs/development-guide.md"); !strings.Contains(guide, m[1]) {
		t.Errorf("docs/development-guide.md does not give the lint command the task runs: %s", m[1])
	}
}

// golangciPin finds every pinned golangci-lint module path.
var golangciPin = regexp.MustCompile(`github\.com/golangci/golangci-lint/v2/cmd/golangci-lint@(\S+)`)

// lintTargets are the targets the lint gate covers: the runner's own and the
// three the cross gates vet.
var lintTargets = []string{
	"GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 ",
	"GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 ",
	"GOOS=windows GOARCH=amd64 CGO_ENABLED=0 ",
}

// `task lint` and CI's lint job run the same golangci-lint (aria.fm-i24e.29).
// A version moved in one alone lets a tree that lints clean at a desk fail
// the pipeline, or the reverse, with nothing in the diff to say why.
func TestLintPinsOneGolangciLintVersion(t *testing.T) {
	versions := map[string]string{}
	for _, file := range []string{"Taskfile.yml", ".gitlab-ci.yml"} {
		pins := golangciPin.FindAllStringSubmatch(read(t, file), -1)
		if len(pins) == 0 {
			t.Errorf("%s pins no golangci-lint", file)
			continue
		}
		for _, p := range pins {
			if prev, ok := versions[file]; ok && prev != p[1] {
				t.Errorf("%s pins golangci-lint at both %s and %s", file, prev, p[1])
			}
			versions[file] = p[1]
		}
	}
	if task, ci := versions["Taskfile.yml"], versions[".gitlab-ci.yml"]; task != "" && ci != "" && task != ci {
		t.Errorf("Taskfile.yml pins golangci-lint %s, .gitlab-ci.yml %s", task, ci)
	}
}

// CI's lint job lints all four targets, as `task lint` does: a finding in a
// darwin- or windows-only file (the updater's swap and bundle code, the
// windows process checks) is seen only under that GOOS (aria.fm-i24e.29).
func TestTheLintJobCoversEveryTarget(t *testing.T) {
	ci := read(t, ".gitlab-ci.yml")
	start := strings.Index(ci, "\nlint:\n")
	if start < 0 {
		t.Fatal(".gitlab-ci.yml has no lint job")
	}
	job := ci[start+1:]
	if end := strings.Index(job, "\n\n"); end >= 0 {
		job = job[:end]
	}
	if !strings.Contains(job, "\n  stage: check\n") {
		t.Error("the lint job is not in the check stage")
	}
	if !strings.Contains(job, "\n    - golangci-lint run ./...\n") {
		t.Error("the lint job does not lint the runner's own target")
	}
	for _, env := range lintTargets {
		if !strings.Contains(job+"\n", "\n    - "+env+"golangci-lint run ./...\n") {
			t.Errorf("the lint job has no `%sgolangci-lint run ./...`", env)
		}
	}
	task := read(t, "Taskfile.yml")
	for _, env := range append([]string{"GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "}, lintTargets...) {
		if !strings.Contains(task, "\n      - "+env+"build/tools/golangci-lint run ./...\n") {
			t.Errorf("task lint has no `%sbuild/tools/golangci-lint run ./...`", env)
		}
	}
}
