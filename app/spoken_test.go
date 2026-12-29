package app

import (
	"context"
	"strings"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

func episode(id string, at *types.ResumePoint) *types.Episode {
	return &types.Episode{ID: id, URI: types.EpisodeURI + id, Name: "Episode " + id, DurationMs: 3_600_000, ResumePoint: at,
		Show: &types.Show{ID: "pod", Name: "Pod", URI: "spotify:show:pod"}}
}

func heard(e *types.Episode, at int) *types.PlaybackState {
	t := e.Track()
	return &types.PlaybackState{Item: &t, ProgressMs: at, IsPlaying: true}
}

func TestEpisodeKeepsItsPlaceAcrossRuns(t *testing.T) {
	f := newFakeAPI().returns("GetEpisode", episode("a", nil))
	a, st := catApp(t, f)
	a.observePlayback(heard(episode("a", nil), 600_000))

	again := &App{ctx: context.Background(), api: f, metaStore: st}
	e, err := again.GetEpisode("a")
	if err != nil || e.PositionMs() != 600_000 {
		t.Fatalf("after a restart the episode is at %d (%v), want 600000", e.PositionMs(), err)
	}
}

func TestEpisodeNearItsEndIsPlayed(t *testing.T) {
	a, _ := catApp(t, newFakeAPI())
	a.observePlayback(heard(episode("a", nil), 3_580_000))
	e := episode("a", nil)
	a.placeEpisode(e)
	if !e.Played() {
		t.Errorf("20 s from its end the episode is not played: %+v", e.ResumePoint)
	}
}

func TestEpisodePlaceYieldsOnlyWhenTheServiceMoves(t *testing.T) {
	a, _ := catApp(t, newFakeAPI())
	place := func(at int) int {
		e := episode("a", &types.ResumePoint{PositionMs: at})
		a.placeEpisode(e)
		return e.PositionMs()
	}
	if got := place(100_000); got != 100_000 {
		t.Fatalf("never played here: %d, want the service's 100000", got)
	}
	a.observePlayback(heard(episode("a", nil), 600_000))
	if got := place(100_000); got != 600_000 {
		t.Errorf("the service has not heard of the play here: %d, want 600000", got)
	}
	if got := place(900_000); got != 900_000 {
		t.Errorf("played on in another app: %d, want its 900000", got)
	}
	if got := place(900_000); got != 900_000 {
		t.Errorf("asked again: %d, want 900000", got)
	}
}

func TestEpisodePlaceIsWrittenSparingly(t *testing.T) {
	a, st := catApp(t, newFakeAPI())
	stored := func() string {
		data, _, err := st.GetEntity("episode_progress", "a")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	a.observePlayback(heard(episode("a", nil), 1_000))
	first := stored()
	a.observePlayback(heard(episode("a", nil), 2_000))
	if first == "" || stored() != first {
		t.Errorf("a second later the place was written again: %q then %q", first, stored())
	}
	paused := heard(episode("a", nil), 3_000)
	paused.IsPlaying = false
	a.observePlayback(paused)
	if !strings.Contains(stored(), "3000") {
		t.Errorf("paused, the place on disk is %q, want 3000", stored())
	}
}

func TestSongLeavesNoEpisodePlace(t *testing.T) {
	a, _ := catApp(t, newFakeAPI())
	a.observePlayback(&types.PlaybackState{Item: &types.Track{ID: "s", URI: tr("s"), DurationMs: 1000}, ProgressMs: 500, IsPlaying: true})
	if len(a.episodes.places) != 0 {
		t.Errorf("a song left a place: %v", a.episodes.places)
	}
}

func TestQueueAnEpisodeWithNothingPlaying(t *testing.T) {
	f := newFakeAPI().returns("GetEpisode", episode("a", nil))
	a, _ := catApp(t, f)
	if err := a.parkQueueAdd(types.EpisodeURI + "a"); err != nil {
		t.Fatal(err)
	}
	if len(a.pendingQueue) != 1 || a.pendingQueue[0].Album.Name != "Pod" {
		t.Errorf("parked %+v, want the episode under its podcast", a.pendingQueue)
	}
	if f.count("GetTrack") != 0 {
		t.Error("asked for the episode as a track")
	}
}

func TestRefusedEpisodePlaysInItsPodcast(t *testing.T) {
	f := newFakeAPI().returns("GetEpisode", episode("a", nil))
	got, ok := refusedTracksInAlbum(context.Background(), f, webapi.PlayOptions{URIs: []string{types.EpisodeURI + "a"}, PositionMs: 5}, refusedLoneTrack)
	if !ok || got.ContextURI != "spotify:show:pod" || got.Offset.URI != types.EpisodeURI+"a" || got.PositionMs != 5 {
		t.Errorf("replayed as %+v, %v", got, ok)
	}
}

func TestEpisodeResumesInItsPodcast(t *testing.T) {
	got := resumeOptions(types.EpisodeURI+"a", 7, &types.PlaybackContext{Type: "show", URI: "spotify:show:pod"})
	if got.ContextURI != "spotify:show:pod" || got.Offset == nil || got.Offset.URI != types.EpisodeURI+"a" || got.PositionMs != 7 {
		t.Errorf("resume = %+v", got)
	}
}

func TestSavedAudiobooksAreNoPodcasts(t *testing.T) {
	shows := func() []types.Show { return []types.Show{{ID: "pod"}, {ID: "book"}} }
	a, _ := catApp(t, newFakeAPI().returns("GetSavedShowsAll", shows()).returns("GetSavedAudiobookIDs", []string{"book"}))
	if got, err := a.GetSavedShowsAll(); err != nil || len(got) != 1 || got[0].ID != "pod" {
		t.Errorf("= %v, %v, want the podcast alone", got, err)
	}
	a, _ = catApp(t, newFakeAPI().returns("GetSavedShowsAll", shows()).fails("GetSavedAudiobookIDs", &webapi.APIError{Status: 403}))
	if got, err := a.GetSavedShowsAll(); err != nil || len(got) != 2 {
		t.Errorf("where none are sold = %v, %v, want both", got, err)
	}
}

func TestEpisodesInProgressAreTheUnfinishedOnesLastHeardFirst(t *testing.T) {
	a, _ := catApp(t, newFakeAPI())
	a.observePlayback(heard(episode("a", nil), 600_000))
	a.observePlayback(heard(episode("done", nil), 3_590_000))
	a.observePlayback(heard(episode("b", nil), 900_000))
	got, err := a.EpisodesInProgress()
	if err != nil || len(got) != 2 || got[0].ID != "b" || got[1].ID != "a" {
		t.Fatalf("= %+v, %v, want b then a", got, err)
	}
	if got[0].PositionMs() != 900_000 || got[0].Show == nil || got[0].Show.ID != "pod" {
		t.Errorf("b is %+v, want its place and its podcast", got[0])
	}
	a.lockedEpisodes.Store("b", true)
	if got, _ := a.EpisodesInProgress(); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("with b for subscribers = %+v, want a alone", got)
	}
}

// Clear progress (aria.fm-4ppe.6).
func TestClearedProgressStaysCleared(t *testing.T) {
	f := newFakeAPI().returns("GetEpisode", episode("a", nil))
	a, st := catApp(t, f)
	under := func(a *App) int { es, _ := a.EpisodesInProgress(); return len(es) }
	placed := func(a *App, service *types.ResumePoint) *types.Episode {
		e := episode("a", service)
		a.placeEpisode(e)
		return e
	}
	placed(a, &types.ResumePoint{PositionMs: 100_000})
	a.observePlayback(heard(episode("a", nil), 600_000))
	if under(a) != 1 {
		t.Fatal("setup: the episode is not under way")
	}
	if err := a.ClearEpisodeProgress("a", 600_000); err != nil {
		t.Fatal(err)
	}
	if e := placed(a, &types.ResumePoint{PositionMs: 100_000}); under(a) != 0 || e.PositionMs() != 0 || e.Played() {
		t.Errorf("cleared, it is at %+v with %d under way", e.ResumePoint, under(a))
	}
	paused := heard(episode("a", nil), 600_400)
	paused.IsPlaying = false
	a.observePlayback(paused)
	if under(a) != 0 {
		t.Error("the player paused where it was cleared brought it back")
	}
	if e := placed(a, &types.ResumePoint{PositionMs: 598_000}); under(a) != 0 || e.PositionMs() != 0 {
		t.Errorf("the service hearing late of what was cleared brought it back at %d", e.PositionMs())
	}
	again := &App{ctx: context.Background(), api: f, metaStore: st}
	again.noteEpisode(paused)
	if e, _ := again.GetEpisode("a"); under(again) != 0 || e.PositionMs() != 0 {
		t.Errorf("a restart brought it back at %d", e.PositionMs())
	}
	if e := placed(a, &types.ResumePoint{PositionMs: 900_000}); e.PositionMs() != 900_000 {
		t.Errorf("played on in another app: %d, want its 900000", e.PositionMs())
	}
}

func TestClearedProgressCountsAnewAndComesBack(t *testing.T) {
	a, _ := catApp(t, newFakeAPI())
	at := func() int {
		e := episode("a", nil)
		a.placeEpisode(e)
		return e.PositionMs()
	}
	a.observePlayback(heard(episode("a", nil), 600_000))
	if err := a.ClearEpisodeProgress("a", 600_000); err != nil {
		t.Fatal(err)
	}
	if err := a.RestoreEpisodeProgress("a"); err != nil || at() != 600_000 {
		t.Errorf("put back, it is at %d (%v), want 600000", at(), err)
	}
	if es, _ := a.EpisodesInProgress(); len(es) != 1 {
		t.Errorf("put back, %d are under way, want 1", len(es))
	}
	_ = a.ClearEpisodeProgress("a", 600_000)
	a.observePlayback(heard(episode("a", nil), 20_000))
	if at() != 20_000 {
		t.Errorf("played again from the start, it is at %d, want 20000", at())
	}
}
