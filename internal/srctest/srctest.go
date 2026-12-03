// Package srctest reads Go source for the tests that hold how code is
// wired: which call comes before which, what a step does and does not do
// (aria.fm-supe.4, aria.fm-supe.8.2). It parses rather than searches the
// file as text, so a function is found by name, whole.
package srctest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
)

// FuncSource is the source of the top-level function name in file. It
// fails the test when the function is gone, so a rename can't turn a check
// into one that passes on nothing.
func FuncSource(t testing.TB, file, name string) string {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), file, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
			return string(src[fn.Pos()-1 : fn.End()-1])
		}
	}
	t.Fatalf("%s has no func %s", file, name)
	return ""
}
