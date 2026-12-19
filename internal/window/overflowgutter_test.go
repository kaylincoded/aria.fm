package window

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/whatsnew"
	"aria.fm/pkg/types"
)

// The scrollers the 0.8.x app writes `overflow-y-auto` without
// `scrollbar-gutter` (QueuePanel.tsx:77, CommandPalette.tsx:537,
// PreferencesModal.tsx:148, CreditsModal.tsx:93, WhatsNew.tsx:38,
// LyricsPage.tsx) give their 10px scrollbar (globals.css) room only while
// they have something to scroll: their content is 10 narrower then. MyGo's
// bar floats, so here the content kept its whole width (aria.fm-i24e.33).
// Each surface is opened with content that fits and with content that
// overflows, and a full-width element in it is measured.
func TestScrollersGiveTheirBarRoomOnlyWhileTheyOverflow(t *testing.T) {
	playlists := func(n int) []types.Playlist {
		var out []types.Playlist
		for i := range n {
			out = append(out, types.Playlist{ID: "pl-w" + itoa(i), Name: "Wintering " + itoa(i+1)})
		}
		return out
	}
	one := &whatsnew.Notes{Version: "v0.7.4", Bullets: []string{"✨ Bullet number 1 — with a supporting line long enough to wrap onto a second row in the modal"}}
	for _, c := range []struct {
		surface, key, label string
		open                func(t *testing.T, overflow bool) (*Shell, *ui.Tester)
		// centered: the content is a centered column of a fixed width,
		// which moves half the bar's room to the left rather than
		// narrowing.
		centered bool
	}{
		{"the queue panel", "queue-list", "Hollow Static", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			h := 800
			if overflow {
				h = 330
			}
			s, tt, _ := newTestShell(t, 1280, h, false)
			poke(s, func() { s.queueOpen = true })
			settle(tt)
			return s, tt
		}, false},
		{"the Preferences pane", "prefs-pane", "Check for updates on launch", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			h := 800
			if overflow {
				h = 330
			}
			// With the media controls' and Now playing's rows
			// (aria.fm-0hrx.22, aria.fm-0hrx.7) General overruns the
			// dialog's 520 at any height. Where the system has no media
			// controls to switch (macOS, Windows) it has one row fewer and
			// fits: that is the General that fits here.
			s, tt, _ := newTestShell(t, 1280, h, false)
			s.b.(*fixture).noMediaControls = !overflow
			poke(s, func() { s.preferencesOpen = true })
			settle(tt)
			return s, tt
		}, false},
		{"What's New", "whats-new", "Bullet number 1", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			n := one
			if overflow {
				n = manyBulletNotes()
			}
			return openWhatsNew(t, 1400, 580, n)
		}, false},
		{"the palette's list", "palette-list", "Wintering 1", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			n := 1
			if overflow {
				n = 6
			}
			s, tt, _ := newTestShell(t, 1280, 400, false)
			poke(s, func() {
				s.cache["user:playlists"] = &loaded{v: playlists(n), done: true}
				s.openPalette()
			})
			settle(tt)
			tt.Type("wintering")
			settle(tt)
			tt.Advance(paletteDebounce + 20*time.Millisecond)
			settle(tt)
			return s, tt
		}, false},
		{"the credits", "credits", "PERFORMERS", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			h := 800
			if overflow {
				h = 300
			}
			s, tt, _ := newTestShell(t, 1280, h, false)
			tr := fixtureSongs[0]
			poke(s, func() { s.creditsFor = &tr })
			settle(tt)
			return s, tt
		}, false},
		{"the lyrics", "lyrics-plain", "You talk in your sleep again", func(t *testing.T, overflow bool) (*Shell, *ui.Tester) {
			h := 900
			if overflow {
				h = 300
			}
			s, tt, _ := newTestShell(t, 1280, h, false)
			playing(s, tt, &fixtureSongs[0], 30_000)
			openLyrics(t, tt)
			settle(tt)
			return s, tt
		}, true},
	} {
		var width, center [2]float32
		for i, overflow := range []bool{false, true} {
			_, tt := c.open(t, overflow)
			r, ok := tt.Find(c.label)
			if !ok {
				t.Fatalf("%s: no %q: %q", c.surface, c.label, tt.Texts())
			}
			width[i], center[i] = r.W, r.X+r.W/2
			shot(t, tt, "gutter-"+c.key+map[bool]string{false: "-fits", true: "-overflows"}[overflow])
			// Whether the surface overflows: v0.11 read the scroller's
			// state the Shell kept under c.key, which a 1.0 scroller
			// keeps itself (gutterWhileOverflowing). A scroll over the
			// label moves it only where there is something to scroll
			// (aria.fm-gt8g).
			tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 40)
			settle(tt)
			moved := false
			if r2, ok := tt.Find(c.label); !ok || r2.Y != r.Y {
				moved = true
			}
			if moved != overflow {
				t.Fatalf("setup, %s: overflowing is %v, want %v", c.surface, moved, overflow)
			}
		}
		if c.centered {
			if !near1(center[1], center[0]-scrollGutter/2) || !near1(width[1], width[0]) {
				t.Errorf("%s: %q is centered on x=%.1f when it fits and on %.1f when it overflows (%.1f and %.1f wide); the 0.8.x app's moves %d left, half its scrollbar's room",
					c.surface, c.label, center[0], center[1], width[0], width[1], scrollGutter/2)
			}
			continue
		}
		if !near1(width[1], width[0]-scrollGutter) {
			t.Errorf("%s: %q is %.1f wide when it fits and %.1f when it overflows; the 0.8.x app's is %d narrower then, its scrollbar's room",
				c.surface, c.label, width[0], width[1], scrollGutter)
		}
	}
}

