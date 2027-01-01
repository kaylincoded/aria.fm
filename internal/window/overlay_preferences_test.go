package window

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
)

// openPrefs opens the modal the way the sidebar does and lets its fetches
// land.
func openPrefs(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	return s, tt, calls
}

// handled runs fn on the window's main thread as a handler does (s.act):
// what it writes is seen by the revision after it. A test that changes
// Shell state outside the UI does it through here, where v0.11's next frame
// read the fields afresh (PORTING.md, aria.fm-gt8g).
func handled(s *Shell, tt *ui.Tester, fn func()) {
	s.post(s.act(fn))
	tt.Frame()
}

// clockNow is the window's clock: v0.11's tt.Now, read on the main thread
// at the frame it runs.
func clockNow(s *Shell, tt *ui.Tester) time.Time {
	var at time.Time
	s.post(func() { at = ui.Current().Now() })
	tt.Frame()
	return at
}

// clickToggle presses the switch at the right end of the preference row
// named title. A row's name is both the text beside it and the switch's own
// accessible name, as PreferencesModal.tsx writes them, so Find lands on
// the text; the switch is the 36×20 pill against the pane's right padding.
func clickToggle(t *testing.T, tt *ui.Tester, w float32, title string) {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no row named %q: %q", title, tt.Texts())
	}
	dialog := min(720, w*0.9)
	tt.ClickAt(ui.Point{X: (w-dialog)/2 + dialog - 20 - 18, Y: r.Y + r.H/2})
}

