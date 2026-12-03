package main

import (
	"strings"
	"testing"

	"aria.fm/internal/srctest"
)

// bootstrap runs the steps in order: the backend before the window, the
// window before anything that updates it, and the fixture never builds
// the live backend.
func TestBootstrapRunsItsStepsInOrder(t *testing.T) {
	b := srctest.FuncSource(t, "bootstrap.go", "bootstrap")
	fixture, live := strings.Index(b, "OpenFixture(front)"), strings.Index(b, "OpenLive(ctx, front)")
	show, start := strings.Index(b, "Show(front, s)"), strings.Index(b, "StartBackend(ctx, a, s, front, rigEvents)")
	if fixture < 0 || live < 0 || show < 0 || start < 0 || live > show || show > start {
		t.Errorf("bootstrap's steps: OpenFixture %d, OpenLive %d, Show %d, StartBackend %d", fixture, live, show, start)
	}
	if !strings.Contains(b, "if args.Fixture {") {
		t.Error("bootstrap no longer branches on -fixture")
	}
	main := srctest.FuncSource(t, "main.go", "main")
	if !strings.Contains(main, "mygo.App.WhenReady(func() { bootstrap(args) })") {
		t.Error("main does not hand MyGo's ready to bootstrap")
	}
	if fx := srctest.FuncSource(t, "../../internal/window/open.go", "OpenFixture"); strings.Contains(fx, "boot.Open(") {
		t.Error("the fixture builds the live backend")
	}
}
