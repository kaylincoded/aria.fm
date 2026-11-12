package repocheck

import (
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
	n := 0
	check := func(rel string) {
		if strings.HasPrefix(rel, "docs/verification/") || strings.HasPrefix(rel, "docs/planning-artifacts/") ||
			strings.HasPrefix(rel, "internal/repocheck/") {
			return
		}
		for i, line := range strings.Split(read(t, rel), "\n") {
			if !strings.Contains(line, "go test") || !strings.Contains(line, "-race") {
				continue
			}
			n++
			if !strings.Contains(line, "-timeout") {
				t.Errorf("%s:%d runs the race detector without -timeout: %s", rel, i+1, strings.TrimSpace(line))
			}
		}
	}
	walk(t, check, ".md", ".yml", ".yaml", ".sh", ".toml", ".go")
	if n == 0 {
		t.Errorf("found no race invocation at all; the check is not reading the files that hold one")
	}
}
