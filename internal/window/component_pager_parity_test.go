package window

import (
	"github.com/egoist/mygo/ui"

	"errors"
	"slices"
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// lib/savedTracksPager.test.ts, case for case, against component_pager.go
// (aria.fm-cb0f.8). The 0.8.x app's store is the shell's likedSongs here,
// its fetchPage is Backend.GetSavedTracks and its awaited promises are the
// update the fetch comes back through. The page size is LibraryPage's,
// not the suite's 2 or 3: the cursor moves by what a page returns, so the
// offsets the suite asserts come out the same.

// pagerCall is one fetch the store made, held open until the test settles
// it, because the paging bugs all live in the window while one is out.
type pagerCall struct {
	limit, offset int
	reply         chan pagerReply
}

type pagerReply struct {
	page *types.SavedTracksPage
	err  error
}

func (c pagerCall) resolve(total int, ids ...string) {
	page := &types.SavedTracksPage{Total: total}
	for _, id := range ids {
		page.Items = append(page.Items, types.SavedTrack{Track: types.Track{ID: id}})
	}
	c.reply <- pagerReply{page: page}
}

func (c pagerCall) reject(msg string) { c.reply <- pagerReply{err: errors.New(msg)} }

// pagerServer is the suite's fakeServer: a Liked Songs the test controls,
// in front of the fixture for everything else.
type pagerServer struct {
	*fixture
	calls chan pagerCall
}

func (f *pagerServer) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	c := pagerCall{limit: limit, offset: offset, reply: make(chan pagerReply)}
	f.calls <- c
	r := <-c.reply
	return r.page, r.err
}

// pagerHarness is a shell on a pagerServer whose updates the test runs by
// hand, so each await in the suite is one land().
type pagerHarness struct {
	t   *testing.T
	s   *Shell
	srv *pagerServer
	ups chan func()
	// tt is a window for what comes back to land in, as a handler, and
	// post its main thread: an update's write runs the shell's
	// housekeeping, which asks the window (aria.fm-gt8g).
	tt   *ui.Tester
	post func(func())
}

func newPagerHarness(t *testing.T) *pagerHarness {
	t.Helper()
	srv := &pagerServer{fixture: newFixture(), calls: make(chan pagerCall, 8)}
	ups := make(chan func(), 8)
	newFlight()
	h := &pagerHarness{t: t, s: newShell(srv, func(fn func()) { ups <- fn }), srv: srv, ups: ups}
	h.tt = ui.NewTester(func() { h.post = ui.Current().Post }, 100, 100)
	t.Cleanup(h.tt.Close)
	checksReactivity(t, h.tt)
	return h
}

// run runs fn on the window's main thread, as a handler.
func (h *pagerHarness) run(fn func()) {
	h.post(fn)
	h.tt.Frame()
}

// call is the next fetch the store made.
func (h *pagerHarness) call() pagerCall {
	h.t.Helper()
	select {
	case c := <-h.srv.calls:
		return c
	case <-time.After(time.Second):
		h.t.Fatal("the store made no fetch")
		return pagerCall{}
	}
}

// noCall fails if the store made a fetch.
func (h *pagerHarness) noCall() {
	h.t.Helper()
	select {
	case c := <-h.srv.calls:
		h.t.Fatalf("the store fetched limit %d offset %d", c.limit, c.offset)
	case <-time.After(50 * time.Millisecond):
	}
}

// land runs the update a settled fetch comes back through.
func (h *pagerHarness) land() {
	h.t.Helper()
	select {
	case fn := <-h.ups:
		h.run(fn)
	case <-time.After(time.Second):
		h.t.Fatal("the fetch never came back")
	}
}

// noLand fails if anything came back to the main thread.
func (h *pagerHarness) noLand() {
	h.t.Helper()
	select {
	case fn := <-h.ups:
		h.run(fn)
		h.t.Fatal("a failed background fetch wrote to the store")
	case <-time.After(50 * time.Millisecond):
	}
}

// pagerStatus is the 0.8.x app's PagerStatus, read off the store's flags.
func pagerStatus(p *likedSongs) string {
	switch {
	case p.loading:
		return "loading"
	case p.failed:
		return "failed"
	case p.loaded:
		return "loaded"
	}
	return "idle"
}

func pagerIDs(p *likedSongs) []string {
	out := []string{}
	for _, t := range p.tracks {
		out = append(out, t.ID)
	}
	return out
}

