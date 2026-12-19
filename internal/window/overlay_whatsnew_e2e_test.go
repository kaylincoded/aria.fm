package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/whatsnew"
)

// e2e/whatsnew-modal.spec.ts: the modal bounds its height, so in a short
// window both ends and the close button stay on screen and a long release
// scrolls its bullets rather than spilling.

func manyBulletNotes() *whatsnew.Notes {
	n := &whatsnew.Notes{Version: "v0.7.4", ChangelogURL: "https://aria.fm/changelog"}
	for i := range 12 {
		n.Bullets = append(n.Bullets, fmt.Sprintf("✨ Bullet number %d — with a supporting line long enough to wrap onto a second row in the modal", i+1))
	}
	return n
}

func openWhatsNew(t *testing.T, w, h int, notes *whatsnew.Notes) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	s.b.(*fixture).conn.notes = notes
	s.pendingWhatsNew()
	settle(tt)
	return s, tt
}

func inWindow(t *testing.T, tt *ui.Tester, label string, w, h int) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q", label)
	}
	if r.Y < 0 || r.Y+r.H > float32(h) || r.X < 0 || r.X+r.W > float32(w) {
		t.Errorf("%q at %v is off a %dx%d window", label, r, w, h)
	}
	return r
}

// both ends stay on screen in a short window
func TestWhatsNewBothEndsInAShortWindow(t *testing.T) {
	_, tt := openWhatsNew(t, 1400, 580, manyBulletNotes())
	inWindow(t, tt, "What's new in v0.7.4", 1400, 580)
	inWindow(t, tt, "Full changelog", 1400, 580)
}

// the close button is reachable in a short window
func TestWhatsNewCloseInAShortWindow(t *testing.T) {
	_, tt := openWhatsNew(t, 1400, 520, manyBulletNotes())
	inWindow(t, tt, "Close what's new", 1400, 520)
	if err := tt.Click("Close what's new"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("What's new in v0.7.4") {
		t.Error("Close left the modal up")
	}
}

// a long release scrolls instead of spilling; the scrollbar does not reach
// the close button
func TestWhatsNewLongReleaseScrolls(t *testing.T) {
	_, tt := openWhatsNew(t, 1400, 600, manyBulletNotes())
	inWindow(t, tt, "What's new in v0.7.4", 1400, 600)
	link := inWindow(t, tt, "Full changelog", 1400, 600)
	last, _ := tt.Find("Bullet number 12")
	if last.Y+last.H <= link.Y {
		t.Fatalf("twelve bullets fit above the link at 600px: nothing to scroll")
	}
	first, ok := tt.Find("Bullet number 1")
	if !ok {
		t.Fatalf("no first bullet: %q", tt.Texts())
	}
	close, _ := tt.Find("Close what's new")
	if first.Y <= close.Y+close.H {
		t.Errorf("the bullets start at %v, under the close button at %v", first.Y, close.Y+close.H)
	}
	for range 20 {
		tt.Scroll(ui.Point{X: first.X + 20, Y: first.Y + 20}, 0, 200)
		settle(tt)
	}
	last, _ = tt.Find("Bullet number 12")
	if last.Y+last.H > link.Y || last.Y < first.Y-1 {
		t.Errorf("scrolled to the end, bullet 12 is at %v, outside the list (link at %v)", last, link.Y)
	}
	inWindow(t, tt, "Full changelog", 1400, 600)
}

// a normal window does not scroll
func TestWhatsNewNormalWindowFits(t *testing.T) {
	_, tt := openWhatsNew(t, 1280, 900, fixtureNotes)
	last, _ := tt.Find("Lyrics scroll with the song.")
	link, _ := tt.Find("Full changelog")
	if last.Y+last.H > link.Y {
		t.Errorf("three bullets overflow a 900px window: last ends at %v, link at %v", last.Y+last.H, link.Y)
	}
}
