package window

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// Only aria.fm's own two themes wear color from the cover (aria.fm-kw5t.7).

// Every other theme, shipped, authored or the desktop's, keeps every one of
// its colors whatever plays, a song change included. It took the cover's hue
// for its ground, so a blue theme under a red cover was a dark red window
// with a blue theme's text.
func TestOtherThemesKeepTheirColorsUnderACover(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	mine, desktop := themeParityCustom("mine", "Mine", "#10141f"), themeParityCustom("kanso", "Kanso", "#090e13")
	poke(s, func() {
		s.theme().ctx = themeParityCustomCtx(mine)
		s.theme().ctx.omarchy = &desktop
	})
	refs := []string{"custom:mine", "omarchy"}
	for _, e := range theme.Catalog {
		refs = append(refs, "builtin:"+e.Doc.Slug)
	}
	t.Cleanup(func() { poke(s, func() { s.followDesktop(false) }) })
	for i, ref := range refs {
		edit(s, tt, func() { s.fadeTheme(ref) })
		tt.Advance(2 * themeFadeDur)
		settle(tt)
		want := resolveTheme(ref, s.theme().ctx).application.k
		if s.k != want {
			t.Errorf("%s under a cover has ground %v, playing row %v; its own are %v, %v", ref, s.k.Background, s.k.Playing, want.Background, want.Playing)
		}
		playCoverTrack(s, tt, &fixtureSongs[i%2*3])
		if s.theme().fade != nil {
			t.Errorf("%s: a song change started a fade", ref)
		}
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		if s.k != want {
			t.Errorf("%s changed color with the song", ref)
		}
	}
	// The song was followed all along: back on one of ours, the window wears
	// the cover playing now, not the one it last wore.
	playCoverTrack(s, tt, &fixtureSongs[0])
	for _, ref := range []string{nativeLightTheme, nativeTheme} {
		edit(s, tt, func() { s.fadeTheme(ref) })
		tt.Advance(2 * themeFadeDur)
		settle(tt)
		if want := coverWanted(t, s, coverURLOf(&fixtureSongs[0])); s.k != want || s.k == s.theme().base {
			t.Errorf("back on %s the ground is %v, want the cover's %v", ref, s.k.Background, want.Background)
		}
	}
}

// aria.fm (light) follows the song as the dark one does: the page moves with
// each cover, fades between two, and a gray cover leaves it as it is.
func TestAriaLightWearsTheCover(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	edit(s, tt, func() { s.fadeTheme(nativeLightTheme) })
	tt.Advance(2 * themeFadeDur)
	settle(tt)
	grounds := map[string]bool{}
	for _, i := range []int{3, 0, 2} {
		playCoverTrack(s, tt, &fixtureSongs[i])
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		if want := coverWanted(t, s, coverURLOf(&fixtureSongs[i])); s.k != want {
			t.Fatalf("playing %s the ground is %v, want %v", fixtureSongs[i].Name, s.k.Background, want.Background)
		}
		if s.k.Primary != theme.AriaLightTokens.Primary {
			t.Errorf("the cover took the rose: %v", s.k.Primary)
		}
		grounds[hexOf(s.k.Background)] = true
		shot(t, tt, "cover-light-"+fixtureSongs[i].Name)
	}
	if len(grounds) != 3 {
		t.Errorf("three covers gave the grounds %v", grounds)
	}
	const url = "fixture:cover:gray"
	poke(s, func() { s.art.putImage(url, grayCover()) })
	gray := fixtureSongs[0]
	gray.Album.Images = []types.Image{{URL: url}}
	playCoverTrack(s, tt, &gray)
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if s.k != theme.AriaLightTokens {
		t.Errorf("a gray cover tinted the page: %v", s.k.Background)
	}
}

