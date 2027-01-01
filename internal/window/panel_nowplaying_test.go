package window

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// openNowPlaying opens the panel from its button in the bar.
func openNowPlaying(t *testing.T, s *Shell, tt *ui.Tester) {
	t.Helper()
	tap(t, tt, "Toggle now playing")
	if !s.nowPlayingOpen {
		t.Fatal("the bar's button didn't open the panel")
	}
}

// nowLines is the lines the lyrics card holds, top to bottom: the texts
// between the card's link and the next card's heading.
func nowLines(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	texts := tt.Texts()
	from := slices.Index(texts, "LYRICS")
	if from < 0 {
		t.Fatalf("no lyrics card among %q", texts)
	}
	var lines []string
	for _, text := range texts[from+1:] {
		switch text {
		case "Show lyrics":
			continue
		case "ABOUT THE ARTIST":
			return lines
		}
		lines = append(lines, text)
	}
	t.Fatalf("the lyrics card is not followed by the artist's: %q", texts)
	return nil
}

// inNowPanel is where the first element named name is in the panel: the
// page under the panel and the bar have rows and hearts of the same names,
// and are built before it.
func inNowPanel(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	in := false
	for _, a := range tt.AccessAll() {
		in = in || a.Name == "Close now playing"
		if in && a.Name == name && a.Bounds.W > 0 {
			return a.Bounds
		}
	}
	t.Fatalf("no %q in the panel", name)
	return ui.Rect{}
}

// nowCards are the cards' headings, in the panel's order.
var nowCards = []string{"LYRICS", "ABOUT THE ARTIST", "CREDITS", "NEXT IN QUEUE"}

