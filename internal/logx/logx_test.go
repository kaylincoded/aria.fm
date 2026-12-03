package logx

import (
	"bytes"
	"errors"
	"log"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// install captures every line for the test and puts the old output back.
func install(t *testing.T, spec string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	restore, err := Install(&buf, spec)
	if err != nil {
		t.Fatalf("Install(%q): %v", spec, err)
	}
	t.Cleanup(restore)
	return &buf
}

var stamp = regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3} `)

func TestALineReadsTimeLevelAreaMessageAttrs(t *testing.T) {
	buf := install(t, "")
	Area("playback").Warn("snapshot failed", "err", errors.New("unexpected EOF"), "ms", 1200)
	line := buf.String()
	if !stamp.MatchString(line) {
		t.Fatalf("no timestamp first: %q", line)
	}
	got := stamp.ReplaceAllString(line, "")
	want := "WARN  playback  snapshot failed  err=\"unexpected EOF\" ms=1200\n"
	if got != want {
		t.Errorf("line\n got %q\nwant %q", got, want)
	}
}

func TestDefaultLevelHidesDebugEverywhere(t *testing.T) {
	buf := install(t, "")
	Area("playback").Debug("tick")
	Area("reach").Info("online")
	if s := buf.String(); strings.Contains(s, "tick") || !strings.Contains(s, "online") {
		t.Errorf("info default: %q", s)
	}
}

// The point of areas: one turned up, the rest left alone.
func TestAnAreaOverrideTurnsUpOnlyThatArea(t *testing.T) {
	buf := install(t, "warn,playback=debug")
	Area("playback").Debug("playback detail")
	Area("reach").Info("reach chatter")
	Area("reach").Warn("reach trouble")
	s := buf.String()
	for _, want := range []string{"playback detail", "reach trouble"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %q", want, s)
		}
	}
	if strings.Contains(s, "reach chatter") {
		t.Errorf("reach logged info under warn: %q", s)
	}
}

// Area is called from package vars, before main installs anything: the
// logger must find the output when it logs.
func TestAnAreaMadeBeforeInstallUsesTheInstalledOutput(t *testing.T) {
	early := Area("early")
	buf := install(t, "")
	early.Info("after install")
	if !strings.Contains(buf.String(), "early     after install") {
		t.Errorf("early area missed the installed output: %q", buf.String())
	}
}

// Code not yet moved to an area still lands, without a second timestamp.
func TestTheStandardLogPackageGoesThroughTheSameOutput(t *testing.T) {
	buf := install(t, "")
	log.Printf("aria.fm: SignIn succeeded")
	got := stamp.ReplaceAllString(buf.String(), "")
	if got != "INFO  aria.fm: SignIn succeeded\n" {
		t.Errorf("std log line: %q", got)
	}
}

func TestWithAndGroupsPrefixKeys(t *testing.T) {
	buf := install(t, "")
	Area("radio").With("seed", "track:1").WithGroup("station").Info("loaded", "tracks", 50)
	if !strings.HasSuffix(buf.String(), "loaded  seed=track:1 station.tracks=50\n") {
		t.Errorf("attrs: %q", buf.String())
	}
}

func TestAnAreaAttrRenamesTheArea(t *testing.T) {
	buf := install(t, "warn,mpris=debug")
	slog.Default().With("area", "mpris").Debug("seek")
	if !strings.Contains(buf.String(), "mpris     seek") {
		t.Errorf("area attr: %q", buf.String())
	}
}

func TestValuesQuoteOnlyWhenTheyWouldNotReadBack(t *testing.T) {
	buf := install(t, "")
	Area("a").Info("m", "plain", "abc", "space", "a b", "empty", "", "eq", "k=v")
	if !strings.HasSuffix(buf.String(), `m  plain=abc space="a b" empty="" eq="k=v"`+"\n") {
		t.Errorf("quoting: %q", buf.String())
	}
}

func TestParseLevels(t *testing.T) {
	for _, tc := range []struct {
		spec string
		want string
	}{
		{"", "info"},
		{"debug", "debug"},
		{"info,playback=debug", "info,playback=debug"},
		{" WARN , reach=Error ,playback=debug", "warn,playback=debug,reach=error"},
	} {
		l, err := ParseLevels(tc.spec)
		if err != nil {
			t.Errorf("ParseLevels(%q): %v", tc.spec, err)
			continue
		}
		if got := l.String(); got != tc.want {
			t.Errorf("ParseLevels(%q) = %q, want %q", tc.spec, got, tc.want)
		}
	}
}

// A typo must not silence the log: Install keeps info and says why.
func TestABadSpecKeepsInfoAndReportsIt(t *testing.T) {
	for _, spec := range []string{"loud", "playback=loud", "=debug"} {
		var buf bytes.Buffer
		restore, err := Install(&buf, spec)
		if err == nil {
			t.Errorf("Install(%q) took a bad spec", spec)
		}
		Area("x").Info("still here")
		restore()
		if !strings.Contains(buf.String(), "still here") {
			t.Errorf("Install(%q) lost info lines: %q", spec, buf.String())
		}
	}
}

func TestRestorePutsBackThePreviousOutput(t *testing.T) {
	outer := install(t, "")
	var inner bytes.Buffer
	restore, _ := Install(&inner, "")
	restore()
	Area("x").Info("after restore")
	if !strings.Contains(outer.String(), "after restore") || inner.Len() != 0 {
		t.Errorf("outer %q inner %q", outer.String(), inner.String())
	}
}

// Lines from many goroutines come out whole.
func TestConcurrentLinesDoNotInterleave(t *testing.T) {
	buf := install(t, "")
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() { Area("g").Info("line", "i", i) })
	}
	wg.Wait()
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != 50 {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		if !stamp.MatchString(l) || !strings.Contains(l, "g         line  i=") {
			t.Errorf("mangled line %q", l)
		}
	}
}

// A stack trace follows its line, indented, and is not escaped onto it.
func TestABlockFollowsTheLineIndented(t *testing.T) {
	buf := install(t, "")
	Area("ui").Error("panic in background", "panic", "boom", BlockKey, "goroutine 7 [running]:\nmain.f()\n\t/x/f.go:3\n")
	got := stamp.ReplaceAllString(buf.String(), "")
	want := "ERROR ui        panic in background  panic=boom\n    goroutine 7 [running]:\n    main.f()\n    \t/x/f.go:3\n"
	if got != want {
		t.Errorf("block\n got %q\nwant %q", got, want)
	}
}