// The switch is disabled under a theme that takes nothing from the cover: it
// shows off, a press and the keyboard do nothing, and the row says which
// themes it works with. The choice itself is kept, and shows again with a
// theme it applies to, picked in the same dialog.
func TestCoverColorSwitchIsForOurThemesOnly(t *testing.T) {
	s, tt, calls := coverShell(t, 1280, 800)
	edit(s, tt, func() { s.prefs().tab = "appearance"; s.preferencesOpen = true })
	settle(tt)
	pick := func(name, ref string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		if got := next(t, calls); got != "set-theme:"+ref {
			t.Fatalf("picking %s called %q", name, got)
		}
		tt.Advance(2 * coverFadeDur)
		settle(tt)
	}
	enabled := func() bool {
		t.Helper()
		a, ok := tt.AccessNamed(coverColorTitle)
		for _, n := range tt.AccessAll() {
			if n.Name == coverColorTitle && n.Role == ui.RoleButton {
				a, ok = n, true
			}
		}
		if !ok {
			t.Fatalf("no switch named %q", coverColorTitle)
		}
		return !a.Disabled
	}
	drain(calls)
	if !enabled() || !tt.HasText(coverColorDesc) {
		t.Errorf("on aria.fm the switch is not offered: %q", tt.Texts())
	}

	pick("Nord", "builtin:nord")
	shot(t, tt, "cover-prefs-disabled-1280")
	if enabled() || !tt.HasText(coverColorDescOff) || tt.HasText(coverColorDesc) {
		t.Errorf("on Nord the switch is still offered: %q", tt.Texts())
	}
	clickToggle(t, tt, 1280, coverColorTitle)
	settle(tt)
	select {
	case got := <-calls:
		t.Errorf("a press on the disabled switch called %q", got)
	case <-time.After(100 * time.Millisecond):
	}
	if s.b.(*fixture).settings.UI.CoverColorOff || s.cover().off {
		t.Error("the choice was lost with the theme")
	}

	pick("aria.fm (light)", nativeLightTheme)
	shot(t, tt, "cover-prefs-light-1280")
	if !enabled() || !tt.HasText(coverColorDesc) {
		t.Errorf("on aria.fm (light) the switch is not offered: %q", tt.Texts())
	}
	if want := coverWanted(t, s, coverURLOf(&fixtureSongs[3])); s.k != want {
		t.Errorf("aria.fm (light) wears %v, want the cover's %v", s.k.Background, want.Background)
	}
	// Turned off here, it is off for good: another theme and back finds it so.
	clickToggle(t, tt, 1280, coverColorTitle)
	if got := next(t, calls); got != "set-cover-color:off" {
		t.Fatalf("the switch called %q", got)
	}
	pick("Nord", "builtin:nord")
	pick("aria.fm (light)", nativeLightTheme)
	if s.k != theme.AriaLightTokens || !s.cover().off {
		t.Errorf("turned off, aria.fm (light) wears %v", s.k.Background)
	}
}

// A window opened on aria.fm (light) opens on it: no black first frame.
func TestFirstFrameWearsAriaLight(t *testing.T) {
	s, tt := firstFrame(t, ariaLightBackend{newFixture()})
	shot(t, tt, "first-frame-aria-light")
	want := hexOf(theme.AriaLightTokens.Background)
	if got := windowGround(s); got != want || s.theme().mode != "light" || s.theme().fallback != "" {
		t.Errorf("the window is made on %s (%s, %q), want %s", got, s.theme().mode, s.theme().fallback, want)
	}
}

type ariaLightBackend struct{ *fixture }

func (b ariaLightBackend) GetSettings() settings.Settings {
	cfg := b.fixture.GetSettings()
	cfg.UI.Theme = nativeLightTheme
	return cfg
}

// TestCoverColorRealCovers writes the main screens on aria.fm's two themes
// under each .jpg in ARIA_COVERS, for the eye (aria.fm-kw5t.7). The covers
// are other people's work and stay out of the repository.
func TestCoverColorRealCovers(t *testing.T) {
	dir := os.Getenv("ARIA_COVERS")
	if os.Getenv("ARIA_SHOTS") == "" || dir == "" {
		t.Skip("writes screenshots only; set ARIA_SHOTS and ARIA_COVERS")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	if len(files) == 0 {
		t.Fatalf("no .jpg in %s", dir)
	}
	ref := nativeLightTheme
	if r := os.Getenv("ARIA_THEME"); r != "" {
		ref = r
	}
	for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
		s, tt, _ := coverShell(t, sz.w, sz.h)
		edit(s, tt, func() { s.applyTheme(ref) })
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			name := strings.TrimSuffix(filepath.Base(f), ".jpg")
			url := "fixture:cover:real:" + name
			poke(s, func() { s.art.putImage(url, img) })
			tr := fixtureSongs[3] // the one with lyrics
			tr.Album.Images = []types.Image{{URL: url}}
			playCoverTrack(s, tt, &tr)
			tt.Advance(2 * coverFadeDur)
			settle(tt)
			at := func(what string) {
				tt.Advance(time.Second)
				settle(tt)
				shot(t, tt, fmt.Sprintf("real-%s-%s-%s-%d", strings.ReplaceAll(ref, ":", "-"), name, what, sz.w))
			}
			at("library")
			edit(s, tt, func() { s.navigate(route{kind: "stats"}) })
			at("stats")
			edit(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
			at("artist")
			edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
			at("album")
			edit(s, tt, func() { s.showPanel(panelNowPlaying) })
			at("nowplaying")
			edit(s, tt, func() { s.togglePanel(panelNowPlaying); s.lyricsOpen = true })
			at("lyrics")
			edit(s, tt, func() { s.lyricsOpen = false; s.prefs().tab = "appearance"; s.preferencesOpen = true })
			at("prefs")
			edit(s, tt, func() { s.preferencesOpen = false; s.nav.reset("library") })
			settle(tt)
		}
	}
}