// The panel opens from the bar, in the queue panel's place, and says what
// there is to say about the song: its name, its artist, the line being
// sung and the ones after it, how many listen to the artist, the first
// credits, and what plays next (aria.fm-0hrx.7).
func TestNowPlayingPanelOpens(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1100, false)
	if tt.HasText("ABOUT THE ARTIST") {
		t.Fatal("the panel is up before anyone opened it")
	}
	openNowPlaying(t, s, tt)
	for _, want := range []string{
		"Now playing", "Pale Moonlight",
		"LYRICS", "Show lyrics",
		"ABOUT THE ARTIST", "Open artist", "1,284,000 monthly listeners",
		"CREDITS", "Show all", "Rory Rodriguez", "Writers", "Producer, vocal producer",
		"NEXT IN QUEUE", "Open queue", "Neon Grave",
	} {
		if !shows(tt, want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// 2:30 into the fixture's song: the line that started at 2:24.5, and
	// the next three that have words.
	want := []string{"Counting all the ways I lost you", "Pale moonlight", "Pale moonlight", "I was never good at letting go"}
	if got := nowLines(t, tt); !slices.Equal(got, want) {
		t.Errorf("the lyrics card holds %q, want %q", got, want)
	}
	// It stands where the queue panel does: the right 320 of the window,
	// from its top.
	head := place(t, tt, "Close now playing")
	if head.X < 1280-320 || head.X+head.W > 1280 || head.Y > 40 {
		t.Errorf("the panel's close button is at %+v, outside the right 320 of the window's top", head)
	}
	shot(t, tt, "now-playing-1280")
}

// The next song's row is its names: the heart and the duration took the room
// most titles need (aria.fm-kw5t.8). The queue's own rows keep both.
func TestNowPlayingNextSongHasRoomForItsName(t *testing.T) {
	const title = "Running Up That Hill (A Deal With God)"
	s, tt, _ := newTestShell(t, 1280, 1500, false)
	openNowPlaying(t, s, tt)
	edit(s, tt, func() {
		q := *queueState(s).q
		q.Queue = slices.Clone(q.Queue)
		q.Queue[0].Name, q.Queue[0].URI = title, "a-long-name"
		queueState(s).q = &q
	})
	clock := fmtClock(queueState(s).q.Queue[0].DurationMs)
	// Texts holds a button's name too, as its tooltip's.
	after := func(from string) []string {
		texts := tt.Texts()
		return texts[slices.Index(texts, from)+1:]
	}
	heart := func(n string) bool { return strings.HasSuffix(n, " Liked Songs") }
	texts := after("Open queue")
	if !slices.Contains(texts, title) {
		t.Fatalf("no %q among %q", title, texts)
	}
	if slices.Contains(texts, clock) {
		t.Errorf("the next song shows its duration %s: %q", clock, texts)
	}
	if slices.ContainsFunc(texts, heart) {
		t.Errorf("the next song has a heart: %q", texts)
	}
	shot(t, tt, "now-next-row")
	tap(t, tt, "Open queue")
	texts = after("Close queue")
	if !slices.Contains(texts, clock) || !slices.ContainsFunc(texts, heart) {
		t.Errorf("the queue's rows lost their hearts or durations: %q", texts)
	}
}

// A long second artist took the whole line with it: "Justice, …" on a card
// with room for most of "King Gizzard & The Lizard Wizard"
// (aria.fm-kw5t.10).
func TestNextSongsArtistsFillTheirLine(t *testing.T) {
	names := []string{"Justice", "King Gizzard & The Lizard Wizard", "SZA", "Tame Impala"}
	s, tt, _ := newTestShell(t, 1280, 1500, false)
	openNowPlaying(t, s, tt)
	edit(s, tt, func() {
		q := *queueState(s).q
		q.Queue = slices.Clone(q.Queue)
		q.Queue[0].URI, q.Queue[0].Artists = "four-artists", nil
		for _, n := range names {
			q.Queue[0].Artists = append(q.Queue[0].Artists, types.Artist{ID: n, Name: n})
		}
		queueState(s).q = &q
	})
	// The card's first frame has the names where the next ones do.
	shot(t, tt, "now-next-artists-first")
	first := tt.Image()
	settle(tt)
	shot(t, tt, "now-next-artists")
	second := place(t, tt, names[1])
	// Up to the last letters, where the ellipsis goes.
	after, moved := tt.Image(), 0
	for y := int(second.Y); y < int(second.Y+second.H); y++ {
		for x := int(second.X) - 45; x < int(second.X+second.W)-30; x++ {
			if first.RGBAAt(x, y) != after.RGBAAt(x, y) {
				moved++
			}
		}
	}
	if moved > 0 {
		t.Errorf("the names are drawn elsewhere on their first frame: %d pixels differ", moved)
	}
	// The row ends 8 inside the card's own 14 and its edge, the card 16
	// inside the panel.
	end := float32(1280 - 16 - 1 - 14 - 8)
	if left := end - (second.X + second.W); left < 0 || left > 2*linkRingRoom+2 {
		t.Errorf("the second artist ends at x=%.0f, want it at the row's end, %.0f", second.X+second.W, end)
	}
	if tt.HasText(names[2]) || tt.HasText("…") {
		t.Errorf("something follows the cut name: %q", tt.Texts())
	}
}

// What ends a line of names, by the room after the last whole one.
func TestArtistCutNeedsRoomForAFewLetters(t *testing.T) {
	const space = 3
	names := []float32{100, 200}
	sep, ell := artistWidth(ui.Span{Text: ","})+space, artistWidth(ui.Span{Text: "…"})
	for _, c := range []struct {
		room float32
		want int
	}{
		{sep + artistCutMin, artistsTailCut},
		{sep + artistCutMin - 1, artistsTailComma},
		{sep + ell, artistsTailComma},
		{sep + ell - 2, artistsTailBare},
	} {
		if got := artistsThatFit(names, names[0]+c.room, space); got != (artistsFit{1, c.want}) {
			t.Errorf("%.1f after the first name: %+v, want one name and tail %d", c.room, got, c.want)
		}
	}
}

// Its button is the last of the bar's panel buttons, and the panel and the
// queue's share one place: opening either shuts the other.
func TestNowPlayingButtonFollowsTheQueues(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	queue, now := place(t, tt, "Toggle queue"), place(t, tt, "Toggle now playing")
	if now.X < queue.X+queue.W || now.Y != queue.Y {
		t.Errorf("the queue's button is at %+v and now playing's at %+v, want it next on the same line", queue, now)
	}
	tap(t, tt, "Toggle queue")
	// The bar's buttons are under whichever panel is up, as they are under
	// the queue's: the keyboard and the other panel's own links are what
	// reach across.
	edit(s, tt, func() { s.togglePanel(panelNowPlaying) })
	arrive(tt)
	if s.queueOpen || !s.nowPlayingOpen || !shows(tt, "ABOUT THE ARTIST") || tt.HasText("NEXT IN QUEUE (2)") {
		t.Errorf("now playing over the queue: queue open %v, now playing open %v", s.queueOpen, s.nowPlayingOpen)
	}
	edit(s, tt, func() { s.togglePanel(panelQueue) })
	arrive(tt)
	if !s.queueOpen || s.nowPlayingOpen || shows(tt, "ABOUT THE ARTIST") {
		t.Errorf("the queue over now playing: queue open %v, now playing open %v", s.queueOpen, s.nowPlayingOpen)
	}
}

// The bar's right cell, as the frame draws it: the time, then the panel
// buttons with Now playing last of the three, the speaker and the slider,
// left to right on one line and none over another, all inside the cell
// and clear of the transport. Lyrics have no button there: they open from
// the Now playing panel (aria.fm-0hrx.27). From md to lg the cell has no
// time, and the buttons stand 8 apart at every width.
func TestTheBarsRightCellInOrder(t *testing.T) {
	for _, w := range []int{1600, 1280, 1024, 1023, 900, 768} {
		_, tt, _ := newTestShell(t, w, 800, false)
		arrive(tt)
		if _, ok := tt.Find("Lyrics"); ok {
			t.Errorf("%d wide: the bar has a lyrics button", w)
		}
		labels := []string{"Toggle devices", "Toggle queue", "Toggle now playing", "Mute", "Volume"}
		side := float32(barSideMD)
		if w >= bpLG {
			labels = append([]string{"2:31 /", "Show time left"}, labels...)
			side = barSideLG
		}
		repeat := place(t, tt, "Repeat off")
		prev := ui.Rect{X: repeat.X + repeat.W}
		mid := repeat.Y + repeat.H/2
		for i, label := range labels {
			r := place(t, tt, label)
			if r.X < prev.X+prev.W {
				t.Errorf("%d wide: %q at %+v runs into what stands before it, %+v", w, label, r, prev)
			}
			if i == 0 && r.X < float32(w)-16-side {
				t.Errorf("%d wide: %q starts at %.1f, outside the cell from %.1f", w, label, r.X, float32(w)-16-side)
			}
			if c := r.Y + r.H/2; c < mid-1 || c > mid+1 {
				t.Errorf("%d wide: %q is centered at y=%.1f, the transport at %.1f", w, label, c, mid)
			}
			if i > 0 && strings.HasPrefix(labels[i-1], "Toggle ") && r.X != prev.X+prev.W+8 {
				t.Errorf("%d wide: %q is at %.1f, not 8 after what stands before it, ending at %.1f", w, label, r.X, prev.X+prev.W)
			}
			prev = r
		}
		if prev.X+prev.W != float32(w)-16 {
			t.Errorf("%d wide: the slider ends at %.1f, the bar's padding at %d", w, prev.X+prev.W, w-16)
		}
	}
}

// Below md the bar's panel buttons are in its More sheet, and the panel's
// is there after the queue's.
func TestNowPlayingButtonInTheMoreSheet(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 800, false)
	if _, ok := tt.Find("Toggle now playing"); ok {
		t.Fatal("the narrow bar seats the panel's button inline")
	}
	tap(t, tt, "More controls")
	queue, now := place(t, tt, "Toggle queue"), place(t, tt, "Toggle now playing")
	if now.X < queue.X+queue.W {
		t.Errorf("in the sheet the queue's button is at %+v and now playing's at %+v", queue, now)
	}
	tap(t, tt, "Toggle now playing")
	if !s.nowPlayingOpen || s.moreOpen {
		t.Errorf("after the sheet's button: panel open %v, sheet open %v", s.nowPlayingOpen, s.moreOpen)
	}
}

