package repocheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The checks walked the working directory, skipping a fixed list of
// directory names. Whatever else a checkout had lying in it was read as the
// repository: after scripts/ci-local.sh, .gitlab-ci-local/builds/ holds a
// copy of the tree, and TestRaceRunsCarryATimeout failed on a planning
// document in that copy, whose path no longer began with the prefix that
// excuses the records (aria.fm-i24e.33). The walk reads what git reads:
// what is tracked, and what is new and not ignored. These build a
// repository in a temp directory; nothing is created in this one.

// tempRepo is a git repository in a temp directory, with files (path to
// content) written and, for those named in tracked, added to the index.
// ignore is its .gitignore, exclude its info/exclude.
func tempRepo(t *testing.T, ignore, exclude string, files map[string]string, tracked ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git here")
	}
	top := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", top}, args...)...)
		// Nothing of the machine's git configuration, or of a git command
		// this test may be running under.
		cmd.Env = append(withoutGitEnv(os.Environ()), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "-q")
	files[".gitignore"] = ignore
	for rel, body := range files {
		p := filepath.Join(top, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(top, ".git", "info", "exclude"), []byte(exclude), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(tracked) > 0 {
		git(append([]string{"add", "--"}, tracked...)...)
	}
	return top
}

func walked(t *testing.T, top string, exts ...string) []string {
	t.Helper()
	var got []string
	walkTree(t, top, func(rel string) { got = append(got, rel) }, exts...)
	return got
}

func TestTheWalkReadsWhatGitDoes(t *testing.T) {
	top := tempRepo(t, ".gitlab-ci-local/\n/dist/\nleftovers/\n", ".qa-fix/\n", map[string]string{
		"README.md":       "tracked",
		"docs/guide.md":   "tracked",
		"docs/gone.md":    "tracked, then deleted from the checkout",
		"docs/new.md":     "new, not yet added, not ignored",
		"docs/notes.txt":  "another extension",
		"cmd/x/main.go":   "package main\n",
		"build/config.md": "a tracked file in a directory the old list skipped by name",
		// What a checkout accumulates.
		".gitlab-ci-local/builds/.docker/docs/planning-artifacts/plan.md": "a copy made by ci-local",
		".gitlab-ci-local/builds/.docker/README.md":                       "a copy made by ci-local",
		".qa-fix/REPORT.md":   "scratch, kept out by info/exclude",
		"dist/notes.md":       "build output",
		"leftovers/draft.md":  "ignored, under a name no list knew",
		"docs/leftovers/x.md": "ignored at any depth",
	}, "README.md", "docs/guide.md", "docs/gone.md", "cmd/x/main.go", "build/config.md")
	if err := os.Remove(filepath.Join(top, "docs", "gone.md")); err != nil {
		t.Fatal(err)
	}
	// Not a regular file: a link is not read, as before.
	if err := os.Symlink("guide.md", filepath.Join(top, "docs", "link.md")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}

	want := []string{"README.md", "build/config.md", "docs/guide.md", "docs/new.md"}
	if got := walked(t, top, ".md"); !slices.Equal(got, want) {
		t.Errorf("the walk read\n %q\nwant what git tracks and what is new and not ignored:\n %q", got, want)
	}
	if got := walked(t, top, ".go", ".txt"); !slices.Equal(got, []string{"cmd/x/main.go", "docs/notes.txt"}) {
		t.Errorf("with two extensions the walk read %q", got)
	}
}

// The failure itself: a planning document that names a race run with no
// -timeout, in the copy of the tree ci-local leaves behind.
func TestTheRaceCheckIgnoresWhatCILocalLeftBehind(t *testing.T) {
	const plan = "Then run `go test -race ./...` and wait.\n"
	top := tempRepo(t, ".gitlab-ci-local/\n", "", map[string]string{
		"docs/development-guide.md":                                       "Run `go test -race -timeout 60m ./...`.\n",
		"docs/planning-artifacts/plan.md":                                 plan,
		".gitlab-ci-local/builds/.docker/docs/planning-artifacts/plan.md": plan,
		".gitlab-ci-local/builds/.docker/docs/development-guide.md":       "Run `go test -race -timeout 60m ./...`.\n",
	}, "docs/development-guide.md", "docs/planning-artifacts/plan.md")
	n, without := raceRuns(t, top)
	for _, line := range without {
		t.Errorf("the race check failed on a file that is not the repository's: %s", line)
	}
	if n != 1 {
		t.Errorf("the check counted %d race runs, want the guide's one", n)
	}
}

// Where git cannot say (no git, a tree that is not a checkout of its own:
// an exported archive, a copy inside another repository), the directory is
// walked, without the directories known to hold no source.
func TestTheWalkWithoutGit(t *testing.T) {
	top := t.TempDir()
	for _, rel := range []string{
		"README.md", "docs/guide.md",
		".git/description.md", ".gitlab-ci-local/builds/.docker/README.md", ".qa-fix/REPORT.md",
		"dist/notes.md", "node_modules/pkg/README.md",
	} {
		p := filepath.Join(top, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gitFiles(top); err == nil {
		t.Skip("the temp directory is itself a git checkout; nothing to fall back from")
	}
	if got := walked(t, top, ".md"); !slices.Equal(got, []string{"README.md", "docs/guide.md"}) {
		t.Errorf("without git the walk read %q", got)
	}
}

// A directory inside a checkout is not a checkout of its own: git would
// answer for the outer one, and say that nothing under an ignored directory
// is its. That is the copy ci-local's container sees.
func TestACopyInsideAnotherCheckoutIsWalked(t *testing.T) {
	outer := tempRepo(t, "copy/\n", "", map[string]string{
		"README.md":          "the outer repository's",
		"copy/README.md":     "the copy's",
		"copy/docs/guide.md": "the copy's",
	}, "README.md")
	if got := walked(t, filepath.Join(outer, "copy"), ".md"); !slices.Equal(got, []string{"README.md", "docs/guide.md"}) {
		t.Errorf("the walk of a copy inside another checkout read %q, want its two files", got)
	}
}
