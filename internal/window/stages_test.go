package window

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The stages' look (stages.go): what the app wears before anyone is signed
// in. App.tsx applies the stored theme on mount (216-227), binds the zoom
// chords "outside the signed-in keymap so it works on the sign-in stage"
// (465-490) and renders <ZoomHud /> on both stages (572-590).

// shellOverBackend is newTestShell over a backend of the test's own. before
// runs after the fixture is loaded and before the first frame.
func shellOverBackend(t *testing.T, b Backend, w, h int, before func(s *Shell)) (*Shell, *ui.Tester) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, w, h)
	s.post(s.act(func() {
		loadFixture(s, start, false)
		if before != nil {
			before(s)
		}
	}))
	settle(tt)
	checksReactivity(t, tt)
	return s, tt
}

// fixtureWithTheme is a fixture whose settings.json stores ref.
func fixtureWithTheme(ref string) *fixture {
	f := newFixture()
	f.GetSettings()
	f.settings.UI.Theme = ref
	return f
}

func hexOf(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// The stage a window can open on, and the text that says so.
var stageCases = []struct {
	name, shows string
	enter       func(s *Shell)
}{
	{"sign-in", signInHeadline, func(s *Shell) { s.acct.signedIn = false }},
}

func TestStoredThemeAppliesOnTheStages(t *testing.T) {
	want := resolveTheme("builtin:nord", resolveContext{}).application.k.Background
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
			if s.k.Background != want {
				t.Errorf("the %s stage is drawn on %s (aria.fm's own ground); the stored theme is Nord, %s: App.tsx applies ui.theme on mount, signed in or not",
					st.name, hexOf(s.k.Background), hexOf(want))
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
			s, tt := shellOverBackend(t, newFixture(), 1280, 800, func(s *Shell) {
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
	s, tt := shellOverBackend(t, newFixture(), 1280, 800, func(s *Shell) { s.acct.signedIn = false })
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
	s.post(func() {
		s.applyTheme("builtin:nord")
		s.touch()
	})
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
			got, before, want, hexOf(s.k.Background))
	}
	if want == before {
		t.Fatalf("the corner did not move with the palette at all (%s): the test reads the wrong pixel", want)
	}
}

// SignInStage.tsx's headline is clamp(30px, 3.9vw, 50px) in a max-w-[46ch]
// column, text-balance. It is 9.23 times its size wide and the column is
// 460, so it fits up to 49.83px, a window of 1277. At the window's default
// 1280 it is 49.92px and measures 460.86: it does not fit, and Chromium
// wraps and balances it onto two lines, "Bring your" over the rest, as it
// does at every width from there up. The engine's line breaker gives a line some
// slack past its measure, and at 1278 to 1281 the headline stayed on one
// line (aria.fm-i24e.19.50).
func TestSignInHeadlineWrapsAtTheDefaultWindow(t *testing.T) {
	for _, c := range []struct {
		w     int
		lines int
	}{
		// 1277 to 1279 are within half a pixel of the column either way,
		// closer than two text engines agree, and are left out.
		{1270, 1}, // 49.53px: 457.3 in 460
		{1280, 2}, // 49.92px: 460.86, as Chromium renders it
		{1281, 2}, // 49.96px: 461.2
		{1283, 2}, // 50px, the clamp's ceiling: 461.6
		{1600, 2},
	} {
		_, tt := shellOverBackend(t, newFixture(), c.w, 800, func(s *Shell) { s.acct.signedIn = false })
		box, ok := tt.Find(signInHeadline)
		if !ok {
			t.Fatalf("%d wide: no headline", c.w)
		}
		if c.w == 1280 {
			shot(t, tt, "stage-sign-in-headline-1280")
		}
		// A line is the font's own 1.2 here (MyGo sets no line shorter
		// than the font's ascent and descent), so 60 at 50px.
		size := clampF(30, 0.039*float32(c.w), 50)
		if lines := int(box.H/(1.2*size) + 0.5); lines != c.lines {
			t.Errorf("%d wide: the headline is %v tall at %.2fpx, %d lines, want %d", c.w, box.H, size, lines, c.lines)
		}
		// Balanced: two lines of near-equal length, not a full line and an
		// orphan, so the block is well under the column's 460.
		if c.lines == 2 && box.W > 330 {
			t.Errorf("%d wide: the wrapped headline is %v wide, not balanced", c.w, box.W)
		}
	}
}

// bareAria finds "aria" where the product's name, aria.fm, is meant: the
// word on its own, not followed by ".fm".
func bareAria(s string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], "aria")
		if j < 0 {
			return false
		}
		i += j
		before := i == 0 || !isWordByte(s[i-1])
		after := s[i+4:]
		if before && !strings.HasPrefix(after, ".fm") && (after == "" || !isWordByte(after[0])) {
			return true
		}
		i += 4
	}
}

func isWordByte(b byte) bool {
	return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// The product is aria.fm in everything a listener reads. The account-blocked
// prompt said "so aria can't stream on a Free account", carried over from
// App.tsx:1180 (aria.fm-i24e.19.50).
func TestAccountBlockedCopyNamesTheProduct(t *testing.T) {
	for _, state := range []string{sessionPremiumRequired, sessionNotRegistered} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.update(func() { s.acct.session = state })
		settle(tt)
		seen := false
		for _, text := range tt.Texts() {
			// The wordmark is two runs, "aria" and ".fm", side by side.
			if text == "aria" {
				continue
			}
			seen = seen || strings.Contains(text, "aria.fm")
			if bareAria(text) {
				t.Errorf("%s: %q says \"aria\" where the product is aria.fm", state, text)
			}
		}
		if !seen {
			t.Errorf("%s: the prompt never names aria.fm", state)
		}
		if state == sessionPremiumRequired && !tt.HasText("so aria.fm can't stream on a Free account") {
			t.Error("the Premium prompt does not say \"so aria.fm can't stream on a Free account\"")
		}
	}
}