// The close button shuts it.
func TestNowPlayingPanelCloses(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openNowPlaying(t, s, tt)
	tap(t, tt, "Close now playing")
	if s.nowPlayingOpen || tt.HasText("ABOUT THE ARTIST") {
		t.Errorf("the panel stayed up: open %v", s.nowPlayingOpen)
	}
}

// The lyrics card follows the song: the line being sung is its first, and
// between two verses it holds the lines to come.
func TestNowPlayingLyricsFollowTheSong(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1100, false)
	openNowPlaying(t, s, tt)
	// The card asks for its own next frame: nothing else moves the window
	// here but the clock.
	tt.Advance(20 * time.Second) // 2:50
	// The fourth line, too long for the card's width, wraps to two rows and
	// so is left for the next lines; the card never cuts one short
	// (aria.fm-0hrx.29).
	want := []string{"I was never good at letting go", "I was never good at it at all", "Pale moonlight on the water"}
	if got := nowLines(t, tt); !slices.Equal(got, want) {
		t.Errorf("at 2:50 the card holds %q, want %q", got, want)
	}
	// The last line: the card is as tall with one line as with four, so
	// the cards under it stay where they were.
	before := place(t, tt, "ABOUT THE ARTIST")
	playing(s, tt, &fixtureSongs[3], 200_000)
	if got := nowLines(t, tt); !slices.Equal(got, []string{"And the empty hallway keeps your shadow still"}) {
		t.Errorf("at 3:20 the card holds %q, want the last line alone", got)
	}
	if r := found(t, tt, "And the empty hallway keeps your shadow still"); r.H < 2*nowLyricSize.line-1 {
		t.Errorf("the long last line is %v high: one row, cut short", r.H)
	}
	if after := place(t, tt, "ABOUT THE ARTIST"); after != before {
		t.Errorf("the artist's card moved from %+v to %+v as the lyrics ran out", before, after)
	}
}

// What the card holds, by where the song is. The first line is lit only
// when it is the one being sung.
func TestNowLyricWindow(t *testing.T) {
	lines := func(words ...string) []types.LyricsLine {
		out := make([]types.LyricsLine, len(words))
		for i, w := range words {
			out[i].Words = w
		}
		return out
	}
	all := lines("one", "two", "", "three", "four", "five")
	for _, tc := range []struct {
		name   string
		active int
		want   []string
		sung   bool
	}{
		{"before the first line, and lyrics with no times", -1, []string{"one", "two", "three", "four"}, false},
		{"on a line", 1, []string{"two", "three", "four", "five"}, true},
		{"on a gap between verses", 2, []string{"three", "four", "five"}, false},
		{"on the last line", 5, []string{"five"}, true},
	} {
		got, sung := nowLyricWindow(all, tc.active)
		if !slices.Equal(got, tc.want) || sung != tc.sung {
			t.Errorf("%s: %q sung %v, want %q sung %v", tc.name, got, sung, tc.want, tc.sung)
		}
	}
	if got, _ := nowLyricWindow(lines("", " "), -1); len(got) != 0 {
		t.Errorf("lyrics with no words gave %q", got)
	}
}

// Lyrics with no times show the song's first lines.
func TestNowPlayingLyricsWithoutTimes(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1100, false)
	playing(s, tt, &fixtureSongs[0], 90_000)
	openNowPlaying(t, s, tt)
	want := []string{"You talk in your sleep again", "Half a name and a room number", "I don't ask who you're calling", "I just turn the light back off"}
	if got := nowLines(t, tt); !slices.Equal(got, want) {
		t.Errorf("the card holds %q, want %q", got, want)
	}
}

