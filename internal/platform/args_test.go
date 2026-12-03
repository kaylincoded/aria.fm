package platform

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"aria.fm/app"
)

// An option the app doesn't know is not fatal. main parsed with the flag
// package's default set, which prints "flag provided but not defined" and
// exits with status 2 before a window opens: a launcher or script carried
// over from the Electron build with Chromium switches (the packages keep the
// `aria` command for exactly those) started nothing, silently from a desktop
// entry; and `aria-fm --version`, which the bug template asks for, was one
// of them (aria.fm-i24e.19.51).
func TestUnknownOptionsAreNotFatal(t *testing.T) {
	for _, c := range []struct {
		name    string
		args    []string
		want    LaunchArgs
		ignored []string
	}{
		{"nothing", nil, LaunchArgs{}, nil},
		{"the fixture", []string{"-fixture"}, LaunchArgs{Fixture: true}, nil},
		{"two dashes", []string{"--fixture"}, LaunchArgs{Fixture: true}, nil},
		{"a value", []string{"--fixture=false"}, LaunchArgs{}, nil},
		{"a value that is no bool", []string{"--fixture=maybe"}, LaunchArgs{}, []string{"--fixture=maybe"}},
		{"Chromium switches", []string{"--ozone-platform-hint=auto", "--enable-features=WaylandWindowDecorations", "--no-sandbox"},
			LaunchArgs{}, []string{"--ozone-platform-hint=auto", "--enable-features=WaylandWindowDecorations", "--no-sandbox"}},
		{"a switch beside ours", []string{"--enable-gpu", "-fixture"}, LaunchArgs{Fixture: true}, []string{"--enable-gpu"}},
		{"version", []string{"--version"}, LaunchArgs{version: true}, nil},
		{"version, one dash", []string{"-version"}, LaunchArgs{version: true}, nil},
		{"help", []string{"--help"}, LaunchArgs{help: true}, nil},
		{"help, short", []string{"-h"}, LaunchArgs{help: true}, nil},
		// What isn't an option is MyGo's: a second launch hands it to the
		// first instance.
		{"a positional argument", []string{"a-file.mp3", "-fixture"}, LaunchArgs{Fixture: true}, nil},
		{"after --", []string{"--", "--fixture"}, LaunchArgs{}, nil},
		{"a lone dash", []string{"-"}, LaunchArgs{}, nil},
	} {
		got := ParseArgs(c.args)
		if !slices.Equal(got.Ignored, c.ignored) {
			t.Errorf("%s: ignored %q, want %q", c.name, got.Ignored, c.ignored)
		}
		got.Ignored = nil
		if !slices.Equal([]bool{got.Fixture, got.version, got.help}, []bool{c.want.Fixture, c.want.version, c.want.help}) {
			t.Errorf("%s: parsed %+v, want %+v", c.name, got, c.want)
		}
	}
}

// --version prints the version and nothing else happens; so does --help
// with the options there are.
func TestVersionAndHelpAnswerWithoutAWindow(t *testing.T) {
	var out bytes.Buffer
	if !AnswerArgs(ParseArgs([]string{"--version"}), &out) {
		t.Error("--version went on to start the app")
	}
	if got, want := out.String(), "aria.fm "+app.Version()+"\n"; got != want {
		t.Errorf("--version printed %q, want %q", got, want)
	}
	out.Reset()
	if !AnswerArgs(ParseArgs([]string{"-h"}), &out) {
		t.Error("-h went on to start the app")
	}
	for _, want := range []string{"aria.fm " + app.Version(), "--fixture", "--version"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("--help lacks %q:\n%s", want, out.String())
		}
	}
	out.Reset()
	if AnswerArgs(ParseArgs([]string{"--ozone-platform-hint=auto"}), &out) || out.Len() != 0 {
		t.Errorf("an unknown option stopped the app from starting (printed %q)", out.String())
	}
}
