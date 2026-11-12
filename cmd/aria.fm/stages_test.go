package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The stages' look (stages.go): what the app wears before anyone is signed
// in. App.tsx applies the stored theme on mount (216-227), binds the zoom
// chords "outside the signed-in keymap so it works on the sign-in stage"
// (465-490) and renders <ZoomHud /> on both stages (572-590).

// shellOverBackend is newTestShell over a backend of the test's own. before
// runs after the fixture is loaded and before the first frame.
func shellOverBackend(t *testing.T, b Backend, w, h int, before func(s *shell)) (*shell, *ui.Tester) {
	t.Helper()
	registerFonts()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	tt := ui.NewTester(s.view, w, h)
	loadFixture(s, tt.Now(), false)
	if before != nil {
		before(s)
	}
	settle(tt)
	return s, tt
}

// fixtureWithTheme is a fixture whose settings.json stores ref.
func fixtureWithTheme(ref string) *fixture {
	f := newFixture()
	f.GetSettings()
	f.settings.UI.Theme = ref
	return f
}

func hexOf(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// The two stages a window can open on, and the text that says which.
var stageCases = []struct {
	name, shows string
	enter       func(s *shell)
}{
	{"sign-in", signInHeadline, func(s *shell) { s.acct.signedIn = false }},
	{"credential", "This window isn't connected to aria.fm.", func(s *shell) { s.conn.unauthorized = true }},
}

func TestStoredThemeAppliesOnTheStages(t *testing.T) {
	want := resolveTheme("builtin:nord", resolveContext{}).application.k.background
	for _, st := range stageCases {
		t.Run(st.name, func(t *testing.T) {
			s, tt := shellOverBackend(t, fixtureWithTheme("builtin:nord"), 1280, 800, st.enter)
			if !tt.HasText(st.shows) {
				t.Fatalf("not on the %s stage: %q", st.name, tt.Texts())
			}
			shot(t, tt, "stage-"+st.name+"-stored-nord")
			if !s.theme().booted {
				t.Errorf("the stored theme was never read on the %s stage", st.name)
			}
			if s.k.background != want {
				t.Errorf("the %s stage is drawn on %s (aria.fm's own ground); the stored theme is Nord, %s: App.tsx applies ui.theme on mount, signed in or not",
					st.name, hexOf(s.k.background), hexOf(want))
			}
			// The window itself, not only the tokens: the top left corner
			// is the band's ground, clear of the light's glows.
			px := tt.Image().RGBAAt(4, 4)
			if got := fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B); got != hexOf(want) {
				t.Errorf("the %s stage's corner is painted %s, want Nord's %s", st.name, got, hexOf(want))
			}
		})
	}
}

func TestStoredZoomAppliesOnTheStages(t *testing.T) {
	for _, st := range stageCases {
		t.Run(st.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ui.json")
			if err := os.WriteFile(path, []byte(`{"zoom":1.25}`), 0o644); err != nil {
				t.Fatal(err)
			}
			s, tt := shellOverBackend(t, newFixture(), 1280, 800, func(s *shell) {
				st.enter(s)
				s.uiPrefs = loadUIPrefs(path)
				s.applyUIPrefs()
			})
			if !tt.HasText(st.shows) {
				t.Fatalf("not on the %s stage: %q", st.name, tt.Texts())
			}
			z := s.zoom()
			if z.factor != 1.25 {
				t.Fatalf("the stored scale was not read: %v", z.factor)
			}
			shot(t, tt, "stage-"+st.name+"-stored-zoom-125")
			if z.applied != 1.25 {
				t.Errorf("the stored 125%% scale is not applied on the %s stage (window at %v): it jumps when sign-in lands", st.name, z.applied)
			}
			// The window itself, not only the bookkeeping: at 125% the stage
			// is laid out in a window 1/1.25 the size, so its text has moved.
			_, plain := shellOverBackend(t, newFixture(), 1280, 800, st.enter)
			at100, _ := plain.Find(st.shows)
			if at125, _ := tt.Find(st.shows); at125 == at100 {
				t.Errorf("the %s stage's text sits at %v, where it sits at 100%%", st.name, at125)
			}
			// The boot read is silent: no readout for a scale nobody just
			// changed (aria.fm-js84).
			if tt.HasText("Scale:") {
				t.Errorf("the zoom readout shows at boot on the %s stage", st.name)
			}
		})
	}
}

func TestZoomChordsWorkOnTheStages(t *testing.T) {
	for _, st := range stageCases {
		t.Run(st.name, func(t *testing.T) {
			s, tt := shellOverBackend(t, newFixture(), 1280, 800, st.enter)
			if !tt.HasText(st.shows) {
				t.Fatalf("not on the %s stage: %q", st.name, tt.Texts())
			}
			tt.Key(ui.Cmd, ui.KeyEqual)
			settle(tt)
			z := s.zoom()
			if z.factor != 1.1 {
				t.Errorf("mod+= on the %s stage left the scale at %v; App.tsx binds the chords outside the signed-in keymap (1.1)", st.name, z.factor)
			}
			if z.applied != z.factor {
				t.Errorf("the window is at %v, the scale at %v", z.applied, z.factor)
			}
			if !tt.HasText("Scale:") || !tt.HasText("110%") {
				t.Errorf("no zoom readout on the %s stage; both stages render <ZoomHud />: %q", st.name, tt.Texts())
			}
			shot(t, tt, "stage-"+st.name+"-zoom-hud")
			tt.Key(ui.Cmd, ui.KeyMinus)
			tt.Key(ui.Cmd, ui.KeyMinus)
			settle(tt)
			if z.factor != 0.9 {
				t.Errorf("mod+- twice from 110%% left the scale at %v, want 0.9", z.factor)
			}
			tt.Key(ui.Cmd, ui.Key0)
			settle(tt)
			if z.factor != 1 {
				t.Errorf("mod+0 left the scale at %v", z.factor)
			}
			// The shell's own keymap stays off the signed-out stage.
			if tt.Key(ui.Cmd, ui.KeyComma); st.name == "sign-in" {
				settle(tt)
				if s.preferencesOpen {
					t.Errorf("mod+, opened Preferences on the %s stage", st.name)
				}
			}
		})
	}
}

// .signin-light is painted from the palette's background and primary, so a
// stage drawn again at the same size under another palette must not wear
// the first one's vignette.
func TestSignInLightFollowsThePalette(t *testing.T) {
	s, tt := shellOverBackend(t, newFixture(), 1280, 800, func(s *shell) { s.acct.signedIn = false })
	if !tt.HasText(signInHeadline) {
		t.Fatal("not on the sign-in stage")
	}
	// The bottom right corner is where the vignette has closed in: the
	// light's bitmap is all that paints it.
	corner := func() string {
		px := tt.Image().RGBAAt(1275, 795)
		return fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B)
	}
	before := corner()
	s.applyTheme("builtin:nord")
	tt.Frame()
	shot(t, tt, "stage-sign-in-light-after-theme-change")
	got := corner()
	// The same frame with the bitmap rebuilt for the palette in use.
	signInLightKey = ""
	tt.Frame()
	shot(t, tt, "stage-sign-in-light-rebuilt")
	want := corner()
	if got != want {
		t.Errorf("after a theme change the stage's corner is %s (it was %s under aria.fm's palette); rebuilt for Nord it is %s, on a ground of %s",
			got, before, want, hexOf(s.k.background))
	}
	if want == before {
		t.Fatalf("the corner did not move with the palette at all (%s): the test reads the wrong pixel", want)
	}
}