// A card with nothing to say stays, and says so: no lyrics, lyrics that
// failed, no credits, credits that failed, nothing queued. Its link is
// grayed and opens nothing. This replaced "a card with nothing to say is
// not drawn", deliberately: the card coming and going with the track was
// reported in-app as jarring. A read that failed said the song had none
// until aria.fm-dpa4.14: a refused read of Ocean Avenue said it had no
// lyrics, which it had; it now says the read failed and is made again.
func TestNowPlayingCardWithNothingToSaySaysSo(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(f *fixture)
		song    *types.Track
		says    string
		link    string
	}{
		{"a song with no lyrics", nil, &fixtureSongs[4], "Lyrics aren't available for this song.", "Show lyrics"},
		{"lyrics that could not be read", nil, &fixtureSongs[5], nowLyricsFailedLine, "Show lyrics"},
		{"a song with no credits", func(f *fixture) { f.conn.creditsNone = true }, &fixtureSongs[3], "No credits for this song.", "Show all credits"},
		{"credits that could not be read", func(f *fixture) { f.conn.creditsFail = true }, &fixtureSongs[3], nowCreditsFailedLine, "Show all credits"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 1100, false)
			if tc.arrange != nil {
				tc.arrange(s.b.(*fixture))
			}
			playing(s, tt, tc.song, 1_000)
			openNowPlaying(t, s, tt)
			for _, card := range nowCards {
				if !shows(tt, card) {
					t.Errorf("no %s card among %q", card, tt.Texts())
				}
			}
			if !tt.HasText(tc.says) {
				t.Errorf("no %q among %q", tc.says, tt.Texts())
			}
			r := inNowPanel(t, tt, tc.link)
			tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			settle(tt)
			if s.lyricsOpen || s.creditsFor != nil {
				t.Errorf("the grayed %q opened something", tc.link)
			}
			if len(s.toasts.items) != 0 {
				t.Errorf("the panel toasted %+v for a card it had nothing to put in", s.toasts.items)
			}
		})
	}
	t.Run("nothing queued", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 1100, false)
		openNowPlaying(t, s, tt)
		edit(s, tt, func() { s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3]}) })
		settle(tt)
		if !shows(tt, "NEXT IN QUEUE") || !tt.HasText("Nothing is queued after this song.") {
			t.Errorf("the queue card doesn't say it's empty: %q", tt.Texts())
		}
	})
	// An artist whose listeners aren't known keeps the card, which has the
	// name to say, and the line for the number is blank.
	t.Run("listeners not known", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 1100, false)
		song := fixtureSongs[3]
		song.Artists = []types.Artist{{ID: "ar-unheard", Name: "Nobody Yet"}}
		playing(s, tt, &song, 1_000)
		openNowPlaying(t, s, tt)
		if !shows(tt, "ABOUT THE ARTIST") || !tt.HasText("Nobody Yet") {
			t.Fatalf("no card for the artist among %q", tt.Texts())
		}
		for _, text := range tt.Texts() {
			if strings.Contains(text, "monthly listeners") {
				t.Errorf("a number nobody gave: %q", text)
			}
		}
	})
}

// slowLyrics holds the lyrics back until its gate opens.
type slowLyrics struct {
	Backend
	gate chan struct{}
}

func (b *slowLyrics) GetLyrics(uri string) (*types.Lyrics, error) {
	holdOn(b.gate)
	return b.Backend.GetLyrics(uri)
}

// The cards stand while what they say is read, in their places: the lyrics
// card a skeleton of its four lines, and nothing under it moves when the
// lyrics come. This replaced "the cards come together once the lyrics and
// credits are known", deliberately: they vanished at every track and
// flashed back, reported in-app.
func TestNowPlayingCardsStandWhileTheyLoad(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1100, false)
	gate := make(chan struct{})
	s.b = &slowLyrics{Backend: s.b, gate: gate}
	openNowPlaying(t, s, tt)
	for _, card := range nowCards {
		if !shows(tt, card) {
			t.Errorf("no %s card while the lyrics are still out: %q", card, tt.Texts())
		}
	}
	if got := nowLines(t, tt); len(got) != 0 {
		t.Errorf("the lyrics card holds %q before the lyrics came", got)
	}
	shot(t, tt, "now-playing-loading")
	credits := place(t, tt, "CREDITS")
	openGate(gate)
	arrive(tt)
	if got := nowLines(t, tt); len(got) == 0 {
		t.Error("no lines once the lyrics were back")
	}
	if after := place(t, tt, "CREDITS"); after.Y != credits.Y {
		t.Errorf("the credits card moved from %v to %v when the lyrics came", credits.Y, after.Y)
	}

	// The next song's cards stand the same way, and the last song's lines
	// are not left under its name meanwhile.
	gate = make(chan struct{})
	s.b = &slowLyrics{Backend: s.b, gate: gate}
	playing(s, tt, &fixtureSongs[0], 0)
	for _, card := range nowCards {
		if !shows(tt, card) {
			t.Errorf("the %s card went with the last song", card)
		}
	}
	if got := nowLines(t, tt); len(got) != 0 {
		t.Errorf("the last song's lines %q under the next one's name", got)
	}
	openGate(gate)
	arrive(tt)
	if got := nowLines(t, tt); len(got) == 0 || got[0] != "You talk in your sleep again" {
		t.Errorf("the next song's lyrics card holds %q", got)
	}
}

