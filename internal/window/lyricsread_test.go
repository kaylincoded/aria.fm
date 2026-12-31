package window

import (
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// aria.fm-dpa4.14. A run of skips showed each song it passed, and the
// panel read lyrics and credits for every one: twenty reads in three
// seconds, all refused (429), the settled song's too, whose card then said
// it had no lyrics (live 2026-12-30, Ocean Avenue).

// skipTo is a press the skip intent shows: the song loading, then in the
// bar, as App sends them.
func skipTo(s *Shell, tt interface{ Frame() }, e *emitter, tr *types.Track) {
	e.Emit(app.SkipShown{URI: tr.URI})
	e.Emit(app.PlaybackChanged{State: &types.PlaybackState{Item: tr, IsPlaying: true, RepeatState: "off"}})
}

func countCall(calls []string, want string) int {
	n := 0
	for _, c := range calls {
		if c == want {
			n++
		}
	}
	return n
}

// Songs a run of skips passes are not read for; the song it settles on is,
// once.
func TestARunOfSkipsReadsLyricsOnceForTheSongSettledOn(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 1100, false)
	openNowPlaying(t, s, tt)
	pbQuiet(calls)
	e := pbEmitter(s)
	for _, i := range []int{0, 1, 2, 4, 5, 6} {
		skipTo(s, tt, e, &fixtureSongs[i])
		settle(tt)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	if n := countCall(pbQuiet(calls), "lyrics"); n != 0 {
		t.Errorf("a run of six songs still loading read lyrics %d times, want 0", n)
	}
	last := fixtureSongs[6]
	e.Emit(app.PlayerReported{Name: "player:playing", Data: `{"track":"` + last.URI + `","position_ms":"0"}`})
	settle(tt)
	got := pbQuiet(calls)
	if n := countCall(got, "lyrics"); n != 1 {
		t.Errorf("the song settled on read lyrics %d times, want 1 (%q)", n, got)
	}
	if n := countCall(got, "credits"); n != 1 {
		t.Errorf("the song settled on read credits %d times, want 1", n)
	}
}

// A read that fails says so, not that the song has none, and is read again
// until it answers.
func TestLyricsThatFailToReadAreReadAgain(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 1100, false)
	s.b.(*fixture).lyricsFails.Store(2)
	playing(s, tt, &fixtureSongs[0], 1_000) // Sleeptalk: has lyrics
	openNowPlaying(t, s, tt)
	settle(tt)
	if tt.HasText("Lyrics aren't available for this song.") {
		t.Fatal("a refused read says the song has no lyrics")
	}
	if !tt.HasText(nowLyricsFailedLine) {
		t.Errorf("a refused read does not say the lyrics couldn't load: %q", tt.Texts())
	}
	for i := 0; i < 2; i++ {
		tt.Advance(31 * time.Second)
		tt.Frame()
		settle(tt)
	}
	if n := countCall(pbQuiet(calls), "lyrics"); n < 2 {
		t.Errorf("a refused read was read again %d times, want at least 2", n)
	}
	if lines := nowLines(t, tt); len(lines) == 0 || lines[0] == nowLyricsFailedLine {
		t.Errorf("the read that answered left the card at %q", lines)
	}
}