func (h *pagerHarness) wantCall(c pagerCall, offset int) {
	h.t.Helper()
	if c.limit != savedTracksPageSize || c.offset != offset {
		h.t.Errorf("fetched limit %d offset %d, want limit %d offset %d", c.limit, c.offset, savedTracksPageSize, offset)
	}
}

// createSavedTracksPager: loads the first page and reports its total
func TestPagerLoadsTheFirstPageAndReportsItsTotal(t *testing.T) {
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	c := h.call()
	h.wantCall(c, 0)
	if got := pagerStatus(&h.s.songs); got != "loading" {
		t.Errorf("status %q while out, want loading", got)
	}

	c.resolve(5, "a", "b")
	h.land()

	p := &h.s.songs
	if got := pagerIDs(p); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("items %v, want [a b]", got)
	}
	if p.total != 5 {
		t.Errorf("total %d, want 5", p.total)
	}
	if got := pagerStatus(p); got != "loaded" {
		t.Errorf("status %q, want loaded", got)
	}
}

// createSavedTracksPager: ignores loadMore while a page is already in flight
func TestPagerIgnoresLoadMoreWhileAPageIsInFlight(t *testing.T) {
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	first := h.call()
	h.s.loadMoreSavedTracks()
	h.noCall()

	first.resolve(5, "a", "b")
	h.land()
	h.s.loadMoreSavedTracks()
	h.wantCall(first, 0)
	h.wantCall(h.call(), 2)
}

// createSavedTracksPager: stops fetching once the whole collection is loaded
func TestPagerStopsFetchingOnceTheCollectionIsLoaded(t *testing.T) {
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(2, "a", "b")
	h.land()

	h.s.loadMoreSavedTracks()
	h.noCall()
	if got := pagerStatus(&h.s.songs); got != "loaded" {
		t.Errorf("status %q, want loaded", got)
	}
}

// createSavedTracksPager: does not duplicate a boundary track the next page re-returns
func TestPagerDoesNotDuplicateABoundaryTrack(t *testing.T) {
	// aria.fm-tvt: a save shifts the newest-first list down one, so the
	// next offset-paged fetch re-returns the boundary track already on
	// screen.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(6, "a", "b")
	h.land()
	h.s.loadMoreSavedTracks()
	h.call().resolve(6, "b", "c")
	h.land()

	if got := pagerIDs(&h.s.songs); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("items %v, want [a b c]", got)
	}
	h.s.loadMoreSavedTracks()
	h.wantCall(h.call(), 4)
}

// createSavedTracksPager: reports a failed first load and recovers on retry
func TestPagerReportsAFailedFirstLoadAndRecoversOnRetry(t *testing.T) {
	// A cold-start fetch can race session bring-up and fail. That must
	// read as failed (retry affordance), not "no saved tracks", and a
	// retry recovers.
	h := newPagerHarness(t)
	p := &h.s.songs
	h.s.loadMoreSavedTracks()
	h.call().reject("token not ready")
	h.land()
	if len(p.tracks) != 0 || pagerStatus(p) != "failed" {
		t.Errorf("items %v status %q, want none and failed", pagerIDs(p), pagerStatus(p))
	}

	h.s.loadMoreSavedTracks()
	retry := h.call()
	h.wantCall(retry, 0)
	retry.resolve(1, "a")
	h.land()
	if p.total != 1 || pagerStatus(p) != "loaded" {
		t.Errorf("total %d status %q, want 1 and loaded", p.total, pagerStatus(p))
	}
}

// createSavedTracksPager: tells the caller whether a failure hit the first load or a later page
func TestPagerTellsAFirstLoadFailureFromALaterPage(t *testing.T) {
	// The 0.8.x app's onError gets initial and the page toasts only a later
	// page's failure; the first load's is the inline retry. In-process the
	// two are folded together, so the toast is the observable.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().reject("cold start")
	h.land()
	if n := len(h.s.toasts.items); n != 0 {
		t.Errorf("a failed first load toasted (%d toasts); it is the inline retry's", n)
	}
	h.s.loadMoreSavedTracks()
	h.call().resolve(4, "a", "b")
	h.land()
	h.s.loadMoreSavedTracks()
	h.call().reject("rate limited")
	h.land()

	if n := len(h.s.toasts.items); n != 1 {
		t.Errorf("a failed later page left %d toasts, want 1", n)
	}
	if got := pagerIDs(&h.s.songs); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("items %v, want [a b]", got)
	}
}