// Each card's link goes to the whole of what the card is about.
func TestNowPlayingLinks(t *testing.T) {
	t.Run("Show lyrics opens the lyrics view", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 1100, false)
		openNowPlaying(t, s, tt)
		tap(t, tt, "Show lyrics")
		// The view is the page, which the panel lies over: it shuts.
		if !s.lyricsOpen || s.nowPlayingOpen {
			t.Errorf("lyrics open %v, panel open %v", s.lyricsOpen, s.nowPlayingOpen)
		}
		if _, ok := tt.Find("Close lyrics"); !ok {
			t.Errorf("no lyrics view among %q", tt.Texts())
		}
	})
	// Beside the page, the panel stays as the page changes; over it, the
	// panel shuts so the page it opened shows (aria.fm-hscg: it shut in
	// both, from the TSX, where it always lay over the page).
	for _, c := range []struct {
		w      int
		docked bool
	}{{1280, true}, {900, false}} {
		for _, link := range []string{"Open artist Dayseeker", "Dayseeker"} {
			t.Run(fmt.Sprintf("%s at %d opens the artist's page", link, c.w), func(t *testing.T) {
				s, tt, _ := newTestShell(t, c.w, 1100, false)
				openNowPlaying(t, s, tt)
				if s.docked() != c.docked {
					t.Fatalf("docked %v at %d, the case wants %v", s.docked(), c.w, c.docked)
				}
				r := inNowPanel(t, tt, link)
				at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
				tt.Press(at, 0)
				tt.Release(at)
				arrive(tt)
				if r := s.nav.current(); r.kind != "artist" || r.id != fixtureSongs[3].Artists[0].ID {
					t.Errorf("the page is %+v, want the artist's", r)
				}
				if s.nowPlayingOpen != c.docked {
					t.Errorf("panel open %v, want %v (docked %v)", s.nowPlayingOpen, c.docked, c.docked)
				}
			})
		}
	}
	t.Run("Show all opens the credits dialog", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 1100, false)
		openNowPlaying(t, s, tt)
		if shows(tt, "Gino Sgambelluri") {
			t.Fatal("the card names a fourth person")
		}
		tap(t, tt, "Show all credits")
		if s.creditsFor == nil || s.creditsFor.URI != fixtureSongs[3].URI {
			t.Fatalf("the credits dialog is asked for %+v", s.creditsFor)
		}
		// The dialog names everyone, the fourth on as well.
		if !tt.HasText("Gino Sgambelluri") {
			t.Errorf("no credits dialog among %q", tt.Texts())
		}
		// Shutting it forgets the credits it read; the card keeps its own
		// while they are read again.
		edit(s, tt, func() { s.creditsFor = nil })
		tt.Frame()
		for _, card := range nowCards {
			if !shows(tt, card) {
				t.Errorf("the %s card blinked as the dialog shut", card)
			}
		}
	})
	// The artist's card is taller for its biography, and the last card is in
	// view in a window 1300 high, not 1100 (aria.fm-9ry6).
	t.Run("Open queue shows the queue panel", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 1300, false)
		openNowPlaying(t, s, tt)
		tap(t, tt, "Open queue")
		if !s.queueOpen || s.nowPlayingOpen || !tt.HasText("NEXT IN QUEUE (2)") {
			t.Errorf("queue open %v, panel open %v, texts %q", s.queueOpen, s.nowPlayingOpen, tt.Texts())
		}
	})
	t.Run("the next song's row plays the queue from there", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 1300, false)
		openNowPlaying(t, s, tt)
		drain(calls)
		// On its artwork: the name is a link to the album.
		row := inNowPanel(t, tt, "Neon Grave")
		tt.ClickAt(ui.Point{X: row.X + 24, Y: row.Y + row.H/2})
		if got := next(t, calls); got != "play-queue-at" {
			t.Errorf("the row called %q", got)
		}
	})
}

// The heart is the one every row has: it takes the song out of Liked Songs
// and puts it back.
func TestNowPlayingHeart(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1100, false)
	openNowPlaying(t, s, tt)
	// The first heart in the panel is the song's; the next is the queued
	// row's.
	heart := inNowPanel(t, tt, "Remove from Liked Songs")
	if lyrics := place(t, tt, "LYRICS"); heart.Y > lyrics.Y {
		t.Fatalf("no heart beside the song's name: the first is at %+v, under the lyrics at %+v", heart, lyrics)
	}
	tt.ClickAt(ui.Point{X: heart.X + heart.W/2, Y: heart.Y + heart.H/2})
	settle(tt)
	if saved, _ := s.isSaved(libTrack, fixtureSongs[3].ID); saved {
		t.Error("the heart left the song in Liked Songs")
	}
}

