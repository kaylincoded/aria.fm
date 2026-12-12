package app

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// genrePlays records one counted play of each artist, the first given the
// most: artist n of the list is credited on len-n plays, so the list is in
// the order learning asks about them.
func genrePlays(t *testing.T, r *historyRig, artists ...string) *history.Store {
	t.Helper()
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	var plays []history.Play
	at := r.now.Add(-24 * time.Hour).UnixMilli()
	for i, id := range artists {
		for n := 0; n < len(artists)-i; n++ {
			at += 300_000
			plays = append(plays, history.Play{
				Source: history.SourceApp, Provider: "test", PlayedAtMs: at, MsPlayed: 200_000,
				TrackRef: "test:track:" + id, TrackName: "Track " + id,
				Artists: []history.Artist{{Ref: "test:artist:" + id, Name: id}},
			})
		}
	}
	if _, err := h.RecordBatch(plays); err != nil {
		t.Fatal(err)
	}
	return h
}

// lastArtistsAsked is the ids of the most recent GetArtists call.
func lastArtistsAsked(f *fakeAPI) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].method == "GetArtists" {
			ids, _ := f.calls[i].args[0].([]string)
			return ids
		}
	}
	return nil
}

// aria.fm-wl67.23. One pass asks the provider about the artists of the play
// log that have no genres recorded, the most played first, and records
// what it says of each, "nothing" included.
func TestLearnGenresRecordsWhatTheProviderSays(t *testing.T) {
	r := newHistoryRig(t)
	h := genrePlays(t, r, "a", "b", "c")
	r.api.returns("GetArtists", []types.Artist{
		{ID: "a", Genres: []string{"Metalcore", "post-hardcore"}},
		{ID: "b"},
		// And nothing of c at all.
	})
	if n, err := r.a.learnGenres(); err != nil || n != 3 {
		t.Fatalf("first pass: %d, %v; want 3 settled", n, err)
	}
	if got := lastArtistsAsked(r.api.fakeAPI); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("asked about %v, want a, b and c, the most played first", got)
	}
	if got, learned, err := h.ArtistGenres("test:artist:a"); err != nil || !learned || !reflect.DeepEqual(got, []string{"metalcore", "post-hardcore"}) {
		t.Errorf("a: %v, learned %v, err=%v", got, learned, err)
	}
	for _, id := range []string{"b", "c"} {
		if got, learned, err := h.ArtistGenres("test:artist:" + id); err != nil || !learned || len(got) != 0 {
			t.Errorf("%s has none, and that is recorded: %v, learned %v, err=%v", id, got, learned, err)
		}
	}
	// Everyone is settled: the next pass asks nothing of the provider.
	if n, err := r.a.learnGenres(); err != nil || n != 0 || r.api.count("GetArtists") != 1 {
		t.Errorf("second pass: %d, %v, %d requests in all; want nothing asked", n, err, r.api.count("GetArtists"))
	}
	// A month on, the two that had none are asked about again, and a is not.
	r.now = r.now.Add(genreStale + time.Hour)
	if n, err := r.a.learnGenres(); err != nil || n != 2 {
		t.Errorf("a month on: %d, %v; want 2", n, err)
	}
	if got := lastArtistsAsked(r.api.fakeAPI); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Errorf("a month on it asked about %v, want b and c", got)
	}
	// What was learned is what the ranking reads.
	g, err := r.a.StatsGenres(history.GenresQuery{Filter: history.Filter{MinMsPlayed: history.CountedMs}})
	if err != nil || len(g.Items) != 2 || g.Items[0].Count != 3 || g.Known != 3 || g.Plays != 6 {
		t.Errorf("ranked: %+v err=%v; want two genres of a's three plays, 3 of 6 known", g, err)
	}
}

// A long history is learned a batch at a time, never in one request.
func TestLearnGenresAsksForABatchAtATime(t *testing.T) {
	r := newHistoryRig(t)
	ids := make([]string, 0, genreBatch+20)
	for i := range genreBatch + 20 {
		ids = append(ids, fmt.Sprintf("n%03d", i))
	}
	genrePlays(t, r, ids...)
	if n, err := r.a.learnGenres(); err != nil || n != genreBatch || len(lastArtistsAsked(r.api.fakeAPI)) != genreBatch {
		t.Fatalf("first pass: %d, %v, asked about %d; want %d", n, err, len(lastArtistsAsked(r.api.fakeAPI)), genreBatch)
	}
	if n, err := r.a.learnGenres(); err != nil || n != 20 || !reflect.DeepEqual(lastArtistsAsked(r.api.fakeAPI), ids[genreBatch:]) {
		t.Errorf("second pass: %d, %v, asked about %v; want the 20 left", n, err, lastArtistsAsked(r.api.fakeAPI))
	}
}

// A provider that refuses is left alone for a while, and nothing is
// recorded of what it did not say.
func TestLearnGenresRestsAfterAFailure(t *testing.T) {
	r := newHistoryRig(t)
	h := genrePlays(t, r, "a")
	r.api.fails("GetArtists", errors.New("429"))
	if n, err := r.a.learnGenres(); err == nil || n != 0 {
		t.Fatalf("a refusal: %d, %v; want its error", n, err)
	}
	if _, learned, _ := h.ArtistGenres("test:artist:a"); learned {
		t.Errorf("a refusal was recorded as an answer")
	}
	delete(r.api.err, "GetArtists")
	r.api.returns("GetArtists", []types.Artist{{ID: "a", Genres: []string{"emo"}}})
	r.now = r.now.Add(genreRest - time.Second)
	if n, err := r.a.learnGenres(); err != nil || n != 0 || r.api.count("GetArtists") != 1 {
		t.Errorf("while resting: %d, %v, %d requests; want none more", n, err, r.api.count("GetArtists"))
	}
	r.now = r.now.Add(2 * time.Second)
	if n, err := r.a.learnGenres(); err != nil || n != 1 {
		t.Errorf("rested: %d, %v; want 1", n, err)
	}
}

// Nothing is asked of the provider while there is nobody to ask as, or no
// play log to ask for.
func TestLearnGenresWaitsForASession(t *testing.T) {
	r := newHistoryRig(t)
	genrePlays(t, r, "a")
	r.a.sessionState = SessionReconnecting
	if n, err := r.a.learnGenres(); err != nil || n != 0 {
		t.Errorf("reconnecting: %d, %v", n, err)
	}
	r.a.sessionState = SessionConnected
	r.a.auth.(*fakeAuth).signedIn = false
	if n, err := r.a.learnGenres(); err != nil || n != 0 {
		t.Errorf("signed out: %d, %v", n, err)
	}
	r.a.auth.(*fakeAuth).signedIn = true
	r.a.closeHistory()
	if n, err := r.a.learnGenres(); err != nil || n != 0 {
		t.Errorf("no play log: %d, %v", n, err)
	}
	if got := r.api.count("GetArtists"); got != 0 {
		t.Errorf("%d requests were made of the provider", got)
	}
	if _, err := r.a.StatsGenres(history.GenresQuery{}); !errors.Is(err, ErrNoHistory) {
		t.Errorf("a ranking with no play log: %v, want ErrNoHistory", err)
	}
}
