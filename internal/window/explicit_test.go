package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// aria.fm-0hrx.14: the E, the dimmed row that says why, and the toasts.

// rowStage draws rows of these tracks, one under the next, with the toast
// stack over them, and counts the presses that reached onPlay.
func rowStage(t *testing.T, o trackRowOpts, tracks ...*types.Track) (*Shell, *ui.Tester, *[]string) {
	t.Helper()
	s, shellTT, _ := newTestShell(t, 900, 500, false)
	// The rows draw in a window of their own: the shell's own window goes,
	// so its toast stack's countdown is not a second one over the same
	// list (aria.fm-gt8g).
	shellTT.Close()
	played := &[]string{}
	o.onPlay = func(uri string) { *played = append(*played, uri) }
	tt := ui.NewTester(func() {
		// This window lands what the shell's goroutines hand to update,
		// and its handlers' posts, as the shell's own root would
		// (aria.fm-gt8g).
		c := ui.Current()
		s.post, testPost = c.Post, c.Post
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.tokenOf(&s.k.Background)), style.TextColor(s.tokenOf(&s.k.Foreground)), style.Font(fontSans), style.Padding(24)).Children(func() {
			for i, tr := range tracks {
				s.trackRow("row-"+itoa(i), tr, o)
			}
		})
		s.toastStack()()
	}, 900, 500)
	t.Cleanup(tt.Close)
	checksReactivity(t, tt)
	settle(tt)
	return s, tt, played
}

// song is a fixture track of its own, so marking it marks no other test's,
// by an artist of its own ("<name> Band"), so its artist line can be found.
func song(name string, mark func(*types.Track)) *types.Track {
	tr := fixtureTrack(name, "Dark Sun", 200_000, 2)
	tr.Artists = []types.Artist{{ID: "ar-" + name, Name: name + " Band"}}
	if mark != nil {
		mark(&tr)
	}
	return &tr
}

func explicitSong(tr *types.Track) { tr.Explicit = true }

// unplayable marks a track the service refuses, for reason ("" for none).
func unplayable(reason string) func(*types.Track) {
	return func(tr *types.Track) {
		no := false
		tr.IsPlayable = &no
		if reason != "" {
			tr.Restrictions = &types.Restrictions{Reason: reason}
		}
	}
}

// pressRow clicks the row of the song named name on its cover: the title is a
// link of its own.
func pressRow(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	title, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no row %q: %q", name, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 24 + 8 + 20, Y: title.Y + title.H/2})
	arrive(tt)
}

// The E follows the title, a small gap after it on its line, inside the
// title's cell; it stood before the artist (aria.fm-0hrx.14) until the
// owner asked for it by the title, the same on every list
// (aria.fm-0hrx.32).
func TestAnExplicitSongWearsAnEAfterItsTitle(t *testing.T) {
	_, tt, _ := rowStage(t, trackRowOpts{}, song("Quiet Room", nil), song("Burial Plot", explicitSong))
	shot(t, tt, "explicit-rows")
	if n := labeledCount(tt, "explicit"); n != 1 {
		t.Fatalf("%d E tags for one explicit song of two: %q", n, tt.Texts())
	}
	e, _ := tt.Find("explicit")
	// Its row is named "Burial Plot, explicit", so the bare name finds the
	// title's link; a plain row's name finds the row.
	title, _ := tt.Find("Burial Plot")
	artist, _ := tt.Find("Burial Plot Band")
	plainRow, _ := tt.Find("Quiet Room")
	plainArtist, ok := tt.Find("Quiet Room Band")
	if !ok || artist.W == 0 {
		t.Fatalf("no artist lines: %q", tt.Texts())
	}
	if gap := e.X - (title.X + title.W); gap < explicitGap-0.5 || gap > explicitGap+0.5 {
		t.Errorf("the E starts at %v, %v after the title's end (%v), want %v", e.X, gap, title.X+title.W, explicitGap)
	}
	if mid := e.Y + e.H/2; mid < title.Y || mid > title.Y+title.H {
		t.Errorf("the E is centered at y=%v, off its title's line %v..%v", mid, title.Y, title.Y+title.H)
	}
	// The artist line starts under the title, as a plain row's does.
	if artist.X != title.X || plainArtist.X != title.X {
		t.Errorf("the artist starts at %v and a plain row's at %v, the title above at %v", artist.X, plainArtist.X, title.X)
	}
	// A row is one button to a screen reader, which reads its name and
	// nothing inside it: the name says explicit.
	row, ok := tt.AccessNamed("Burial Plot, explicit")
	if !ok {
		t.Fatal("the explicit row's accessible name does not say explicit")
	}
	// The tag costs the row no height, and moves its artist line nowhere.
	if row.Bounds.H != plainRow.H || artist.Y-row.Bounds.Y != plainArtist.Y-plainRow.Y {
		t.Errorf("an explicit row is %v tall with its artist %v down, a plain one %v with %v",
			row.Bounds.H, artist.Y-row.Bounds.Y, plainRow.H, plainArtist.Y-plainRow.Y)
	}
}

