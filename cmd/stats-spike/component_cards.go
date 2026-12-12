package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// components/EntityCards.tsx, components/EmptyState.tsx and the card half
// of components/Skeleton.tsx: the grid and the album, artist and playlist
// cards the Library tabs and the Search results both show
// (aria.fm-epux.5).

// gridColumns is EntityCards' Grid: grid-cols-2 sm:grid-cols-3
// md:grid-cols-4 lg:grid-cols-5.
func gridColumns(w float32) int {
	switch {
	case w >= bpLG:
		return 5
	case w >= bpMD:
		return 4
	case w >= bpSM:
		return 3
	}
	return 2
}

// cardCover is a card's square: the artwork, or the secondary panel under
// whatever fallback draws. zooms is the cards whose cover scales on the
// card's hover (group-hover:scale-105), and hover whether it is hovered: the
// cover is decoded for the square as the hover shows it, so the pointer finds
// it sharp and decodes nothing (aria.fm-i24e.32).
func (s *Shell) cardCover(url, alt string, radius float32, zooms, hover bool, fallback func()) {
	k := &s.k
	// The spike has no network and no art cache (aria.fm-gt8g.1): the
	// square always shows its fallback. The app's cache sizes the decode to
	// box.LayoutBounds().W of the last frame; in 1.0 that is the box's
	// Size() reader, read in an Image's binding.
	ui.Box().Key("cover").Style(style.AspectRatio(1), style.Width(style.Fill), style.Radius(radius), style.Background(k.Secondary), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		if fallback != nil {
			fallback()
		}
	})
}

const cardZoom = 1.05
