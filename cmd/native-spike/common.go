package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// emph is lib/libraryFilter's Emph: text with the first match of q set
// apart — semibold, or for muted text medium in the foreground color. q is
// already normalized, as normQuery leaves it.
func emph(c *ui.Context, text, q string, ink ui.Color, muted bool) ui.Element {
	i := -1
	if q != "" {
		i = strings.Index(normQuery(text), q)
	}
	if i < 0 {
		return ui.Text(c, text).TextColor(ink)
	}
	hi := ui.Span{Text: text[i : i+len(q)], Color: ink, Weight: 600}
	if muted {
		hi.Color, hi.Weight = ariaTokens.foreground, 500
	}
	return ui.RichText(c,
		ui.Span{Text: text[:i], Color: ink},
		hi,
		ui.Span{Text: text[i+len(q):], Color: ink},
	)
}

// normQuery is lib/libraryFilter's: case folded, so a match ignores case.
func normQuery(s string) string { return strings.ToLower(s) }

// sinTurn is sin of a fraction of a turn.
func sinTurn(t float64) float64 { return math.Sin(2 * math.Pi * t) }

// emptyState is EmptyState.tsx: a title and the hint under it, centered.
func (s *shell) emptyState(c *ui.Context, title, hint string) {
	k := &s.k
	ui.Column(c.Key("empty")).PaddingX(24).PaddingY(64).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).LineHeight(1.625).MaxWidth(384).
				TextColor(withAlpha(k.mutedForeground, 0.6)).TextAlign(ui.Center)
		}
	})
}

// playInContext is App.tsx's handlePlayInContext: start at trackURI but keep
// the album or playlist context, so Next advances through it.
func (s *shell) playInContext(contextURI, trackURI string) {
	pending := trackURI
	if pending == "" {
		pending = contextURI
	}
	s.playURI(pending, func() error {
		return s.b.Play(types.PlayRequest{ContextURI: contextURI, OffsetURI: trackURI})
	})
}

// playTrackList is App.tsx's handlePlayTrackList, for a list with no context
// URI of its own (an artist's top tracks). A single URI would end with no
// successor and leave Spotify stuck, so the whole list is the context.
func (s *shell) playTrackList(uris []string, offsetURI string) {
	if len(uris) == 0 {
		return
	}
	pending := offsetURI
	if pending == "" {
		pending = uris[0]
	}
	s.playURI(pending, func() error {
		return s.b.Play(types.PlayRequest{URIs: uris, OffsetURI: offsetURI})
	})
}
