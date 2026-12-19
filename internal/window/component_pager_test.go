package window

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"

	"aria.fm/pkg/types"
)

// The Liked Songs list asking its pager for more (aria.fm-i24e.19.2).
// Virtuoso's endReached fires on the edge; songsTab asked on every frame
// the end was in view, so a page that failed, or came back empty under a
// larger total, was fetched again as fast as the backend answered. Each
// test counts the GetSavedTracks calls.

// pagedSongs answers GetSavedTracks from a library of total tracks, per
// tracks a page, with what fail returns for an offset in its place.
func pagedSongs(total, per int, fail func(offset int) error) func(limit, offset int) (*types.SavedTracksPage, error) {
	return func(limit, offset int) (*types.SavedTracksPage, error) {
		if fail != nil {
			if err := fail(offset); err != nil {
				return nil, err
			}
		}
		page := &types.SavedTracksPage{Total: total}
		for i := offset; i < min(offset+min(per, limit), total); i++ {
			id := fmt.Sprintf("paged-%03d", i)
			page.Items = append(page.Items, types.SavedTrack{Track: types.Track{
				ID: id, URI: "uri:" + id, Name: "Paged " + id, DurationMs: 200_000,
			}})
		}
		return page, nil
	}
}

func errorToasts(s *Shell) int {
	n := 0
	for _, it := range s.toasts.items {
		if it.kind == toastError {
			n++
		}
	}
	return n
}

// A page that fails with the end in view: one request and one toast, and
// nothing more for as long as the window is left alone. Coming back to the
// end asks once more.
func TestPagerFailedPageIsAskedForOncePerArrival(t *testing.T) {
	var down atomic.Bool
	s, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.page = pagedSongs(400, 50, func(offset int) error {
			if offset > 0 && down.Load() {
				return errUpstream
			}
			return nil
		})
	})
	if len(s.songs.tracks) != savedTracksPageSize {
		t.Fatalf("opened with %d tracks", len(s.songs.tracks))
	}
	down.Store(true)
	before := b.count("GetSavedTracks")
	s.songs.list.ScrollTo(len(s.songs.tracks)-1, style.End)
	alive(tt, time.Second)
	if n := b.count("GetSavedTracks") - before; n != 1 {
		t.Fatalf("a failed page was asked for %d times in a second with the end in view, want 1", n)
	}
	if !s.songs.failed || errorToasts(s) != 1 {
		t.Errorf("failed=%v with %d error toasts, want one of each", s.songs.failed, errorToasts(s))
	}
	// Up and back down, still failing: one more, not a loop.
	s.songs.list.ScrollTo(0, style.Start)
	alive(tt, 200*time.Millisecond)
	s.songs.list.ScrollTo(len(s.songs.tracks)-1, style.End)
	alive(tt, time.Second)
	if n := b.count("GetSavedTracks") - before; n != 2 {
		t.Fatalf("returning to the end made %d requests in all, want 2", n)
	}
	// The backend recovers; the next arrival loads the page.
	down.Store(false)
	s.songs.list.ScrollTo(0, style.Start)
	settle(tt)
	s.songs.list.ScrollTo(len(s.songs.tracks)-1, style.End)
	settle(tt)
	if len(s.songs.tracks) != 2*savedTracksPageSize || s.songs.failed {
		t.Errorf("after recovery the list holds %d tracks (failed=%v), want %d", len(s.songs.tracks), s.songs.failed, 2*savedTracksPageSize)
	}
	if n := b.count("GetSavedTracks") - before; n != 3 {
		t.Errorf("%d requests in all, want 3", n)
	}
}

// The end already in view when the page fails (a short first page under a
// long total): the same single request.
func TestPagerFailedPageUnderAShortListIsAskedForOnce(t *testing.T) {
	_, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.page = pagedSongs(400, 5, func(offset int) error {
			if offset > 0 {
				return errUpstream
			}
			return nil
		})
	})
	alive(tt, 1500*time.Millisecond)
	// loadFixture's first page, then the one the list asked for.
	if n := b.count("GetSavedTracks"); n != 2 {
		t.Fatalf("GetSavedTracks was called %d times in 1.5s, want 2", n)
	}
}

// A total larger than what the server returns (it counts tracks the market
// filters out): the empty page is asked for once, not for ever.
func TestPagerEmptyPageUnderALargerTotalIsAskedForOnce(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		short := pagedSongs(5, 50, nil)
		b.page = func(limit, offset int) (*types.SavedTracksPage, error) {
			page, err := short(limit, offset)
			page.Total = 6
			return page, err
		}
	})
	alive(tt, 1500*time.Millisecond)
	if n := b.count("GetSavedTracks"); n != 2 {
		t.Fatalf("GetSavedTracks was called %d times in 1.5s, want 2", n)
	}
	if s.songs.failed || s.songs.loading || errorToasts(s) != 0 {
		t.Errorf("an empty page left failed=%v loading=%v toasts=%d", s.songs.failed, s.songs.loading, errorToasts(s))
	}
}

// With the end still in view after a page lands, the next one is asked
// for, page by page to the last: the edge is the list growing, too.
func TestPagerKeepsPagingWhileTheEndStaysInView(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.page = pagedSongs(11, 3, nil)
	})
	settle(tt)
	if len(s.songs.tracks) != 11 {
		t.Fatalf("the list stopped at %d of 11 tracks", len(s.songs.tracks))
	}
	// Pages at 0, 3, 6 and 9.
	if n := b.count("GetSavedTracks"); n != 4 {
		t.Errorf("GetSavedTracks was called %d times, want 4", n)
	}
}
