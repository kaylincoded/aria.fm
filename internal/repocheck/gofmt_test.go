package repocheck

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"testing"
)

// Every Go file is gofmt's output (aria.fm-i24e.19.52). `gofmt -l .` is in
// the porting rules and nothing ran it: two files in internal/signinproof
// had drifted, so every agent's "gofmt -l is clean" check began red.
func TestEveryGoFileIsGofmted(t *testing.T) {
	n := 0
	walk(t, func(rel string) {
		n++
		src, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		out, err := format.Source(src)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return
		}
		if !bytes.Equal(src, out) {
			t.Errorf("%s is not gofmt'ed: run gofmt -w %s", rel, rel)
		}
	}, ".go")
	if n < 100 {
		t.Fatalf("walked %d Go files; the walk is not reaching the tree", n)
	}
}
