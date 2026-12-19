package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// A library playlist's subtitle is CommandPalette.tsx:683's
// `<span className="truncate text-xs …">`: what doesn't fit beside the
// thumbnail ends with an ellipsis. Here the line kept its whole width and
// the row's edge cut it mid-letter (aria.fm-i24e.33).
func TestPalettePlaylistSubtitleEndsWithAnEllipsis(t *testing.T) {
	pl := types.Playlist{ID: "pl-long", Name: "Wintering List"}
	pl.Tracks = &types.PlaylistTracksPage{Total: 123456}
	const sub = "Playlist · 123,456 tracks"
	for _, c := range []struct {
		w    int
		zoom float32
		cut  bool
	}{{1280, 1, false}, {360, 1, false}, {360, 2, true}} {
		s, tt, _ := newTestShell(t, c.w, 800, false)
		tt.SetZoom(c.zoom)
		asHandler(s, func() { s.cache["user:playlists"] = &loaded{v: []types.Playlist{pl}, done: true} })
		asHandler(s, s.openPalette)
		settle(tt)
		tt.Type("wintering list")
		settle(tt)
		tt.Advance(paletteDebounce + 20*time.Millisecond)
		settle(tt)
		shot(t, tt, "palette-playlist-sub-"+itoa(c.w))
		row := found(t, tt, pl.Name)
		r, ok := tt.Find(sub)
		if !ok {
			t.Fatalf("%d wide at %v: no %q: %q", c.w, c.zoom, sub, paletteTexts(tt))
		}
		panel := found(t, tt, "Command palette")
		if end := panel.X + panel.W - 8; r.X+r.W > end+0.5 {
			t.Errorf("%d wide at %v: the subtitle runs to x=%.1f past the row's text, which ends at %.1f; the 0.8.x app truncates it", c.w, c.zoom, r.X+r.W, end)
		}
		if !near1(r.H, 16*c.zoom) || row.H > 52*c.zoom+1 {
			t.Errorf("%d wide at %v: the subtitle is %.1f tall and the row %.1f; one line, as the 0.8.x app's", c.w, c.zoom, r.H, row.H)
		}
		// The last 7px of the line, over the glyphs' upper half: a letter or
		// digit cut by the row's edge inks it, an ellipsis' dots sit on the
		// baseline and don't.
		img := tt.Image()
		bg := img.RGBAAt(int(r.X+r.W)+2, int(r.Y)+2)
		inked := 0
		for x := int(r.X + r.W - 7*c.zoom); x < int(r.X+r.W); x++ {
			for y := int(r.Y + r.H*0.25); y < int(r.Y+r.H*0.55); y++ {
				p := img.RGBAAt(x, y)
				if d := absDiff(p.R, bg.R) + absDiff(p.G, bg.G) + absDiff(p.B, bg.B); d > 60 {
					inked++
				}
			}
		}
		if c.cut && inked > 0 {
			t.Errorf("%d wide at %v: the line's last 7px are inked above the baseline (%d pixels): cut mid-glyph, where the 0.8.x app ends it with an ellipsis", c.w, c.zoom, inked)
		}
		if !c.cut && r.W < 116*c.zoom {
			t.Errorf("%d wide at %v: the subtitle is %.1f wide, cut where it fits whole", c.w, c.zoom, r.W)
		}
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
