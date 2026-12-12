package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// libraryPadX is the page's px-4 sm:px-6, which the header and every tab's
// content share.
func libraryPadX(w float32) float32 {
	if w >= bpSM {
		return 24
	}
	return 16
}

// tabPill is a tab's label as a page's header draws it: small capitals,
// and a ground behind the tab in front. The Library's tabs and the Stats
// page's are the same part (aria.fm-wl67.21).
func (s *Shell) tabPill(key, label string, on bool, w float32) ui.Element {
	k := &s.k
	padX := float32(8)
	spacing := float32(0.3) // tracking-wide
	if w >= bpSM {
		padX, spacing = 12, 1.2 // tracking-widest
	}
	// The ink under the pointer is a state of the label's style, following
	// the button as its group (aria.fm-gt8g.1): no hover poll.
	ink := style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.GroupHover(style.TextColor(theme.WithAlpha(k.Foreground, 0.9))))
	b := ui.ButtonBase().Key(key).Group().Style(style.NoShrink(true), style.Padding(4, padX, 4, padX), style.Radius(rounded)).Label(label)
	if on {
		b = b.Style(style.Background(k.Secondary))
		ink = style.TextColor(k.Foreground)
	}
	b.Children(func() {
		textXS.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(spacing), ink)
	})
	return b
}

func (s *Shell) skeletonRows(n int, w float32) {
	k := &s.k
	faint := theme.WithAlpha(k.Secondary, 0.4)
	ui.Column().Key("skeleton-rows").Style(style.Gap(2)).Children(func() {
		for i := range n {
			ui.Row().Key(i).Style(style.Padding(6, 8, 6, 8), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Radius(roundSM), style.Background(k.Secondary))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Box().Style(style.Height(12), style.Width(style.Percent(50)), style.Radius(roundFull), style.Background(k.Secondary))
					ui.Box().Style(style.Height(10), style.Width(style.Percent(100.0/3)), style.Radius(roundFull), style.Background(theme.WithAlpha(k.Secondary, 0.6)))
				})
				if w >= bpMD {
					ui.Box().Style(style.Width(128), style.Height(12), style.NoShrink(true), style.Radius(roundFull), style.Background(faint))
				}
				ui.Box().Style(style.Width(40), style.Height(12), style.NoShrink(true), style.Radius(roundFull), style.Background(faint))
			})
		}
	})
}