// Nothing playing: the panel says so, and its button opens Search.
func TestNowPlayingNothingPlaying(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	openNowPlaying(t, s, tt)
	if !shows(tt, "Nothing playing.") {
		t.Fatalf("no word for an empty player among %q", tt.Texts())
	}
	for _, card := range nowCards {
		if shows(tt, card) {
			t.Errorf("the %s card is drawn with nothing playing", card)
		}
	}
	shot(t, tt, "now-playing-idle")
	tap(t, tt, "Find something to play")
	if s.nav.primary() != "search" || s.nav.inside() { // its top; a way Back is history (aria.fm-hjy1)
		t.Errorf("the page is %+v, want Search", s.nav.current())
	}
	// Docked beside Search, it stays (aria.fm-hscg).
	if !s.docked() || !s.nowPlayingOpen {
		t.Errorf("docked %v, panel open %v: want it beside Search", s.docked(), s.nowPlayingOpen)
	}
}

// The panel is 320 wide in a window of any width, and nothing in it runs
// past its edges: a long name is cut, not let out.
func TestNowPlayingFitsANarrowWindow(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 1100, false)
	song := fixtureSongs[3]
	song.Name = "A Song Whose Name Goes On For A Good Deal Longer Than The Panel Is Wide"
	song.Artists = []types.Artist{{ID: fixtureSongs[3].Artists[0].ID, Name: "An Artist Whose Name Is Every Bit As Long As The Song's Own Name Was"}}
	playing(s, tt, &song, 150_000)
	edit(s, tt, func() { s.showPanel(panelNowPlaying) })
	arrive(tt)
	for _, text := range []string{
		"Now playing", "Close now playing", "LYRICS", "Show lyrics", "ABOUT THE ARTIST", "Open artist",
		"CREDITS", "Show all", "Producer, vocal producer", "NEXT IN QUEUE", "Open queue",
	} {
		r := place(t, tt, text)
		if r.X < 420-320 || r.X+r.W > 420 {
			t.Errorf("%q is at %+v, outside the panel's 320", text, r)
		}
	}
	// The heart keeps its place at the end of the names' line, inside the
	// panel's padding, whatever the names' length.
	if heart := inNowPanel(t, tt, "Remove from Liked Songs"); heart.X < 420-320 || heart.X+heart.W > 420-16 || heart.Y > place(t, tt, "LYRICS").Y {
		t.Errorf("the heart is at %+v, outside the panel's padding or under the names' line", heart)
	}
	shot(t, tt, "now-playing-420")
}

// "Open Now playing when playback starts" is off unless asked for, and is
// in Preferences, General (aria.fm-0hrx.7).
func TestOpenNowPlayingPreference(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	if s.openNowOnPlay {
		t.Fatal("the preference is on in a window nobody set it in")
	}
	// Off: a play that starts leaves the panel shut.
	edit(s, tt, func() { s.markPending(fixtureSongs[0].URI) })
	playing(s, tt, &fixtureSongs[0], 0)
	if s.nowPlayingOpen {
		t.Fatal("the panel opened on a play with the preference off")
	}
	edit(s, tt, func() { s.preferencesOpen = true })
	arrive(tt)
	if !shows(tt, "Off by default. The panel also opens from its button in the bar.") {
		t.Fatalf("no row for it in General: %q", tt.Texts())
	}
	clickToggle(t, tt, 1280, "Open Now playing when playback starts")
	settle(tt)
	if !s.openNowOnPlay {
		t.Fatal("the switch didn't turn the preference on")
	}
	edit(s, tt, func() { s.preferencesOpen = false })
	settle(tt)

	// On: the play asked for here opens the panel when it starts, and not
	// before.
	edit(s, tt, func() { s.markPending(fixtureSongs[4].URI) })
	settle(tt)
	if s.nowPlayingOpen {
		t.Fatal("the panel opened before the song started")
	}
	playing(s, tt, &fixtureSongs[4], 0)
	arrive(tt)
	if !s.nowPlayingOpen || !shows(tt, "ABOUT THE ARTIST") {
		t.Fatalf("the panel didn't open when the play started: open %v", s.nowPlayingOpen)
	}

	// Shut by hand, it stays shut through the songs that follow on their
	// own and through a pause.
	tap(t, tt, "Close now playing")
	playing(s, tt, &fixtureSongs[5], 0)
	edit(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[5], IsPlaying: false, ProgressMs: 5_000, RepeatState: "off"}, ttNow(tt))
	})
	settle(tt)
	playing(s, tt, &fixtureSongs[5], 5_000)
	if s.nowPlayingOpen {
		t.Error("the panel came back without a play being asked for")
	}

	// The queue panel is not taken from whoever is playing from it.
	edit(s, tt, func() { s.showPanel(panelQueue) })
	settle(tt)
	edit(s, tt, func() { s.markPending(fixtureSongs[2].URI) })
	playing(s, tt, &fixtureSongs[2], 0)
	if !s.queueOpen || s.nowPlayingOpen {
		t.Errorf("a play from the queue: queue open %v, now playing open %v", s.queueOpen, s.nowPlayingOpen)
	}
}

