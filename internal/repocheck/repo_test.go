package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// root is the repository's top, from this package's directory, which is
// where go test runs a package's tests.
const root = "../.."

// read returns a repo file's text.
func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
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

// skipDir names the directories no check walks into: git's, build output,
// and the scratch directories info/exclude keeps out of the tree.
func skipDir(name string) bool {
	switch name {
	case ".git", ".beads", ".claude", ".qa-fix", ".qa-sweep", "node_modules", "dist", "build", "artifacts":
		return true
	}
	return false
}

// walk calls fn with the repo-relative path of every regular file whose name
// ends in one of exts.
func walk(t *testing.T, fn func(rel string), exts ...string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		for _, ext := range exts {
			if strings.HasSuffix(d.Name(), ext) {
				rel, err := filepath.Rel(root, p)
				if err != nil {
					return err
				}
				fn(filepath.ToSlash(rel))
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
