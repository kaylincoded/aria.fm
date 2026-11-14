package repocheck

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A race-detector run always carries a -timeout (aria.fm-i24e.19.52):
// cmd/aria.fm takes about 28 minutes under the detector, and go test's
// 10-minute default ended the sweep's run in a goroutine dump that read as
// a failure. Nothing in the repo ran or documented a working invocation.
func TestRaceRunsCarryATimeout(t *testing.T) {
	task := read(t, "Taskfile.yml")
	if !regexp.MustCompile(`(?m)^  test:race:\n`).MatchString(task) {
		t.Errorf("Taskfile.yml has no test:race task: the race run has no invocation that works")
	}
	guide := read(t, "docs/development-guide.md")
	if !strings.Contains(guide, "task test:race") {
		t.Errorf("docs/development-guide.md does not document task test:race")
	}

	// Wherever a file someone runs or follows names a race run, the same
	// command has a -timeout. Records of past runs (docs/verification,
	// docs/planning-artifacts) are history and are left as they were.
	n, without := raceRuns(t, root)
	for _, line := range without {
		t.Errorf("%s", line)
	}
	if n == 0 {
		t.Errorf("found no race invocation at all; the check is not reading the files that hold one")
	}
}

// raceRuns reads the tree at top for race-detector runs: how many it names,
// and each one that has no -timeout, as "file:line runs … : the line".
func raceRuns(t *testing.T, top string) (n int, without []string) {
	t.Helper()
	check := func(rel string) {
		if strings.HasPrefix(rel, "docs/verification/") || strings.HasPrefix(rel, "docs/planning-artifacts/") ||
			strings.HasPrefix(rel, "internal/repocheck/") {
			return
		}
		for i, line := range strings.Split(readIn(t, top, rel), "\n") {
			if !strings.Contains(line, "go test") || !strings.Contains(line, "-race") {
				continue
			}
			n++
			if !strings.Contains(line, "-timeout") {
				without = append(without, fmt.Sprintf("%s:%d runs the race detector without -timeout: %s", rel, i+1, strings.TrimSpace(line)))
			}
		}
	}
	walkTree(t, top, check, ".md", ".yml", ".yaml", ".sh", ".toml", ".go")
	return n, without
}

// Every whole-tree test run in CI and the Taskfile carries a -timeout
// (aria.fm-i24e.36): cmd/aria.fm takes about nine minutes without the race
// detector on this machine and more on CI's small shared runner, and go
// test's 10-minute default ended pipeline 3067905892's check job in a
// goroutine dump while a test was still drawing.
func TestWholeTreeTestRunsCarryATimeout(t *testing.T) {
	for _, rel := range []string{".gitlab-ci.yml", "Taskfile.yml"} {
		found := false
		for i, line := range strings.Split(read(t, rel), "\n") {
			code := strings.TrimSpace(line)
			if strings.HasPrefix(code, "#") || !strings.Contains(code, "go test") || !strings.Contains(code, "./...") {
				continue
			}
			found = true
			if !strings.Contains(code, "-timeout") {
				t.Errorf("%s:%d runs the whole tree's tests without -timeout: %s", rel, i+1, code)
			}
		}
		if !found {
			t.Errorf("%s runs no whole-tree go test; the check is not reading what runs the suite", rel)
		}
	}
	// And CI runs it on the desktop's runner, where it takes nine minutes,
	// not on a 2-vCPU shared one.
	ci := read(t, ".gitlab-ci.yml")
	start := strings.Index(ci, "\ncheck:\n")
	end := strings.Index(ci[start+1:], "\n  script:")
	if start < 0 || end < 0 || !strings.Contains(ci[start:start+1+end], "tags: [self-hosted]") {
		t.Errorf(".gitlab-ci.yml's check job does not ask for the self-hosted runner (tags: [self-hosted])")
	}
}

// The check job runs the suite once (aria.fm-i24e.37). check-coverage.sh
// used to run the whole of it again with -coverprofile right after go test
// had: eight more minutes for the same tests. go test now carries -cover,
// and the coverage gate reads that run's output.
func TestTheCheckJobRunsTheSuiteOnce(t *testing.T) {
	ci := read(t, ".gitlab-ci.yml")
	start := strings.Index(ci, "\ncheck:\n")
	if start < 0 {
		t.Fatal(".gitlab-ci.yml has no check job")
	}
	job := ci[start+1:]
	if end := regexp.MustCompile(`\n[a-z][a-z0-9_-]*:\n`).FindStringIndex(job); end != nil {
		job = job[:end[0]]
	}
	runs, coverRun := 0, ""
	for _, line := range strings.Split(job, "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "#") || !strings.Contains(code, "go test") || !strings.Contains(code, "./...") {
			continue
		}
		runs++
		if strings.Contains(code, "-cover") {
			coverRun = code
		}
	}
	if runs != 1 {
		t.Errorf("the check job runs the whole suite %d times; want once", runs)
	}
	if coverRun == "" {
		t.Errorf("the check job's go test carries no -cover, so the coverage gate would have to run the suite again")
	}
	if !strings.Contains(job, "scripts/check-coverage.sh --from-log ") {
		t.Errorf("the check job's coverage gate does not read go test's run (scripts/check-coverage.sh --from-log <log>): it runs the suite a second time")
	}
}