// The preference is the window's, kept in ui.json, a default stored as
// nothing. The panel is not: left open, it is shut at the next launch, which
// has nothing playing for it to show (aria.fm-w9w2).
func TestNowPlayingPreferenceSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt, _ := newTestShell(t, 1280, 900, false)
	edit(s, tt, func() { s.uiPrefs = loadUIPrefs(path) })
	edit(s, tt, func() { s.applyUIPrefs() })
	edit(s, tt, func() { s.preferencesOpen = true })
	arrive(tt)
	clickToggle(t, tt, 1280, "Open Now playing when playback starts")
	settle(tt)
	edit(s, tt, func() { s.preferencesOpen = false })
	settle(tt)
	openNowPlaying(t, s, tt)

	again, tt2, _ := newTestShell(t, 1280, 1300, true)
	again.uiPrefs = loadUIPrefs(path)
	edit(again, tt2, func() { again.applyUIPrefs() })
	arrive(tt2)
	if !again.openNowOnPlay {
		t.Error("the preference was off after a restart")
	}
	if again.nowPlayingOpen || shows(tt2, "Nothing playing.") {
		t.Errorf("the panel came up at launch with nothing playing: open %v", again.nowPlayingOpen)
	}
	shot(t, tt2, "now-playing-at-launch")

	// The preference turned off: nothing stays stored.
	again.openNowOnPlay = false
	again.saveUIPrefs()
	raw, _ := os.ReadFile(path)
	if string(raw) != "{}\n" {
		t.Errorf("defaults stored as %q", raw)
	}
}

