package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// funcSource is the source of the function name in file, for the tests
// that check what a startup step does and in what order (aria.fm-supe.4).
// It fails the test when the function is gone, so a rename can't turn a
// check into one that passes on nothing.
func funcSource(t *testing.T, file, name string) string {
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

// bootstrap runs the steps in order: the backend before the window, the
// window before anything that updates it, and the fixture never builds
// the live backend.
func TestBootstrapRunsItsStepsInOrder(t *testing.T) {
	b := funcSource(t, "bootstrap.go", "bootstrap")
	fixture, live := strings.Index(b, "openFixture(update)"), strings.Index(b, "openLive(ctx, update)")
	show, start := strings.Index(b, "showWindow(front, s)"), strings.Index(b, "startBackend(ctx, a, s, front, update, rigEvents)")
	if fixture < 0 || live < 0 || show < 0 || start < 0 || live > show || show > start {
		t.Errorf("bootstrap's steps: openFixture %d, openLive %d, showWindow %d, startBackend %d", fixture, live, show, start)
	}
	if !strings.Contains(b, "if args.Fixture {") {
		t.Error("bootstrap no longer branches on -fixture")
	}
	main := funcSource(t, "main.go", "main")
	if !strings.Contains(main, "mygo.App.WhenReady(func() { bootstrap(args) })") {
		t.Error("main does not hand MyGo's ready to bootstrap")
	}
	if fx := funcSource(t, "bootstrap.go", "openFixture"); strings.Contains(fx, "boot.Open(") {
		t.Error("the fixture builds the live backend")
	}
}
