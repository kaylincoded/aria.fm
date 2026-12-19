package window

import (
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

// listSlot is one row of a headedList: the header (i -1), track i, or the
// tail (i -2), under its key.
type listSlot struct {
	i   int
	key string
}

// headedList is that list: head as row 0, n rows built by row, then tail
// when it isn't nil. key names row i's item; the position goes into the
// list's key with it, so a track held twice is two rows with their own
// state, and a row's state follows its item as long as it keeps its place.
// n and key are read in a binding, which follows what they read: a row is
// made as it shows, and made anew as its key changes (aria.fm-gt8g). The
// callbacks run when the list makes a row, after the page has returned:
// they must close over what they need.
//
// The v0.11 list took each row it had not measured for 32 high and held
// back the covers of the rows its first frame built (firstRows); give the
// list .EstimatedRowHeight(56) where its rows are tracks.
func (s *Shell) headedList(n func() int, key func(i int) string, head func(), row func(i int), tail func()) *ui.ListElement[listSlot, string] {
	slots := bind(s, func() []listSlot { return headedSlots(n(), key, tail != nil) })
	return ui.List(slots, func(sl listSlot) string { return sl.key }, func(sl listSlot, _ ui.ListRow) {
		switch sl.i {
		case -1:
			head()
		case -2:
			tail()
		default:
			row(sl.i)
		}
	})
}

// headedSlots are a headedList's rows: the header, n rows under their
// item's key and position, and the tail when there is one.
func headedSlots(n int, key func(i int) string, tail bool) []listSlot {
	out := make([]listSlot, 0, n+2)
	out = append(out, listSlot{i: -1, key: "head"})
	for i := range n {
		out = append(out, listSlot{i: i, key: key(i) + "#" + itoa(i)})
	}
	if tail {
		out = append(out, listSlot{i: -2, key: "tail"})
	}
	return out
}

// skeletonList is SkeletonRows in a track list's place, spaced as its rows
// are.
func (s *Shell) skeletonList(n int) {
	ui.Column().Key("skeleton").Style(style.Gap(listGap)).Children(func() { s.skeletonRows(n) })
}
