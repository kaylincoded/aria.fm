package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPage("playlist", (*shell).playlistPage) }

// playlistState is PlaylistPage's per-route state.
type playlistState struct {
	scroll ui.ScrollState
	// restSaid keeps the second fetch's failure to one toast, as the
	// effect that toasts it runs once.
	restSaid bool
}

// playlistPage is PlaylistPage.tsx: the cover and its hero, then every
// track of the playlist.
func (s *shell) playlistPage(c *ui.Context, r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *playlistState { return &playlistState{} })
	p, done, err := load(s, "playlist:"+r.id, func(b Backend) (*types.Playlist, error) { return b.GetPlaylist(r.id) })
	// The signed-in user id, so the menu can tell whether this playlist is
	// owned (Edit and Delete rather than Save).
	load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	if p == nil {
		ui.Scroll(c).Grow(1).Padding(24, px, 24, px).Children(func() {
			if !done {
				s.detailSkeleton(c, w)
				return
			}
			s.emptyState(c, "Couldn't load playlist", formatError(err, ""))
		})
		return
	}

	// A list or search response carries only the total; the detail fetch
	// fills in the first page of items.
	var items []types.PlaylistTrack
	if p.Tracks != nil {
		items = p.Tracks.Items
	}
	paging := false
	if p.Tracks != nil && len(items) < p.Tracks.Total {
		have, total := len(items), p.Tracks.Total
		rest, restDone, restErr := load(s, "playlist-rest:"+r.id, func(b Backend) ([]types.PlaylistTrack, error) {
			return b.GetPlaylistTracksAll(r.id, have, total)
		})
		paging = !restDone
		switch {
		case restErr != nil && !st.restSaid:
			st.restSaid = true
			s.toast(formatError(restErr, ""), toastError, "")
		case restDone:
			items = append(append([]types.PlaylistTrack{}, items...), rest...)
		}
	}
	// Spotify returns track=null where the uploader removed it or the
	// catalog dropped it. Totals count the surviving tracks, so the
	// duration matches what is actually drawn.
	visible := make([]*types.Track, 0, len(items))
	totalMs := 0
	for i := range items {
		if t := items[i].Track; t != nil {
			visible = append(visible, t)
			totalMs += t.DurationMs
		}
	}
	count := 0
	if p.Tracks != nil {
		count = p.Tracks.Total
	}
	if count == 0 {
		count = len(visible)
	}

	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	ui.Scroll(c).TrackScroll(&st.scroll).Grow(1).Padding(24, px, 24, px).Children(func() {
		s.playlistHero(c, p, totalMs, count, w)
		ui.Column(c).Gap(2).Children(func() {
			if len(visible) == 0 && !done {
				s.skeletonRows(c, 8)
			}
			for i, t := range visible {
				// A playlist may hold the same track twice, so the
				// position stays in the key.
				ui.Column(c).Key("t-" + t.URI + "-" + itoa(i)).Children(func() {
					s.trackRow(c, "row", t, trackRowOpts{
						wrapTitle:    true,
						current:      cur == t.URI,
						playing:      cur == t.URI && s.st.playing,
						pending:      s.pendingPlayURI == t.URI,
						onPlay:       func(uri string) { s.playContext(p.URI, uri) },
						onAddToQueue: s.addToQueue,
					}, w)
				})
			}
			if paging {
				ui.Text(c, "Loading…").FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).
					TextAlign(ui.Center).PaddingY(12).AlignSelf(ui.Stretch)
			}
		})
	})
}

// playlistHero is PlaylistPage's header. A right-click anywhere on it
// opens the playlist's menu, with Edit and Delete for the listener's own.
func (s *shell) playlistHero(c *ui.Context, p *types.Playlist, totalMs, count int, w float32) {
	k := &s.k
	sm := w >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row(c).Key("header").Margin(0, 0, 32, 0).Gap(gap).AlignItems(ui.Stretch)
	if header.RightClicked() {
		s.openMenu(header, s.playlistMenu(p,
			func() { s.editPlaylist(p) },
			func() { s.deletePlaylist(p) }))
	}
	header.Children(func() {
		ui.Row(c).Size(cover, cover).Shrink(0).Radius(rounded).Clip().Background(k.secondary).
			Justify(ui.Center).AlignItems(ui.Center).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
			if bmp := s.art.get(artURL(p.Images, "large")); bmp != nil {
				ui.Image(c, bmp).Size(cover, cover).Fit(ui.Cover)
			} else {
				ui.Icon(c, thinIcon("list-music", 1.25)).FontSize(48).TextColor(withAlpha(k.mutedForeground, 0.4))
			}
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Justify(ui.End).Children(func() {
			// hero-text-shadow plus foreground-alpha, as AlbumPage has it
			// (aria.fm-jwpx): the muted token is unreadable over a light
			// cover.
			kind := "private playlist"
			if p.Public {
				kind = "playlist"
			}
			ui.Text(c, strings.ToUpper(kind)).FontSize(text10).LetterSpacing(1).
				TextColor(withAlpha(k.foreground, 0.55))
			size := float32(text2XL)
			if sm {
				size = text4XL
			}
			title := ui.Text(c, p.Name).FontSize(size).FontWeight(300).LineHeight(1.25).MinWidth(0)
			if sm {
				title.SingleLine()
			} else {
				title.MaxLines(2)
			}
			if desc := plainDescription(p.Description); desc != "" {
				ui.Text(c, desc).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.75)).MaxLines(2)
			}
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			ui.Text(c, strings.Join(nonEmpty(
				"by "+owner,
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · ")).FontSize(textXS).TextColor(withAlpha(k.foreground, 0.65)).FontFeatures("tnum")
			ui.Row(c).Margin(12, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
				s.playButton(c, p.URI)
			})
		})
	})
}

// thinIcon is a lucide glyph at a stroke width of its own, as the TSX
// passes strokeWidth to one: icons.go draws every other glyph at lucide's
// default 2.
func thinIcon(name string, width float32) *ui.SVG {
	key := name + "@" + ftoa(width)
	if svg, ok := strokedIcons[key]; ok {
		return svg
	}
	body, ok := lucideGen[name]
	if !ok {
		panic("native: no lucide glyph " + name)
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + ftoa(width) + `" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	strokedIcons[key] = svg
	return svg
}

func ftoa(v float32) string { return strconv.FormatFloat(float64(v), 'g', -1, 32) }

// plainDescription is PlaylistPage's decodePlaylistDescription: Spotify's
// descriptions are HTML-flavored, so reduce them to plain text rather
// than trust the source enough to draw its markup (aria.fm-nq0).
func plainDescription(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(descriptionTag.ReplaceAllString(raw, "")))
}

var descriptionTag = regexp.MustCompile(`<[^>]*>`)