// A row with no artist line (an album by one artist) keeps the E, after
// its title and so ahead of the heart.
func TestAnExplicitSongWithNoArtistLineKeepsItsE(t *testing.T) {
	_, tt, _ := rowStage(t, trackRowOpts{hideArtists: true, hideAlbum: true, trackNumber: 3}, song("Burial Plot", explicitSong))
	shot(t, tt, "explicit-row-no-artists")
	if n := labeledCount(tt, "explicit"); n != 1 {
		t.Fatalf("%d E tags on the row: %q", n, tt.Texts())
	}
	e, _ := tt.Find("explicit")
	heart, ok := tt.Find("Save to Liked Songs")
	title, _ := tt.Find("Burial Plot")
	if !ok || e.X+e.W > heart.X || e.X < title.X+title.W {
		t.Errorf("the E at %v is not between the title (%v) and the heart (%v)", e, title, heart)
	}
}

func TestAllowedExplicitSongsPlayFromTheirRow(t *testing.T) {
	s, tt, played := rowStage(t, trackRowOpts{}, song("Burial Plot", explicitSong))
	if s.explicitOff() {
		t.Fatal("explicit content is off in a fixture that never switched it")
	}
	pressRow(t, tt, "Burial Plot")
	if len(*played) != 1 || len(s.toasts.items) != 0 {
		t.Errorf("pressed an allowed explicit song: %d plays, toasts %v", len(*played), s.toasts.items)
	}
}

// ink is the brightest pixel of the row's title, which dimming lowers.
func ink(tt *ui.Tester, r ui.Rect) int {
	img, best := tt.Image(), 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			p := img.RGBAAt(x, y)
			best = max(best, int(p.R)+int(p.G)+int(p.B))
		}
	}
	return best
}

func TestAnExplicitSongWithExplicitOffIsDimmedAndSaysWhy(t *testing.T) {
	s, tt, played := rowStage(t, trackRowOpts{}, song("Quiet Room", nil), song("Burial Plot", explicitSong))
	onShell(s, tt, func() { s.setExplicitOff(true) })
	settle(tt)
	shot(t, tt, "explicit-row-off")
	plain, _ := tt.Find("Quiet Room")
	dimmed, _ := tt.Find("Burial Plot")
	if a, b := ink(tt, plain), ink(tt, dimmed); b >= a {
		t.Errorf("the blocked row's title is as bright (%d) as a row that plays (%d)", b, a)
	}
	pressRow(t, tt, "Burial Plot")
	const line = "“Burial Plot” is marked explicit, and explicit content is off."
	if len(*played) != 0 || !tt.HasText(line) {
		t.Fatalf("pressed it: %d plays, on screen %q", len(*played), tt.Texts())
	}
	shot(t, tt, "explicit-toast")
	// Pressed again while the toast shows, it says so once.
	pressRow(t, tt, "Burial Plot")
	if n := len(s.toasts.items); n != 1 {
		t.Errorf("%d toasts for one song pressed twice", n)
	}
	// The other row plays as ever.
	pressRow(t, tt, "Quiet Room")
	if len(*played) != 1 {
		t.Errorf("the song with no mark was pressed: %d plays", len(*played))
	}
	// The toast offers the switch, and leaves when taken up.
	tap(t, tt, "Preferences")
	if !s.preferencesOpen || s.prefs().tab != "playback" || len(s.toasts.items) != 0 {
		t.Errorf("the toast's Preferences: open %v on %q, %d toasts left", s.preferencesOpen, s.prefs().tab, len(s.toasts.items))
	}
}

// The song playing is App's to move off: its row is neither dimmed nor
// deaf, so it can still be paused.
func TestThePlayingRowIsNotBlocked(t *testing.T) {
	s, tt, _ := rowStage(t, trackRowOpts{current: fixed(true), playing: fixed(true)}, song("Burial Plot", explicitSong))
	onShell(s, tt, func() { s.setExplicitOff(true) })
	settle(tt)
	pressRow(t, tt, "Burial Plot")
	if len(s.toasts.items) != 0 {
		t.Errorf("pressing the playing row said %v", s.toasts.items)
	}
}

