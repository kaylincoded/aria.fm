package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The windowed track lists of the album, playlist, station and search
// pages and the queue panel (aria.fm-i24e.19.9). A plain loop in a
// ui.Scroll built every row on every frame, about 25 microseconds each: a
// hover, a scroll tick or the bar's once-a-second clock over a
// 3,000-track playlist cost 77ms, and 10,000 tracks never came to rest.
//
// A ui.List builds the rows in view and two beyond each edge, as Liked
// Songs has from the start (trackList, page_library.go). It measures its rows
// as they show and estimates the rest from them, so the wrapping two-line
// titles of these pages need nothing fixed. What it does need is to be the
// scroller itself: a list as tall as its rows inside a ui.Scroll builds
// them all (4,096 a frame, measured). So the page's header is the list's
// first row, the tracks follow, and whatever closes the page (the
// skeletons, "Loading…", an empty line) is its last.

// listGap is gap-0.5 between a list's rows. The header's margin under it
// is its mb-8 less this, as the list puts the gap under the header too.
const listGap = 2

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// headedList is that list: head as row 0, n rows built by row, then tail
// when it isn't nil. key names row i's item; the position goes into the
// list's key with it, so a track held twice is two rows with their own
// state, and a row's state follows its item as long as it keeps its place.
// The callbacks run when the list builds a row, which may be while it lays
// out, after the page has returned: they must close over what they need.
//
// A list that showed no row in the last frame takes each for 32 high, where
// a track row is 56, and builds about twice the rows that show, each asking
// for its cover: those rows ask for none (firstRows).
func (s *Shell) headedList(st *ui.ListState, n int, key func(i int) string, head func(), row func(i int), tail func()) ui.Element {
	total := n + 1
	if tail != nil {
		total++
	}
	st.Key = func(i int) any {
		switch {
		case i == 0:
			return "head"
		case i > n:
			return "tail"
		}
		return key(i-1) + "#" + itoa(i-1)
	}
	return ui.List(st, total, s.art.firstRows(st, func(i int) {
		switch {
		case i == 0:
			head()
		case i > n:
			tail()
		default:
			row(i - 1)
		}
	}))
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// firstRows wraps a list's row builder for a frame in which the list has
// measured no row: it takes each for 32 high (ui.ListState sets its estimate
// from the theme every frame) and builds the rows of a window that tall,
// most of which won't show. Those rows draw the covers in hand and ask for
// none; the frame after, which the list builds because its rows changed,
// has the rows in view and asks for theirs (aria.fm-i24e.24, .32). Call it
// before the list, which is what makes it measured.
func (a *artwork) firstRows(st *ui.ListState, row func(i int)) func(i int) {
	if first, last := st.Visible(); last >= first {
		return row
	}
	return func(i int) {
		a.hold = true
		defer func() { a.hold = false }()
		row(i)
	}
}

// skeletonList is SkeletonRows in a track list's place, spaced as its rows
// are.
func (s *Shell) skeletonList(n int) {
	ui.Column().Key("skeleton").Style(style.Gap(listGap)).Children(func() { s.skeletonRows(n) })
}

// listAim is lib/scroll.ts's scrollRowToCenter with behavior "smooth", for
// a row of a windowed list, which may not be built and so has no box to
// measure. It glides toward where the row is: read from its own box once
// it is built, and until then reckoned from a row that is, along that
// row's height. The glide turns toward each better reading as it comes,
// so it is one motion, and it ends with the row centered or the list at
// its end, as scrollTo does. A listener who takes the wheel ends it.
//
// An element's Bounds are the frame before's, so a box is kept as a place
// in the list's content: where the list was scrolled to when the box was
// laid out, plus where the box sat in the list. That holds while the list
// moves.
type listAim struct {
	frame int     // the page's builds, counted
	y     float32 // the scroll offset this build began at
	view  ui.Rect // the list's own box
	// row is the target's place and ref another built row's.
	row, ref aimBox
	// asked is whether a glide has been asked for, to want; stalled counts
	// the frames since it ended with nothing new to go by.
	asked   bool
	want    float32
	stalled int
	// since is when the aim began, on the frame clock.
	since time.Time
}

// aimBox is row i's place: its top in the list's content and its height,
// as reported in build at.
type aimBox struct {
	i      int
	top, h float32
	at     int
}

const (
	// listAimFor is how long an aim lasts: it never keeps the window
	// drawing for a row it can't reach. It is a time and not a number of
	// frames, which a fast display draws in a fraction of it: an aim cut
	// off mid-glide rests on a reading the glide's speed has skewed
	// (aria.fm-u8kl).
	listAimFor = 4 * time.Second
	// listAimStall is how many frames after a glide the boxes get to
	// catch up before the aim calls it done.
	listAimStall = 3
)

// tick is called once a build, before the list. The page sets view from
// the list once it has built it.
func (a *listAim) tick(y float32) {
	a.frame++
	a.y = y
}

// saw is called by each track row as it is built, with its box: target is
// the row being aimed at, -1 with none.
func (a *listAim) saw(i, target int, box ui.Rect) {
	if target < 0 || box.H == 0 || a.view.H == 0 {
		return
	}
	b := aimBox{i: i, top: a.y + box.Y - a.view.Y, h: box.H, at: a.frame}
	if i == target {
		a.row = b
	}
	a.ref = b
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// step moves toward centering row target of the list, and reports when it
// is done. rows is how many list rows come before the first track (the
// header is one), and gap the space between rows.
func (a *listAim) step(sc *ui.ScrollState, ls *ui.ListState, target, rows int, gap float32) bool {
	c := ui.Current()
	done := func() bool {
		a.asked, a.stalled, a.since = false, 0, time.Time{}
		return true
	}
	// A frame each until it is done: the boxes come a frame late.
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	now := c.Now()
	if a.since.IsZero() {
		a.since = now
	}
	late := now.Sub(a.since) > listAimFor
	last := a.frame - 1
	var top float32
	switch {
	case a.row.i == target && a.row.at >= last && a.row.h > 0:
		top = a.row.top - (a.view.H-a.row.h)/2
	case a.ref.at >= last && a.ref.h > 0:
		top = a.ref.top + float32(target-a.ref.i)*(a.ref.h+gap) - (a.view.H-a.ref.h)/2
	case late && !a.asked:
		// Nothing to go by at all: the list finds the row, at once.
		ls.ScrollTo(rows+target, style.Center)
		return done()
	default:
		return late && done()
	}
	want := max(0, min(top, sc.MaxY))
	if d := want - a.want; !late && (!a.asked || d > 0.5 || d < -0.5) {
		a.asked, a.want, a.stalled = true, want, 0
		sc.ScrollTo(0, top, ui.Smooth)
		return false
	}
	if sc.Scrolling() && !late {
		return false
	}
	// The glide has ended, there or under the listener's wheel.
	if a.stalled++; a.stalled < listAimStall && !late {
		return false
	}
	return done()
}