// A ui.json from a build that kept the panel open opens nothing
// (aria.fm-w9w2).
func TestAnOlderFilesOpenPanelStaysShut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	if err := os.WriteFile(path, []byte(`{"nowPlayingOpen":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, tt, _ := newTestShell(t, 1280, 900, true)
	s.uiPrefs = loadUIPrefs(path)
	edit(s, tt, func() { s.applyUIPrefs() })
	arrive(tt)
	if s.openPanel() != "" || shows(tt, "Nothing playing.") {
		t.Errorf("panel %q open at launch, texts %q", s.openPanel(), tt.Texts())
	}
}

// The first people the credits card names: the first under each heading
// before the second under any, with the narrower word for what one did
// where the credits have it.
func TestNowCreditsOf(t *testing.T) {
	got := nowCreditsOf(fixtureCredits)
	want := []nowCredit{{"Dayseeker", "Performers"}, {"Rory Rodriguez", "Writers"}, {"Daniel Braunstein", "Producer, vocal producer"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// Fewer than three, and a heading with nobody under it.
	few := &types.TrackCredits{Roles: []types.CreditRole{
		{Title: "Performers", Artists: []types.CreditArtist{{Name: "One"}, {Name: ""}, {Name: "Two"}}},
		{Title: "Writers"},
	}}
	if got := nowCreditsOf(few); !slices.Equal(got, []nowCredit{{"One", "Performers"}, {"Two", "Performers"}}) {
		t.Errorf("got %+v", got)
	}
	if got := nowCreditsOf(&types.TrackCredits{}); len(got) != 0 {
		t.Errorf("credits with nobody in them gave %+v", got)
	}
}

// During autoplay the line under the artists says that the songs were
// picked, and what the picks are based on once that is known; when
// something asked for plays, the line goes (aria.fm-0hrx.20).
func TestNowPlayingSaysWhatAutoplayIsBasedOn(t *testing.T) {
	// Tall enough that the panel, which stops at the bar, holds all of it
	// with the autoplay line too: once it scrolls, its scroll bar's gutter
	// narrows what it holds, which is another layout (aria.fm-0hrx.25).
	s, tt, _ := newTestShell(t, 1280, 1180, false)
	openNowPlaying(t, s, tt)
	if tt.HasText("Autoplay") {
		t.Fatalf("a word about autoplay with none going on: %q", tt.Texts())
	}
	plain := place(t, tt, "LYRICS")
	e := pbEmitter(s)

	// The name is still being looked up: the songs are autoplay's all the
	// same.
	e.Emit(app.AutoplayStarted{Seed: "fixture:album:al-1"})
	settle(tt)
	if !shows(tt, "Autoplay") || tt.HasText("based on") {
		t.Fatalf("with no name yet: %q", tt.Texts())
	}

	e.Emit(app.AutoplayStarted{Seed: "fixture:album:al-1", Name: "Dark Sun"})
	settle(tt)
	words, name := place(t, tt, "Autoplay · based on"), inNowPanel(t, tt, "Dark Sun")
	if name.X <= words.X+words.W || name.Y != words.Y {
		t.Errorf("the words are at %+v and the name at %+v, want it after them on their line, a space apart", words, name)
	}
	// Under the artists, over the cards.
	artist, lyrics := inNowPanel(t, tt, "Dayseeker"), place(t, tt, "LYRICS")
	if words.Y < artist.Y+artist.H || words.Y+words.H > lyrics.Y {
		t.Errorf("the line is at %+v, want it between the artist at %+v and the lyrics at %+v", words, artist, lyrics)
	}
	shot(t, tt, "now-playing-autoplay")

	e.Emit(app.AutoplayStopped{})
	settle(tt)
	if tt.HasText("Autoplay") {
		t.Errorf("the line outlived autoplay: %q", tt.Texts())
	}
	if back := place(t, tt, "LYRICS"); back != plain {
		t.Errorf("the cards are at %+v after autoplay, and were at %+v before", back, plain)
	}
}

// A long name is cut at the panel's edge and leaves the heart where it was.
func TestNowPlayingAutoplayNameFits(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 1100, false)
	edit(s, tt, func() { s.showPanel(panelNowPlaying) })
	arrive(tt)
	heart := inNowPanel(t, tt, "Remove from Liked Songs")
	long := "A Playlist Whose Name Goes On For A Good Deal Longer Than The Panel Is Wide"
	pbEmitter(s).Emit(app.AutoplayStarted{Seed: "fixture:playlist:pl-1", Name: long})
	settle(tt)
	name := inNowPanel(t, tt, long)
	if name.X+name.W > heart.X {
		t.Errorf("the name is at %+v, running under the heart at %+v", name, heart)
	}
	if after := inNowPanel(t, tt, "Remove from Liked Songs"); after.X != heart.X || after.W != heart.W {
		t.Errorf("the heart moved from %+v to %+v", heart, after)
	}
}

// The card holds whole lines up to its rows; the first stays however long.
func TestNowLyricFit(t *testing.T) {
	rows := map[string]int{"a": 1, "bb": 2, "ccc": 3, "huge": 6}
	of := func(l string) int { return rows[l] }
	for _, tc := range []struct{ in, want []string }{
		{[]string{"a", "a", "a", "a"}, []string{"a", "a", "a", "a"}},
		{[]string{"bb", "a", "a", "a"}, []string{"bb", "a", "a"}},
		{[]string{"a", "ccc", "a"}, []string{"a", "ccc"}},
		{[]string{"a", "a", "ccc"}, []string{"a", "a"}},
		{[]string{"huge", "a"}, []string{"huge"}},
	} {
		if got := nowLyricFit(tc.in, of); !slices.Equal(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The card counts a line's rows at the width its lines are given, which is
// more than nowLyricRoom when the panel has no scroll bar: 257 against
// 247 (aria.fm-f9em). Counted at nowLyricRoom, a line between the two
// counted two rows, drawn in one, and the card held half its lines with
// room to spare.
func TestNowLyricsCountRowsAtTheirOwnWidth(t *testing.T) {
	s, _, _ := newTestShell(t, 900, 500, false)
	const wide = nowLyricRoom + 10
	span := func(text string) ui.Span {
		return ui.Span{Text: text, Style: style.Of(style.Font(fontSans), style.FontSize(nowLyricSize.px), style.LetterSpacing(bodyTracking))}
	}
	// A line too wide for nowLyricRoom and narrow enough for wide.
	between := ""
	// ui.ShapeRichText measures as v0.11's c.MeasureText did.
	func() {
		for _, filler := range []string{"la", "na", "o", "mmm", "hey"} {
			line := "Called a problem child"
			for {
				w := ui.ShapeRichText([]ui.Span{span(line)}, style.Of(), 0).Width
				if w > nowLyricRoom+1 && w < wide-1 {
					between = line
					return
				}
				if w >= wide-1 {
					break
				}
				line += " " + filler
			}
		}
	}()
	if between == "" {
		t.Fatal("no line between the two widths in this font")
	}
	// In 1.0 the card reads the song's lyrics itself (nowRead): the backend
	// answers these for it.
	s.b = fixedLyrics{Backend: s.b, ly: &types.Lyrics{Lines: []types.LyricsLine{
		{Words: between}, {Words: "one"}, {Words: "two"}, {Words: "three"},
	}}}
	st := &nowPanel{}
	song := &types.Track{ID: "between", URI: "track:between", Name: "Between"}
	tt := ui.NewTester(func() {
		// What the card's read hands to update lands in this window.
		s.post = ui.Current().Post
		testPost = s.post
		// The card's border and padding round the lines' width.
		s.body(ui.Column()).Style(style.Width(wide + 2*14 + 2)).Children(func() { s.nowLyrics(st, song) })
	}, 900, 500)
	t.Cleanup(tt.Close)
	settle(tt)
	for _, want := range []string{between, "one", "two", "three"} {
		if !tt.HasText(want) {
			t.Errorf("the card leaves out %q, holding %q", want, tt.Texts())
		}
	}
}

// fixedLyrics is a backend answering ly for every song's lyrics.
type fixedLyrics struct {
	Backend
	ly *types.Lyrics
}

func (b fixedLyrics) GetLyrics(string) (*types.Lyrics, error) { return b.ly, nil }

// The artwork is the same size whether the panel's cards fit or scroll:
// the scroll bar's room is kept free all the time, so a song whose cards
// run past the bar does not draw smaller artwork, and push everything
// under it up, than one whose cards fit (aria.fm-89i0).
func TestNowPlayingArtKeepsItsSizeWhenThePanelScrolls(t *testing.T) {
	// where gives the heart's place against the panel's close button: its
	// X follows the width the body leaves its content, its Y the height of
	// the square artwork over it.
	where := func(h int) (dx, dy float32) {
		s, tt, _ := newTestShell(t, 1280, h, false)
		openNowPlaying(t, s, tt)
		settle(tt)
		shot(t, tt, fmt.Sprintf("now-playing-art-%d", h))
		shut, heart := inNowPanel(t, tt, "Close now playing"), inNowPanel(t, tt, "Remove from Liked Songs")
		return shut.X - heart.X, heart.Y - shut.Y
	}
	fitX, fitY := where(1600) // the cards fit
	scrollX, scrollY := where(720)
	if fitX != scrollX || fitY != scrollY {
		t.Errorf("the heart is %v left of the close button and %v under it with the cards fitting, and %v and %v with them scrolling: the artwork changed size",
			fitX, fitY, scrollX, scrollY)
	}
}