func TestASongThatCannotPlaySaysTheReasonItWasGiven(t *testing.T) {
	for _, tc := range []struct {
		name string
		mark func(*types.Track)
		want string
	}{
		{"Snowblood", unplayable("market"), "“Snowblood” cannot be played in your country."},
		{"Trilogy", unplayable(""), "“Trilogy” cannot be played."},
		{"Hush", unplayable("something new"), "“Hush” cannot be played."},
		{"Ledger", unplayable("product"), "“Ledger” is not part of your plan."},
		{"Marrow", func(tr *types.Track) { tr.Explicit = true; unplayable("explicit")(tr) },
			"“Marrow” is marked explicit, and your account has explicit content off."},
	} {
		s, tt, played := rowStage(t, trackRowOpts{}, song("Quiet Room", nil), song(tc.name, tc.mark))
		plain, _ := tt.Find("Quiet Room")
		dimmed, _ := tt.Find(tc.name)
		if a, b := ink(tt, plain), ink(tt, dimmed); b >= a {
			t.Errorf("%s: the row is as bright (%d) as one that plays (%d)", tc.name, b, a)
		}
		pressRow(t, tt, tc.name)
		if len(*played) != 0 || !tt.HasText(tc.want) {
			t.Errorf("%s: %d plays, on screen %q, want %q", tc.name, len(*played), tt.Texts(), tc.want)
		}
		// Only aria.fm's own switch is offered: the rest are not the
		// listener's to change here.
		for _, toast := range s.toasts.items {
			if toast.action != "" {
				t.Errorf("%s: the toast offers %q", tc.name, toast.action)
			}
		}
	}
	// A track the service said nothing about plays.
	yes := true
	if (&types.Track{}).Unplayable() || (&types.Track{IsPlayable: &yes}).Unplayable() {
		t.Error("a track with no word against it reads as unplayable")
	}
}

// App skipped an explicit song: one toast, with the way to the switch.
func TestASkippedExplicitSongIsSaidOnce(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := &emitter{update: s.update, s: s}
	skipped := app.ExplicitSkipped{Track: *song("Burial Plot", explicitSong)}
	e.Emit(skipped)
	e.Emit(skipped)
	settle(tt)
	const line = "“Burial Plot” is marked explicit, and explicit content is off."
	if !tt.HasText(line) || len(s.toasts.items) != 1 || s.toasts.items[0].action != "Preferences" {
		t.Fatalf("after two skips of one song: %+v, on screen %q", s.toasts.items, tt.Texts())
	}
	onShell(s, tt, s.toasts.items[0].act)
	settle(tt)
	if !s.preferencesOpen || !tt.HasText("Allow explicit content") {
		t.Errorf("the toast's action did not show the switch: open %v, %q", s.preferencesOpen, tt.Texts())
	}
}

// The player library could not play a song. It gives the id and no reason:
// the line names the song when the window holds it, with the service's
// reason when it gave one, and claims nothing it was not told.
func TestThePlayersRefusalIsSaidWithWhatIsKnown(t *testing.T) {
	queued := *song("Snowblood", unplayable("market"))
	queued.ID, queued.URI = "snow1", "provider:track:snow1"
	plain := *song("Trilogy", explicitSong)
	plain.ID, plain.URI = "tril1", "provider:track:tril1"
	for payload, want := range map[string]string{
		`{"track":"snow1"}`:                "“Snowblood” cannot be played in your country.",
		`{"track":"provider:track:tril1"}`: "Couldn't play “Trilogy”, so it was skipped.",
		`{"track":"nobody"}`:               "Couldn't play a song, so it was skipped.",
		`{}`:                               "Couldn't play a song, so it was skipped.",
		`garbled`:                          "Couldn't play a song, so it was skipped.",
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		// Explicit content off must not turn the library's refusal into
		// the switch's: App says that one itself.
		onShell(s, tt, func() { s.setExplicitOff(true) })
		onShell(s, tt, func() { s.setQueue(&types.Queue{Queue: []types.Track{queued, plain}}) })
		e := &emitter{update: s.update, s: s}
		e.Emit(app.WireEvent("player:unavailable", payload))
		settle(tt)
		if !tt.HasText(want) {
			t.Errorf("%s: want %q, toasts %+v", payload, want, s.toasts.items)
		}
	}
}

