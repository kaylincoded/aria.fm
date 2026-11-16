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
			runner := strings.Contains(line, shardRunner)
			if !strings.Contains(line, "-race") || !strings.Contains(line, "go test") && !runner {
				continue
			}
			n++
			// The shard runner gives every run it makes a -timeout
			// (TestTheShardRunnerTimesOut).
			if !runner && !strings.Contains(line, "-timeout") {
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
			if strings.HasPrefix(code, "#") || !runsSuite(code) {
				continue
			}
			found = true
			if !strings.Contains(code, shardRunner) && !strings.Contains(code, "-timeout") {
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
		if strings.HasPrefix(code, "#") || !runsSuite(code) {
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

// shardRunner runs the whole tree's tests with cmd/aria.fm's split over
// processes (aria.fm-l2vf, aria.fm-2uga): go test for every other package,
// the package's own test binary for it. CI and the Taskfile run the suite
// through it.
const shardRunner = "scripts/go-test-shards.sh"

// runsSuite tells whether a line of CI or the Taskfile runs the whole
// tree's tests: go test over ./..., or the shard runner.
func runsSuite(code string) bool {
	return strings.Contains(code, "go test") && strings.Contains(code, "./...") || strings.Contains(code, shardRunner)
}

// The shard runner carries the -timeout the lines that call it don't: every
// go test it runs, and every process of cmd/aria.fm's binary, under one
// limit, TEST_TIMEOUT or 40 minutes, never go test's 10-minute default
// (aria.fm-i24e.36, aria.fm-2uga).
func TestTheShardRunnerTimesOut(t *testing.T) {
	script := read(t, shardRunner)
	if !regexp.MustCompile(`(?m)^timeout=\$\{TEST_TIMEOUT:-[0-9]+m\}$`).MatchString(script) {
		t.Errorf("%s sets no default timeout (timeout=${TEST_TIMEOUT:-40m})", shardRunner)
	}
	runs := 0
	for i, line := range strings.Split(script, "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(code, "go test ") && !strings.Contains(code, " -c "):
			runs++
			if !strings.Contains(code, `-timeout "$timeout"`) {
				t.Errorf("%s:%d runs go test without -timeout \"$timeout\": %s", shardRunner, i+1, code)
			}
		case strings.Contains(code, `"$tmp/aria.fm.test"`) && strings.Contains(code, "-test.run"):
			runs++
			if !strings.Contains(code, `-test.timeout "$timeout"`) {
				t.Errorf("%s:%d runs the test binary without -test.timeout \"$timeout\": %s", shardRunner, i+1, code)
			}
		}
	}
	if runs < 2 {
		t.Errorf("%s: found %d test runs, want go test's and the test binary's; the check is not reading what runs them", shardRunner, runs)
	}
}
