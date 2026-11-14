package repocheck

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// root is the repository's top, from this package's directory, which is
// where go test runs a package's tests.
const root = "../.."

// read returns a repo file's text.
func read(t *testing.T, rel string) string {
	t.Helper()
	return readIn(t, root, rel)
}

// readIn is read for the tree at top.
func readIn(t *testing.T, top, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(top, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// exists reports whether a repo path is there.
func exists(rel string) bool {
	_, err := os.Stat(filepath.Join(root, rel))
	return err == nil
}

// The checks read the repository's files, and "the repository's" is git's
// answer, not the directory's: a checkout accumulates build output, scratch
// directories and, after scripts/ci-local.sh, a whole copy of the tree under
// .gitlab-ci-local/builds, and a walk of the directory read all of it as
// source (aria.fm-i24e.33). So the same commit gives the same result in
// every checkout, whatever else lies in it.

// gitFiles lists, relative to top with forward slashes, the files of the git
// work tree whose top is top: what is tracked, and what is new and not
// ignored (.gitignore, info/exclude and the user's excludes file, as git
// status reads them), so a file is checked before it is first committed. An
// error when git cannot say: there is no git, or top is not the top of a
// work tree of its own.
func gitFiles(top string) ([]string, error) {
	abs, err := filepath.Abs(top)
	if err != nil {
		return nil, err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return nil, err
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", abs}, args...)...)
		cmd.Env = withoutGitEnv(os.Environ())
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w", args[0], err)
		}
		return string(out), nil
	}
	out, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	// Inside someone else's work tree git would answer for that one, and
	// for a copy lying in an ignored directory the answer is "nothing".
	if gitTop, err := filepath.EvalSymlinks(filepath.FromSlash(strings.TrimSpace(out))); err != nil || gitTop != abs {
		return nil, fmt.Errorf("%s is not the top of a git work tree (git says %s)", abs, strings.TrimSpace(out))
	}
	if out, err = git("ls-files", "-z", "--cached", "--others", "--exclude-standard"); err != nil {
		return nil, err
	}
	files := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	slices.Sort(files)
	// An unmerged path is listed once per stage.
	return slices.Compact(files), nil
}

// withoutGitEnv is env without the variables git exports to what it runs
// (GIT_DIR, GIT_INDEX_FILE, GIT_WORK_TREE and the rest). Under a hook or a
// rebase --exec they would point a git command started here at the
// repository git itself was called in, whatever -C says.
func withoutGitEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
}

// skipDir names the directories the fallback walk stays out of: git's,
// build output, and the scratch directories a checkout of this repository
// is known to grow. Only where git cannot be asked.
func skipDir(name string) bool {
	switch name {
	case ".git", ".beads", ".claude", ".qa-fix", ".qa-sweep", ".gitlab-ci-local", "node_modules", "dist", "build", "artifacts":
		return true
	}
	return false
}

// dirFiles is gitFiles for a tree git cannot answer for: every file under
// top outside skipDir's directories.
func dirFiles(top string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != top && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(top, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}

// walk calls fn with the repo-relative path of every regular file of the
// repository whose name ends in one of exts, in path order.
func walk(t *testing.T, fn func(rel string), exts ...string) {
	t.Helper()
	walkTree(t, root, fn, exts...)
}

// walkTree is walk for the tree at top.
func walkTree(t *testing.T, top string, fn func(rel string), exts ...string) {
	t.Helper()
	files, err := gitFiles(top)
	if err != nil {
		t.Logf("walking %s as a directory: %v", top, err)
		if files, err = dirFiles(top); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range files {
		if !slices.ContainsFunc(exts, func(ext string) bool { return strings.HasSuffix(rel, ext) }) {
			continue
		}
		// Tracked and deleted from the checkout, or not a regular file
		// (a link, a submodule's directory): nothing to read.
		if fi, err := os.Lstat(filepath.Join(top, filepath.FromSlash(rel))); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		fn(rel)
	}
}