// A panel whose content shrinks to fit inside a scroller of the same size
// lets go of the gutter its overflow brought: the queue drained to one
// track behind what plays, the devices down to two. The gutter held while
// the scroller's size stayed, as the Preferences pane's did across its
// tabs before it was given its tab as the release key (aria.fm-gt8g.19).
func TestPanelsLetGoOfTheGutterWhenTheirContentFits(t *testing.T) {
	for _, c := range []struct {
		panel, label string
		open         func(s *Shell)
		shrink       func(s *Shell)
	}{
		{"queue", "Hollow Static", func(s *Shell) { s.queueOpen = true }, func(s *Shell) {
			s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3], Queue: []types.Track{fixtureQueued}, Queued: 1, QueuedAt: []int{0}})
		}},
		{"devices", "Kitchen speaker", func(s *Shell) { s.showPanel(panelDevices) }, func(s *Shell) {
			s.cache[devicesKey] = &loaded{v: &app.Devices{Here: fixtureHere, List: slices.Clone(fixtureDeviceList[:2])}, done: true}
		}},
	} {
		t.Run(c.panel, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 330, false)
			poke(s, func() { c.open(s) })
			arrive(tt)
			r, ok := tt.Find(c.label)
			if !ok {
				t.Fatalf("no %q: %q", c.label, tt.Texts())
			}
			// Setup: the panel overflows at this height.
			tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 40)
			settle(tt)
			if r2, ok := tt.Find(c.label); ok && r2.Y == r.Y {
				t.Fatalf("setup: the %s panel doesn't overflow at 330 high", c.panel)
			}
			poke(s, func() { c.shrink(s) })
			arrive(tt)
			r2, ok := tt.Find(c.label)
			if !ok {
				t.Fatalf("after the content shrank, no %q: %q", c.label, tt.Texts())
			}
			shot(t, tt, "gutter-"+c.panel+"-shrunk")
			if !near1(r2.W, r.W+scrollGutter) {
				t.Errorf("%q is %.1f wide while the %s panel overflows and %.1f once its content fits; it should take back the gutter's %d",
					c.label, r.W, c.panel, r2.W, scrollGutter)
			}
		})
	}
}
