package window

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Clear progress in an episode's menu (aria.fm-4ppe.6). The fixture's
// episode under way is Ep. 123 of Lamplight Radio, 15 minutes in.

const underWayEpisode = "ep-lamp-123"

func openLibraryPodcasts(t *testing.T) (*Shell, *ui.Tester, chan string, string) {
	t.Helper()
	s, tt, calls := newTestShell(t, 1280, 900, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	tap(t, tt, "Podcasts")
	settle(tt)
	es, _ := s.episodesUnderWay()
	if len(es) != 1 || es[0].ID != underWayEpisode {
		t.Fatalf("setup: under way %+v", es)
	}
	return s, tt, calls, es[0].Name
}

func TestClearProgressFromTheLibrary(t *testing.T) {
	_, tt, calls, name := openLibraryPodcasts(t)
	drain(calls)
	if err := tt.RightClick(name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "clear-progress-menu")
	tap(t, tt, "Clear progress")
	settle(tt)
	shot(t, tt, "clear-progress-done")
	if got := pbQuiet(calls); !slices.Contains(got, "clear-progress:"+underWayEpisode+":900000") {
		t.Errorf("called %q, want the clear", got)
	}
	if tt.HasText("Continue listening") {
		t.Error("Continue listening still has it")
	}
	tap(t, tt, "Undo")
	settle(tt)
	wantTexts(t, tt, "Continue listening", name)
	if got := pbQuiet(calls); !slices.Contains(got, "restore-progress:"+underWayEpisode) {
		t.Errorf("Undo called %q, want the restore", got)
	}
}

func TestClearProgressFromTheEpisodesPage(t *testing.T) {
	s, tt, _ := podcastShell(t, 1280, 900, route{kind: "episode", id: underWayEpisode})
	wantTexts(t, tt, " left")
	tap(t, tt, "More")
	settle(tt)
	shot(t, tt, "clear-progress-page-menu")
	tap(t, tt, "Clear progress")
	settle(tt)
	shot(t, tt, "clear-progress-page")
	if at := s.placeOf(s.episodeData(s.nav.current()).e); at.ms != 0 || at.played {
		t.Errorf("the page has it at %+v", at)
	}
}

// Paused in the player, the episode stays cleared; playing it from its page
// starts over, and counts from there.
func TestClearProgressOfTheEpisodeInThePlayer(t *testing.T) {
	s, tt, calls := podcastShell(t, 1280, 900, route{kind: "episode", id: underWayEpisode})
	e := s.episodeData(s.nav.current()).e
	in := func(ms int, playing bool) {
		tr := e.Track()
		poke(s, func() { s.st.apply(&types.PlaybackState{Item: &tr, ProgressMs: ms, IsPlaying: playing}, s.now) })
		settle(tt)
	}
	item := func() menuItem {
		items := s.episodeMenu(e)
		i := slices.IndexFunc(items, func(m menuItem) bool { return m.label == "Clear progress" })
		if i < 0 {
			t.Fatal("no Clear progress in the menu")
		}
		return items[i]
	}
	in(1_200_000, true)
	if !item().disabled {
		t.Error("it can be cleared while it plays, which fills it in again")
	}
	in(1_200_000, false)
	poke(s, func() { item().onSelect() })
	settle(tt)
	in(1_200_000, false)
	if at := s.placeOf(e); at.ms != 0 {
		t.Errorf("paused in the player it came back at %d", at.ms)
	}
	if es, _ := s.episodesUnderWay(); len(es) != 0 {
		t.Errorf("under way: %+v", es)
	}
	drain(calls)
	poke(s, func() { s.playEpisode(e) })
	settle(tt)
	if got := pbQuiet(calls); len(got) != 1 || got[0] == "play" {
		t.Errorf("playing it called %q, want a play from the start and no resume", got)
	}
	if req := s.b.(*fixture).lastPlay.Load(); req == nil || req.PositionMs != 0 || req.OffsetURI != e.URI {
		t.Errorf("asked for %+v, want the episode from 0", req)
	}
	in(8_000, true)
	if at := s.placeOf(e); at.ms < 8_000 {
		t.Errorf("played again it is at %d, want 8000 on", at.ms)
	}
}

func TestClearProgressThatFailsComesBack(t *testing.T) {
	s, tt, _, name := openLibraryPodcasts(t)
	s.b.(*fixture).failSet = true
	e, _ := s.episodesUnderWay()
	poke(s, func() { s.clearProgress(&e[0]) })
	settle(tt)
	wantTexts(t, tt, "Could not clear your progress", "Continue listening", name)
}

// Cleared, then played again, an episode is back in Continue listening with
// its bar, and stays there once something else plays. So is one the list,
// read before, never had.
func TestAnEpisodePlayedAgainIsBackInContinueListening(t *testing.T) {
	for _, c := range []struct {
		name  string
		n     int
		clear bool
	}{{"the one cleared", 1, true}, {"one started since the list was read", 0, false}} {
		t.Run(c.name, func(t *testing.T) {
			s, tt, _, _ := openLibraryPodcasts(t)
			e := fixtureEpisode(fixtureShow("sh-lamp"), c.n)
			e.Show = fixtureShow("sh-lamp")
			in := func(tr types.Track, ms int) {
				poke(s, func() { s.st.apply(&types.PlaybackState{Item: &tr, ProgressMs: ms, IsPlaying: true}, s.now) })
				settle(tt)
			}
			if c.clear {
				poke(s, func() { s.clearProgress(&e) })
				settle(tt)
				if tt.HasText("Continue listening") {
					t.Fatal("setup: it was not cleared")
				}
			}
			in(fixtureSongs[0], 30_000)
			in(e.Track(), 5_000)
			in(e.Track(), 600_000)
			in(fixtureSongs[1], 30_000)
			shot(t, tt, "back-in-continue-"+itoa(c.n))
			es, _ := s.episodesUnderWay()
			if len(es) == 0 || es[0].ID != e.ID {
				t.Fatalf("under way: %+v, want %s first", es, e.ID)
			}
			if st := s.episodeRowState(&es[0]); st.frac <= 0 || st.left == "" {
				t.Errorf("its row has no bar: %+v", st)
			}
			wantTexts(t, tt, "Continue listening", e.Name)
		})
	}
}