// labeledCount is how many elements carry s exactly: a tab shows twice
// when its label is drawn beside its glyph, once when only its
// accessible name is there.
func labeledCount(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

func TestPreferencesOpensOnGeneral(t *testing.T) {
	_, tt, _ := openPrefs(t, 1280, 800)
	for _, want := range []string{
		"PREFERENCES", "General", "Appearance", "Playback", "Account", "Cache", "About",
		"Display scale", "100%", "Check for updates on launch", "What's new",
		"Hotkey hints", "Always", "Never",
		"/HOME/LISTENER/.CONFIG/ARIA.FM/SETTINGS.JSON",
	} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
}

// Ctrl+, opens and closes it, as lib/useGlobalShortcuts does.
func TestPreferencesChordToggles(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	if !s.preferencesOpen || !tt.HasText("Display scale") {
		t.Fatalf("the chord didn't open it: open %v, texts %q", s.preferencesOpen, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	if s.preferencesOpen || tt.HasText("Display scale") {
		t.Errorf("the chord didn't close it: open %v", s.preferencesOpen)
	}
	// And Escape closes it too.
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.preferencesOpen {
		t.Error("Escape left it open")
	}
}

func TestGeneralTogglesPersist(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	clickToggle(t, tt, 1280, "Check for updates on launch")
	if got := next(t, calls); got != "set-auto-check" {
		t.Errorf("the toggle called %q", got)
	}
	settle(tt)
	if s.prefs().settings.Update.AutoCheck {
		t.Error("auto-check still on after toggling")
	}
	if err := tt.Click("Never"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "set-hotkey-hints:never" {
		t.Errorf("the hint mode called %q", got)
	}
}

// A failing backend puts the old value back and says so.
func TestToggleRollsBackOnFailure(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	s.b.(*fixture).failSet = true
	clickToggle(t, tt, 1280, "Check for updates on launch")
	settle(tt)
	if !s.prefs().settings.Update.AutoCheck {
		t.Error("the failed save kept the new value")
	}
	if !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("no toast for the failure: %q", tt.Texts())
	}
}

func TestDisplayScaleStepsAndResets(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	if err := tt.Click("Increase display scale"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.zoom().factor; got != 1.1 {
		t.Fatalf("one step in left the scale at %v", got)
	}
	// The HUD announces it, and Reset only shows off-default.
	if !tt.HasText("Scale:") || !tt.HasText("110%") {
		t.Errorf("no readout after a step: %q", tt.Texts())
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.zoom().factor; got != defaultZoom {
		t.Errorf("Reset left the scale at %v", got)
	}
	if _, ok := tt.Find("Reset"); ok {
		t.Error("Reset still shows at the default scale")
	}
}

// The chords move the scale wherever the focus is, and clamp at the ends.
func TestZoomChords(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(ui.Cmd, ui.KeyEqual)
	settle(tt)
	if got := s.zoom().factor; got != 1.1 {
		t.Fatalf("mod+= left the scale at %v", got)
	}
	for range 5 {
		tt.Key(ui.Cmd, ui.KeyMinus)
		settle(tt)
	}
	if got := s.zoom().factor; got != zoomSteps[0] {
		t.Fatalf("five steps down left the scale at %v, want the ladder's floor", got)
	}
	tt.Key(ui.Cmd, ui.Key0)
	settle(tt)
	if got := s.zoom().factor; got != defaultZoom {
		t.Errorf("mod+0 left the scale at %v", got)
	}
}

func TestCacheTabAppliesAndClears(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	if err := tt.Click("Cache"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Audio cache limit", "8 GiB", "0 — UNLIMITED", "50 GIB", "Storage",
		"used 92.3 MiB · 1284 files", "audio 84.1 MiB / 8.0 GiB", "/home/listener/.cache/aria.fm"} {
		if !tt.HasText(want) {
			t.Errorf("Cache lacks %q: %q", want, tt.Texts())
		}
	}
	// Apply is dead until the slider moves.
	p := s.prefs()
	if err := tt.Click("Apply"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	handled(s, tt, func() { p.draftGiB = 20 })
	settle(tt)
	if !tt.HasText("20 GiB") {
		t.Errorf("the readout didn't follow the slider: %q", tt.Texts())
	}
	if err := tt.Click("Apply"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "cache-limit" {
		t.Fatalf("Apply called %q", got)
	}
	settle(tt)
	if !tt.HasText("Cache cap applied — restarting session") {
		t.Errorf("no toast after Apply: %q", tt.Texts())
	}
	// Clear asks first.
	if err := tt.Click("Clear cache"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Remove all cached audio, cover art and metadata? Active playback will restart.") {
		t.Fatalf("Clear cache didn't ask: %q", tt.Texts())
	}
	if err := tt.Click("Confirm"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "clear-cache" {
		t.Errorf("Confirm called %q", got)
	}
	settle(tt)
	if !tt.HasText("Cache cleared") {
		t.Errorf("no toast after Confirm: %q", tt.Texts())
	}
}

func TestPlaybackTabEQ(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Autoplay similar songs", "Volume normalization", "Equalizer"} {
		if !tt.HasText(want) {
			t.Errorf("Playback lacks %q: %q", want, tt.Texts())
		}
	}
	// The faders only exist once the EQ is on.
	if tt.HasText("Preset") {
		t.Error("the fader strip shows while the EQ is off")
	}
	clickToggle(t, tt, 1280, "Equalizer")
	settle(tt)
	for _, want := range []string{"Preset", "Flat", "+12", "−12", "31", "16k"} {
		if !tt.HasText(want) {
			t.Errorf("the EQ lacks %q: %q", want, tt.Texts())
		}
	}
	// SetEQ writes settings.json on every call, so it waits for the
	// trailing edge of the 250ms debounce and not a frame sooner.
	if len(calls) != 0 {
		t.Errorf("the EQ wrote before its debounce: %q", <-calls)
	}
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if got := next(t, calls); got != "set-eq:flat" {
		t.Errorf("turning the EQ on called %q", got)
	}
	if err := tt.Click("EQ preset"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Rock"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if got := next(t, calls); got != "set-eq:rock" {
		t.Errorf("choosing Rock called %q", got)
	}
	if got := s.prefs().gains[0]; got != 4 {
		t.Errorf("Rock left the first band at %v, want its preset's 4", got)
	}
}

func TestAutoplayAndNormalisation(t *testing.T) {
	_, tt, calls := openPrefs(t, 1280, 800)
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickToggle(t, tt, 1280, "Autoplay similar songs")
	if got := next(t, calls); got != "set-autoplay:off" {
		t.Errorf("autoplay called %q", got)
	}
	clickToggle(t, tt, 1280, "Volume normalization")
	if got := next(t, calls); got != "set-normalisation:auto" {
		t.Errorf("normalisation called %q", got)
	}
}

func TestAccountTab(t *testing.T) {
	_, tt, _ := openPrefs(t, 1280, 800)
	if err := tt.Click("Account"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Kaylin", "listener@example.com", "Plan", "Premium", "Country", "US", "User ID", "listener"} {
		if !tt.HasText(want) {
			t.Errorf("Account lacks %q: %q", want, tt.Texts())
		}
	}
}

// The tab's own Sign out, at a width where the sidebar's — which carries
// the same name — is off-canvas.
func TestAccountSignsOut(t *testing.T) {
	s, tt, calls := openPrefs(t, 420, 760)
	if err := tt.Click("Account"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Sign out"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "sign-out" {
		t.Fatalf("Sign out called %q", got)
	}
	settle(tt)
	if !tt.HasText("Signing out…") {
		t.Errorf("the button doesn't say it is working: %q", tt.Texts())
	}
	if s.confirmSignOut {
		t.Error("the sidebar's sign-out dialog opened instead")
	}
}

func TestAboutTab(t *testing.T) {
	_, tt, calls := openPrefs(t, 1280, 800)
	if err := tt.Click("About"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"aria.fm", "v0.5.0", "A native Spotify desktop client, built on librespot. MIT licensed.",
		"Repository", "gitlab.com/cmdly/aria.fm", "License", "MIT", "Privacy", "aria.fm/privacy",
		"Check for updates", "What's new in v0.5.0"} {
		if !tt.HasText(want) {
			t.Errorf("About lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Check for updates"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "check-update" {
		t.Fatalf("the check called %q", got)
	}
	settle(tt)
	if !tt.HasText("v0.6.0 available") {
		t.Fatalf("the check reported nothing: %q", tt.Texts())
	}
	if err := tt.Click("Download & install"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "apply-update" {
		t.Errorf("the install called %q", got)
	}
	settle(tt)
	if !tt.HasText("Update installed — restart aria.fm to finish.") {
		t.Errorf("no outcome after installing: %q", tt.Texts())
	}
	// The notes entry point opens them in the What's new tab (aria.fm-obkg).
	if err := tt.Click("What's new in v0.5.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The bullet splits at the spaced em-dash: a claim line and its sub.
	if !tt.HasText("Presets for the usual rooms, and the gains stay where you leave them.") {
		t.Errorf("the notes didn't open: %q", tt.Texts())
	}
}

// Below sm the rail is a strip across the top, only the active tab is
// labeled, and close lives in the strip.
func TestNarrowPreferences(t *testing.T) {
	_, tt, _ := openPrefs(t, 420, 760)
	if tt.HasText("PREFERENCES") {
		t.Error("the rail caption shows below sm")
	}
	// MyGo 1.0's Texts leaves out a label its texts already say, so a
	// labeled tab and a glyph-only one both read once there: the label is
	// told by the room it takes, the glyph's 14 and the padding's 24 alone
	// for a tab without one (aria.fm-gt8g).
	if r := found(t, tt, "Appearance"); r.W > 40 {
		t.Errorf("an inactive tab is labeled below sm (\"Appearance\" is %v wide)", r.W)
	}
	if r := found(t, tt, "General"); r.W < 60 {
		t.Errorf("the active tab isn't labeled (\"General\" is %v wide)", r.W)
	}
	// The header is gone too, so close lives in the strip.
	if _, ok := tt.Find("Close preferences"); !ok {
		t.Error("no way to close it below sm")
	}
}

// TestPreferencesScreenshots writes a frame per tab and per width into
// $ARIA_SHOTS, for looking at.
func TestPreferencesScreenshots(t *testing.T) {
	for _, w := range []int{1600, 1100, 800, 622, 420} {
		h := 900
		if w < 800 {
			h = 760
		}
		for _, tab := range []string{"general", "appearance", "playback", "cache", "account", "about"} {
			s, tt, _ := openPrefs(t, w, h)
			handled(s, tt, func() {
				s.prefs().tab = tab
				if tab == "playback" {
					s.prefs().settings.Audio.EQ.Enabled = true
				}
			})
			settle(tt)
			shot(t, tt, fmt.Sprintf("prefs-%s-%d", tab, w))
		}
	}
	// And the picker with a light theme selected, which the tiles label.
	s, tt, _ := openPrefs(t, 1100, 900)
	handled(s, tt, func() {
		s.prefs().tab = "appearance"
		s.theme().ctx.omarchy = &theme.ThemeDoc{
			Schema: theme.SchemaVersion, Slug: "omarchy", Name: "Spirited Away", Mode: "dark", Tier: "C", Source: "omarchy",
			Anchors: theme.ThemeAnchors{Background: "#000107", Foreground: "#cadbe1"},
		}
		s.chooseTheme(s.prefs(), "builtin:catppuccin-mocha")
	})
	settle(tt)
	shot(t, tt, "prefs-appearance-themed-1100")
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Omarchy: Spirited Away") {
		t.Errorf("the detected desktop theme isn't offered: %q", tt.Texts())
	}
}

// With a shell that can relaunch (Electron's app:restart, MyGo's
// App.Relaunch), an installed update says so and offers Restart now
// (aria.fm-qcdr) instead of leaving the restart to the listener.
func TestUpdateOffersRestart(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	relaunched := 0
	s.relaunch = func() { relaunched++ }
	if err := tt.Click("About"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Check for updates"); err != nil {
		t.Fatal(err)
	}
	next(t, calls)
	settle(tt)
	if err := tt.Click("Download & install"); err != nil {
		t.Fatal(err)
	}
	next(t, calls)
	settle(tt)
	if !tt.HasText("Update installed.") || tt.HasText("Update installed — restart aria.fm to finish.") {
		t.Fatalf("outcome: %q", tt.Texts())
	}
	if err := tt.Click("Restart now"); err != nil {
		t.Fatal(err)
	}
	if relaunched != 1 {
		t.Errorf("relaunched %d times", relaunched)
	}
}

// Closing Preferences re-reads the sidebar's cache readout: Apply and Clear
// cache both change it (App.tsx's onClose).
func TestClosingPreferencesRefreshesTheCacheReadout(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	s.acct.cacheUsed = 1
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	// The audio part, which is what the sidebar reads (Sidebar.tsx:213),
	// not the 96.8 MB total across audio, images and metadata.
	if s.preferencesOpen || s.acct.cacheUsed != 88_200_000 {
		t.Errorf("open %v, readout %d: not refreshed on close", s.preferencesOpen, s.acct.cacheUsed)
	}
}

// connect:connected refreshes it too, so the readout shows the warm cache
// from the last run once the session is up.
func TestSessionUpRefreshesTheCacheReadout(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.acct.cacheUsed = 1
	e := &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
	e.Emit(app.WireEvent("connect:connected", nil))
	settle(tt)
	if s.acct.cacheUsed != 88_200_000 { // the audio part, as above
		t.Errorf("readout %d after connect:connected", s.acct.cacheUsed)
	}
}

// Each Appearance tile is a miniature aria.fm whose sidebar is the tile's
// left 30% from top to bottom: PreferencesModal.tsx's `flex h-[74px]`
// stretches it, card ground and right rule and all (aria.fm-i24e.19.35).
func TestThemeTileSidebarRunsTheTilesHeight(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, _ := openPrefs(t, w, 800)
		handled(s, tt, func() { s.prefs().tab = "appearance" })
		settle(tt)
		shot(t, tt, fmt.Sprintf("prefs-appearance-tiles-%d", w))
		img := tt.Image()
		dialog, _ := tt.Find("Preferences")
		checked := 0
		for _, choice := range themeChoices(s.theme().ctx) {
			tile, ok := tt.Find(choice.label())
			if !ok {
				t.Fatalf("no tile for %q among %q", choice.label(), tt.Texts())
			}
			// The grid scrolls: only the tiles the pane shows whole, above
			// the settings-path footer.
			if tile.Y+74 > dialog.Y+dialog.H-40 {
				continue
			}
			checked++
			// Inside the sidebar's 30%, clear of its three bars (which
			// start 8 down) and of the tile's rounded corners.
			x := int(tile.X) + 14
			for _, at := range []struct {
				where string
				y     int
			}{{"top", int(tile.Y) + 4}, {"bottom", int(tile.Y) + 74 - 5}} {
				px := img.RGBAAt(x, at.y)
				got := fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B)
				if want := hexOf(choice.preview.card); got != want {
					t.Errorf("%d wide, %s: the tile's left edge near the %s is %s, want the miniature sidebar's card %s (the tile's ground is %s)",
						w, choice.name, at.where, got, want, hexOf(choice.preview.background))
				}
			}
		}
		if checked < 6 {
			t.Errorf("%d wide: only %d tiles were in view to check", w, checked)
		}
	}
}

// cacheSliderBox is where the Cache tab's limit slider sits: the pane's
// content box across (the dialog less its 1px border, its 176 rail and 20
// of padding each side), 16 tall, 8 above the captions under it.
func cacheSliderBox(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	dialog, ok := tt.Find("Preferences")
	caption, ok2 := tt.Find("0 — UNLIMITED")
	if !ok || !ok2 {
		t.Fatalf("no Cache tab: %q", tt.Texts())
	}
	left, right := dialog.X+1+176+20, dialog.X+dialog.W-1-20
	return ui.Rect{X: left, Y: caption.Y - 8 - 16, W: right - left, H: 16}
}

// The cache limit is PreferencesModal.tsx:312-321's
// <input type="range" className="w-full accent-primary">, Chromium's own
// control. Measured off its render of that tab (aria.fm-i24e.19.37), where
// the input is x 477..979, y 234..250: a light #efefef track 8 tall with a
// gray hairline, from 1 inside the box to 1 inside it (478..978, 238..246);
// the brand's fill up to the thumb; a 16px thumb whose center travels from
// 8 inside the box to 8 inside it, painted as a disc 15 across.
func TestCacheSliderIsTheStockRange(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "cache" })
	settle(tt)
	shot(t, tt, "prefs-cache-slider-1280")
	box := cacheSliderBox(t, tt)
	if box.X != 477 || box.W != 502 {
		t.Fatalf("the slider's box is %v, want x 477..979 as in Chromium's render", box)
	}
	img := tt.Image()
	at := func(x, y float32) string {
		px := img.RGBAAt(int(x), int(y))
		return fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B)
	}
	cy := box.Y + 8
	rose, card, light := hexOf(s.k.Primary), hexOf(s.k.Card), "#efefef"
	// 8 GiB of 50: the thumb's center.
	thumb := box.X + 8 + (box.W-16)*8/50
	for _, c := range []struct {
		what string
		x, y float32
		want string
	}{
		{"the unfilled track", box.X + box.W*0.75, cy, light},
		{"the track's top row but one", box.X + box.W*0.75, cy - 3, light},
		{"the track's bottom row but one", box.X + box.W*0.75, cy + 2, light},
		{"above the 8px track", box.X + box.W*0.75, cy - 5, card},
		{"below the 8px track", box.X + box.W*0.75, cy + 4, card},
		{"the track 4 from the box's right edge", box.X + box.W - 4, cy, light},
		{"the box's last pixel, past the track", box.X + box.W - 1, cy, card},
		{"the fill 4 from the box's left edge", box.X + 4, cy, rose},
		{"the box's first pixel, before the track", box.X, cy, card},
		{"the fill left of the thumb", thumb - 20, cy, rose},
		{"the thumb's center", thumb, cy, rose},
		{"the thumb 7 above its center", thumb, cy - 7, rose},
		{"the thumb 7 below its center", thumb, cy + 6, rose},
		{"the thumb 4 left of its center, above the track", thumb - 4, cy - 5, rose},
		{"above the 16px thumb", thumb, cy - 9, card},
		{"below the 16px thumb", thumb, cy + 8, card},
		{"right of the thumb, on the track", thumb + 10, cy, light},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s (%v, %v) is %s, want %s", c.what, c.x, c.y, got, c.want)
		}
	}
	// The hairline around the track: Chromium's #767676 at half strength
	// over what it borders.
	if got := at(box.X+box.W*0.75, cy-4); got != "#b2b2b2" && got != "#b3b3b3" {
		t.Errorf("the track's top edge is %s, want the hairline #b2b2b2", got)
	}

	// The thumb's travel maps onto the pointer: the two ends of the box are
	// the two ends of the range, and the middle is the middle.
	p := s.prefs()
	for _, c := range []struct {
		x    float32
		want float64
	}{{box.X + 8, 0}, {box.X + box.W - 8, 50}, {box.X + box.W/2, 25}, {box.X + 1, 0}, {box.X + box.W - 1, 50}} {
		tt.ClickAt(ui.Point{X: c.x, Y: cy})
		settle(tt)
		if p.draftGiB != c.want {
			t.Errorf("a click at x=%v set %v GiB, want %v", c.x, p.draftGiB, c.want)
		}
	}
	// At either end the thumb is whole inside the box.
	for _, end := range []struct {
		gib   float64
		x     float32
		where string
	}{{0, box.X + 8, "left"}, {50, box.X + box.W - 8, "right"}} {
		handled(s, tt, func() { p.draftGiB = end.gib })
		settle(tt)
		shot(t, tt, fmt.Sprintf("prefs-cache-slider-%v", end.gib))
		img = tt.Image()
		for _, dx := range []float32{-6, 0, 5} {
			if got := at(end.x+dx, cy); got != rose {
				t.Errorf("at %v GiB the thumb's pixel %v from its center is %s, want %s: the thumb sits against the box's %s edge", end.gib, dx, got, rose, end.where)
			}
		}
	}
}

// eqCalls drains what the fixture was asked and keeps the SetEQ calls.
func eqCalls(calls chan string) []string {
	var out []string
	for len(calls) > 0 {
		if c := <-calls; strings.HasPrefix(c, "set-eq:") {
			out = append(out, c)
		}
	}
	return out
}

// eqOnPlayback opens Preferences on Playback with the EQ on and its first
// save behind it.
func eqOnPlayback(t *testing.T) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := openPrefs(t, 1280, 800)
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickToggle(t, tt, 1280, "Equalizer")
	settle(tt)
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if got := eqCalls(calls); len(got) != 1 || got[0] != "set-eq:flat" {
		t.Fatalf("turning the EQ on called %q", got)
	}
	return s, tt, calls
}

// pickRock chooses the Rock preset and stops inside the 250ms debounce.
func pickRock(t *testing.T, tt *ui.Tester, calls chan string) {
	t.Helper()
	if err := tt.Click("EQ preset"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Rock"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := eqCalls(calls); len(got) != 0 {
		t.Fatalf("the EQ wrote before its debounce: %q", got)
	}
}

// An EQ change is saved however Preferences is left inside the debounce
// (aria.fm-i24e.19.42): the save used to run only from the Playback tab's
// own frames, so a close or a tab change inside the 250ms dropped it.
func TestEQChangeIsSavedWhenPreferencesCloses(t *testing.T) {
	for _, leave := range []struct {
		name string
		do   func(s *Shell, tt *ui.Tester)
	}{
		{"Escape", func(s *Shell, tt *ui.Tester) { tt.Key(0, ui.KeyEscape) }},
		{"the scrim", func(s *Shell, tt *ui.Tester) { tt.ClickAt(ui.Point{X: 100, Y: 400}) }},
		{"the chord", func(s *Shell, tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyComma) }},
	} {
		t.Run(leave.name, func(t *testing.T) {
			s, tt, calls := eqOnPlayback(t)
			pickRock(t, tt, calls)
			leave.do(s, tt)
			settle(tt)
			if s.preferencesOpen {
				t.Fatalf("%s left Preferences open", leave.name)
			}
			// Closing ends the gesture: nothing is left to wait for.
			if got := eqCalls(calls); len(got) != 1 || got[0] != "set-eq:rock" {
				t.Errorf("Rock chosen and Preferences closed by %s inside the debounce: SetEQ calls %q, want the one save", leave.name, got)
			}
			tt.Advance(2 * time.Second)
			settle(tt)
			if got := eqCalls(calls); len(got) != 0 {
				t.Errorf("a second save went out after the close: %q", got)
			}
			if got := s.b.GetSettings().Audio.EQ; got.Preset != "rock" || len(got.Gains) != 10 || got.Gains[0] != 4 {
				t.Errorf("settings hold %+v, want Rock and its gains", got)
			}
			// Reopened, the pane reads what was saved and writes nothing.
			handled(s, tt, func() { s.preferencesOpen = true })
			settle(tt)
			tt.Advance(time.Second)
			settle(tt)
			if !tt.HasText("Rock") {
				t.Errorf("reopened, the preset shown is not Rock (settings hold %q)", s.prefs().settings.Audio.EQ.Preset)
			}
			if got := eqCalls(calls); len(got) != 0 {
				t.Errorf("reopening wrote the EQ again: %q", got)
			}
		})
	}
}

// Another tab inside the debounce: the Playback tab is no longer drawn, and
// the save still goes out when the 250ms are up.
func TestEQChangeIsSavedAfterATabChange(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	pickRock(t, tt, calls)
	if err := tt.Click("Cache"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := eqCalls(calls); len(got) != 0 {
		t.Errorf("a tab change is not the end of the debounce: %q", got)
	}
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	if got := eqCalls(calls); len(got) != 1 || got[0] != "set-eq:rock" {
		t.Errorf("Rock chosen, then the Cache tab inside the debounce: SetEQ calls %q, want the one save", got)
	}
	if !s.prefs().eqDue.IsZero() {
		t.Error("the debounce is still armed after its save")
	}
}

// What a tab keeps to itself dies with the tab in PreferencesModal.tsx:
// each pane unmounts when another is chosen and when the modal closes
// (`if (!open) return null`), so a half-made Clear cache, a release being
// read and an open preset list never greet the next visit
// (aria.fm-i24e.19.50).
func TestPreferencesForgetsTabStateOnCloseAndTabChange(t *testing.T) {
	const confirm = "Remove all cached audio, cover art and metadata? Active playback will restart."
	askToClear := func(s *Shell, tt *ui.Tester) {
		t.Helper()
		handled(s, tt, func() { s.prefs().tab = "cache" })
		settle(tt)
		if err := tt.Click("Clear cache"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.HasText(confirm) {
			t.Fatal("Clear cache didn't ask")
		}
	}
	reopen := func(s *Shell, tt *ui.Tester) {
		t.Helper()
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if s.preferencesOpen {
			t.Fatal("Escape left Preferences open")
		}
		handled(s, tt, func() { s.preferencesOpen = true })
		settle(tt)
	}
	away := func(s *Shell, tt *ui.Tester, back string) {
		t.Helper()
		if err := tt.Click("General"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if err := tt.Click(back); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}

	// Cache: the confirmation.
	s, tt, calls := openPrefs(t, 1280, 800)
	askToClear(s, tt)
	reopen(s, tt)
	if tt.HasText(confirm) || !tt.HasText("Clear cache") {
		t.Errorf("reopened, Preferences ▸ Cache is still asking to confirm Clear cache, one click from wiping it")
	}
	askToClear(s, tt)
	away(s, tt, "Cache")
	if tt.HasText(confirm) {
		t.Errorf("back on Cache after another tab, it is still asking to confirm Clear cache")
	}
	quiet(t, calls, "forgetting the confirmation cleared the cache")

	// What's new: the release being read, which About's link opens.
	showNotes := func() {
		t.Helper()
		handled(s, tt, func() { s.prefs().tab = "about" })
		settle(tt)
		if err := tt.Click("What's new in v0.5.0"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.HasText("← Back") {
			t.Fatal("the notes didn't open")
		}
	}
	showNotes()
	away(s, tt, "What's new")
	if tt.HasText("← Back") || !tt.HasText("v0.4.0") {
		t.Errorf("What's new still shows the release after leaving the tab")
	}
	showNotes()
	reopen(s, tt)
	if tt.HasText("← Back") || !tt.HasText("v0.4.0") {
		t.Errorf("reopened, What's new still shows the release")
	}

	// Playback: the preset list.
	s, tt, _ = eqOnPlayback(t)
	openList := func() {
		t.Helper()
		if err := tt.Click("EQ preset"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.HasText("Rock") {
			t.Fatal("the preset list didn't open")
		}
	}
	openList()
	away(s, tt, "Playback")
	if tt.HasText("Rock") {
		t.Errorf("back on Playback after another tab, the preset list is still open")
	}
	openList()
	// The chord closes the modal with the list open; Escape would only
	// close the list.
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	if s.preferencesOpen {
		t.Fatal("the chord left Preferences open")
	}
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	if tt.HasText("Rock") {
		t.Errorf("reopened, the preset list is still open")
	}
}

// eqFaders is how many band faders the Playback tab shows.
func eqFaders(tt *ui.Tester) int {
	n := 0
	for _, x := range tt.Texts() {
		if strings.HasSuffix(x, " Hz gain") {
			n++
		}
	}
	return n
}

// The EQ on with no gains stored, which a hand-edited or older settings.json
// can hold: PreferencesModal.tsx reads `eq?.gains ?? Array(10).fill(0)`, ten
// flat faders, where the strip drew none (aria.fm-i24e.19.50). A list that
// is there is drawn as it is, short or not.
func TestEQWithoutStoredGainsDrawsTenFlatFaders(t *testing.T) {
	for _, c := range []struct {
		name  string
		gains []float64
		want  int
	}{
		{"no gains", nil, 10},
		{"three gains", []float64{1, 2, 3}, 3},
		{"ten gains", make([]float64, 10), 10},
	} {
		f := newFixture()
		f.GetSettings()
		f.settings.Audio.EQ = settings.EQSettings{Enabled: true, Preset: "rock", Gains: c.gains}
		s, tt := shellOverBackend(t, f, 1280, 800, func(s *Shell) {
			s.preferencesOpen = true
			s.prefs().tab = "playback"
		})
		shot(t, tt, "prefs-eq-"+strings.ReplaceAll(c.name, " ", "-"))
		if !tt.HasText("Preset") {
			t.Fatalf("%s: the EQ is not on: %+v", c.name, s.prefs().settings.Audio.EQ)
		}
		if got := eqFaders(tt); got != c.want {
			t.Errorf("%s: the EQ is on and the strip has %d faders, want %d", c.name, got, c.want)
		}
		if c.gains != nil {
			continue
		}
		// They are real faders: flat, and a preset fills them.
		for i, g := range s.prefs().gains {
			if g != 0 {
				t.Errorf("band %d starts at %v dB, want flat", i, g)
			}
		}
		if err := tt.Click("EQ preset"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if err := tt.Click("Pop"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if got := eqFaders(tt); got != 10 {
			t.Errorf("after choosing Pop the strip has %d faders", got)
		}
	}
}

// A preference row short of room keeps its words whole. The label is a flex
// item with min-width: auto in PreferencesModal.tsx, so it is never
// narrower than its longest word and the control runs past the pane's edge
// instead, where the label used to be squeezed to nothing and set a letter
// a line (aria.fm-i24e.19.50). 360 is the window's minimum; at 150% it lays
// out 240 wide.
func TestPreferenceRowKeepsItsWordsWholeWhenNarrow(t *testing.T) {
	for _, c := range []struct {
		zoom  float32
		title string
	}{
		{1.5, "Display scale"}, // beside the stepper and its Reset
		{1, "Hotkey hints"},    // beside the three-way control
		{1.5, "Hotkey hints"},
	} {
		s, tt, _ := openPrefs(t, 360, 480)
		if c.zoom != 1 {
			handled(s, tt, func() { s.setZoom(c.zoom, s.now) })
			settle(tt)
			tt.Advance(2 * zoomHold) // the readout leaves
			settle(tt)
		}
		// Hotkey hints is the pane's last row: scrolled to.
		if c.title == "Hotkey hints" {
			tt.Scroll(ui.Point{X: 180, Y: 300}, 0, 2000)
			settle(tt)
		}
		shot(t, tt, fmt.Sprintf("prefs-general-360-at-%v-%s", c.zoom, strings.ReplaceAll(c.title, " ", "-")))
		box, ok := tt.Find(c.title)
		if !ok {
			t.Fatalf("no %q row", c.title)
		}
		// The tester reports the window's pixels. Two words: two lines of
		// text-sm at most, 20 each, and at least the longer word wide.
		lines := box.H / c.zoom / textSM.line
		if lines > 2.2 || box.W/c.zoom < 40 {
			t.Errorf("at %v%% the %q label is %v wide and %.1f lines tall: its words are broken up", c.zoom*100, c.title, box.W/c.zoom, lines)
		}
	}
}

// awaitEQ is the next SetEQ the UI makes, however long its goroutine takes
// to be run.
func awaitEQ(t *testing.T, calls chan string) string {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case c := <-calls:
			if strings.HasPrefix(c, "set-eq:") {
				return c
			}
		case <-deadline:
			t.Fatal("no SetEQ was sent")
			return ""
		}
	}
}

// An EQ change still inside its 250ms when the session ends is saved as it
// ends (aria.fm-i24e.24). aria.fm-i24e.19.42 saves on a close and on a tab
// change; the end of a session replaces Preferences' state where it stands
// (resetSession, aria.fm-i24e.19.5), and the change went with it, by every
// way of signing out. The save is the ending session's: written once, from
// what that session's pane held, with nothing left armed for the next
// account's Preferences to write.
func TestEQChangeIsSavedWhenTheSessionEnds(t *testing.T) {
	for _, way := range signedOutBy {
		t.Run(way.name, func(t *testing.T) {
			s, tt, calls := eqOnPlayback(t)
			pickRock(t, tt, calls)
			held := s.prefs()
			due := held.eqDue
			if due.IsZero() {
				t.Fatal("choosing Rock armed no save")
			}
			handled(s, tt, func() { way.do(s) })
			// Frame by frame, not settle: every frame moves 1.0's clock 16ms,
			// and settle walks the sign-in stage's fade in on top, which
			// would spend the debounce before the question is asked
			// (aria.fm-gt8g).
			for deadline := time.Now().Add(10 * time.Second); s.acct.signedIn || s.wasSignedIn; {
				select {
				case fn := <-testUpdates:
					landUpdate(fn)
				case <-time.After(time.Millisecond):
				}
				tt.Frame()
				if time.Now().After(deadline) {
					t.Fatalf("%s didn't end the session", way.name)
				}
			}
			if !clockNow(s, tt).Before(due) {
				t.Fatal("the debounce ran out before the session ended: nothing is tested")
			}
			settle(tt)
			if s.preferencesOpen || !tt.HasText(signInHeadline) {
				t.Fatalf("%s left the session up: %q", way.name, tt.Texts())
			}
			if got := awaitEQ(t, calls); got != "set-eq:rock" {
				t.Fatalf("the session's end saved %q, want the Rock that was chosen", got)
			}
			if got := s.b.GetSettings().Audio.EQ; got.Preset != "rock" || len(got.Gains) != 10 || got.Gains[0] != 4 {
				t.Errorf("settings hold %+v, want Rock and its gains", got)
			}
			// Nothing is left waiting, signed out or signed in again.
			if !s.prefs().eqDue.IsZero() || !held.eqDue.IsZero() {
				t.Error("a save is still armed after the session ended")
			}
			tt.Advance(2 * time.Second)
			settle(tt)
			handled(s, tt, func() { s.acct.signedIn = true }) // the next account
			settle(tt)
			handled(s, tt, func() {
				s.preferencesOpen = true
				s.prefs().tab = "playback"
			})
			settle(tt)
			tt.Advance(2 * time.Second)
			settle(tt)
			if got := eqCalls(calls); len(got) != 0 {
				t.Errorf("the EQ was written again after the session that changed it: %q", got)
			}
			// The setting is the app's: the next pane reads what was saved.
			if got := s.prefs().settings.Audio.EQ.Preset; got != "rock" {
				t.Errorf("the next session's Preferences reads the preset %q, want the saved rock", got)
			}
		})
	}
}
