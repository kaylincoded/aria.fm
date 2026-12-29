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

// skeletonList is SkeletonRows in a track list's place, spaced as its rows
// are.
func (s *Shell) skeletonList(n int) {
	ui.Column().Key("skeleton").Style(style.Gap(listGap)).Children(func() { s.skeletonRows(n) })
}