// createSavedTracksPager: merges newly saved tracks in at the top on refresh
func TestPagerMergesNewlySavedTracksInAtTheTop(t *testing.T) {
	// Tracks saved while the Library was hidden land at the top of the
	// newest-first list. firstItemIndex is Virtuoso's per-index cache key;
	// the native list keys rows by track, so there is no index to lower.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(5, "a", "b", "c")
	h.land()

	h.s.refreshSavedTracksTop()
	c := h.call()
	h.wantCall(c, 0)
	c.resolve(7, "n1", "n2", "a")
	h.land()

	p := &h.s.songs
	if got := pagerIDs(p); !slices.Equal(got, []string{"n1", "n2", "a", "b", "c"}) {
		t.Errorf("items %v, want [n1 n2 a b c]", got)
	}
	if p.total != 7 {
		t.Errorf("total %d, want 7", p.total)
	}
}

// createSavedTracksPager: leaves the list alone when a background refresh fails
func TestPagerLeavesTheListAloneWhenARefreshFails(t *testing.T) {
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(4, "a", "b")
	h.land()
	p := &h.s.songs
	ids, total, status, offset := pagerIDs(p), p.total, pagerStatus(p), p.offset

	h.s.refreshSavedTracksTop()
	h.call().reject("offline")
	h.noLand()

	if got := pagerIDs(p); !slices.Equal(got, ids) || p.total != total || pagerStatus(p) != status || p.offset != offset {
		t.Errorf("after a failed refresh: items %v total %d status %q offset %d, want %v %d %q %d",
			got, p.total, pagerStatus(p), p.offset, ids, total, status, offset)
	}
}

// createSavedTracksPager: drops unsaved rows and keeps the total in step
func TestPagerDropsUnsavedRowsAndKeepsTheTotalInStep(t *testing.T) {
	// The 0.8.x app's isSaved predicate is the library set here.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(9, "a", "b", "c")
	h.land()

	h.s.setSaved(libTrack, "b", false)
	h.s.removeUnsavedTracks()

	p := &h.s.songs
	if got := pagerIDs(p); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("items %v, want [a c]", got)
	}
	if p.total != 8 {
		t.Errorf("total %d, want 8", p.total)
	}
}

// createSavedTracksPager: does not skip a track after an unsave
func TestPagerDoesNotSkipATrackAfterAnUnsave(t *testing.T) {
	// Unsaving a loaded track removes it server-side too, so everything
	// after it moves up one position. Fetching the next page at the old
	// offset would silently skip the track that slid into the gap.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(6, "a", "b", "c")
	h.land()

	h.s.setSaved(libTrack, "b", false)
	h.s.removeUnsavedTracks()
	h.s.loadMoreSavedTracks()

	// Server is now a, c, d, e, f: "d" sits at offset 2, not 3.
	h.wantCall(h.call(), 2)
}

// createSavedTracksPager: notifies subscribers on every state change until they unsubscribe
//
// N/A natively: the store has no subscribers. The view is built from it
// every frame and every write to it comes through update, which redraws.

// createSavedTracksPager: reports every fetched page, including background refreshes
func TestPagerReportsEveryFetchedPage(t *testing.T) {
	// Every track /v1/me/tracks returns is by definition saved; the page
	// seeds the saved-state cache from this so row menus label the toggle
	// correctly. The 0.8.x app's onPage is takeSavedPage, so the report is
	// the library set knowing each id saved.
	h := newPagerHarness(t)
	h.s.loadMoreSavedTracks()
	h.call().resolve(4, "a", "b")
	h.land()
	for _, id := range []string{"a", "b"} {
		if saved, known := h.s.isSaved(libTrack, id); !saved || !known {
			t.Errorf("after the first page %q is saved %v known %v", id, saved, known)
		}
	}
	if _, known := h.s.isSaved(libTrack, "n"); known {
		t.Fatal(`"n" was known saved before the refresh fetched it`)
	}
	h.s.refreshSavedTracksTop()
	h.call().resolve(5, "n", "a")
	h.land()
	if saved, known := h.s.isSaved(libTrack, "n"); !saved || !known {
		t.Errorf("after the refresh %q is saved %v known %v", "n", saved, known)
	}
}