// A play pressed in a list fails before the window's playback state or
// queue holds the song (aria.fm-aziy): the line still names the song that
// was asked for, and says the player went on without it.
func TestARefusedPlayFromAListNamesTheSongAskedFor(t *testing.T) {
	asked := song("Snowblood", nil)
	asked.ID, asked.URI = "snow1", "provider:track:snow1"
	s, tt, played := rowStage(t, trackRowOpts{}, song("Quiet Room", nil), asked)
	pressRow(t, tt, "Snowblood")
	if len(*played) != 1 {
		t.Fatalf("pressing the row made %d plays", len(*played))
	}
	e := &emitter{update: s.update, s: s}
	e.Emit(app.WireEvent("player:unavailable", `{"track":"provider:track:snow1"}`))
	settle(tt)
	const want = "Couldn't play “Snowblood”, so it was skipped."
	if !tt.HasText(want) {
		t.Errorf("want %q, toasts %+v", want, s.toasts.items)
	}
	shot(t, tt, "unavailable-asked-for")
}

// An account that gets no sound here is told so once, whose doing it is and
// what still works, with the way to another device (aria.fm-c7r6).
func TestARefusedAccountIsToldOnceAndOfferedDevices(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := &emitter{update: s.update, s: s}
	e.Emit(app.AccountRefused{})
	e.Emit(app.AccountRefused{})
	settle(tt)
	if !tt.HasText(refusedMessage) || len(s.toasts.items) != 1 {
		t.Fatalf("want one %q, toasts %+v", refusedMessage, s.toasts.items)
	}
	shot(t, tt, "refused-account")
	tap(t, tt, "Choose a device")
	if !s.devicesOpen {
		t.Error("the devices panel did not open")
	}
}

// App paused because song after song would not load (aria.fm-onez): the
// toast says so, and why it is not the listener's doing, with a way to see
// whether the service is down for everyone.
func TestHeldPlaybackSaysWhy(t *testing.T) {
	var opened []string
	old := openLink
	openLink = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openLink = old })
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := &emitter{update: s.update, s: s}
	e.Emit(app.PlaybackHeld{})
	settle(tt)
	const want = "Spotify isn't loading songs right now, so playback paused."
	if !tt.HasText(want) {
		t.Fatalf("want %q, toasts %+v", want, s.toasts.items)
	}
	shot(t, tt, "held-playback")
	tap(t, tt, "Check for outages")
	if len(opened) != 1 || opened[0] != outageStatusURL {
		t.Errorf("opened %q, want the outage page", opened)
	}
}

func TestAllowExplicitContentIsOnUntilSwitchedOff(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	onShell(s, tt, func() { s.prefs().tab = "playback" })
	settle(tt)
	shot(t, tt, "prefs-playback-explicit")
	if !tt.HasText("Allow explicit content") || !tt.HasText("Off skips songs marked explicit, and says so when it does.") {
		t.Fatalf("no explicit row: %q", tt.Texts())
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "Allow explicit content"); ok && !sw.Checked {
		t.Error("the switch starts off")
	}
	if s.explicitOff() {
		t.Fatal("explicit content starts off")
	}
	called(calls)
	clickToggle(t, tt, 1280, "Allow explicit content")
	settle(tt)
	if got := strings.Join(called(calls), " "); !strings.Contains(got, "set-allow-explicit:off") {
		t.Errorf("switching it off called %q", got)
	}
	if !s.explicitOff() || !s.b.(*fixture).settings.Playback.ExplicitOff {
		t.Error("switched off, and the rows or the store still allow it")
	}
	clickToggle(t, tt, 1280, "Allow explicit content")
	settle(tt)
	if got := strings.Join(called(calls), " "); !strings.Contains(got, "set-allow-explicit:on") || s.explicitOff() {
		t.Errorf("switching it back on called %q, off=%v", got, s.explicitOff())
	}
	// A save that fails puts the switch and the rows back.
	s.b.(*fixture).failSet = true
	clickToggle(t, tt, 1280, "Allow explicit content")
	settle(tt)
	if s.explicitOff() || s.prefs().settings.Playback.ExplicitOff || !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("after a failed save: rows off=%v, switch off=%v, %q", s.explicitOff(), s.prefs().settings.Playback.ExplicitOff, tt.Texts())
	}
}

// The stored switch reaches the rows without a visit to Preferences.
func TestStoredExplicitOffReachesTheRows(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	f.GetSettings()
	f.settings.Playback.ExplicitOff = true
	onShell(s, tt, func() { s.forget("settings") })
	*featureState(s, "explicit-prefs", func() *explicitPrefs { return &explicitPrefs{} }) = explicitPrefs{}
	s.explicitOff()
	settle(tt)
	if !s.explicitOff() {
		t.Error("the stored setting did not reach the rows")
	}
}
