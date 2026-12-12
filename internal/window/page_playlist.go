package window

import (
	"html"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("playlist", (*Shell).playlistPage) }

// playlistState is PlaylistPage's per-route state.
type playlistState struct {
	// list is the page's place among its rows, and scroll its offset.
	list   ui.ListState
	scroll ui.ScrollState
	// restSaid keeps the second fetch's failure to one toast, as the
	// effect that toasts it runs once.
	restSaid bool
}

// playlistPage is PlaylistPage.tsx: the cover and its hero, then every
// track of the playlist.
func (s *Shell) playlistPage(c *ui.Context, r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *playlistState { return &playlistState{} })
	p, done, err := load(s, "playlist:"+r.id, func(b Backend) (*types.Playlist, error) { return b.GetPlaylist(r.id) })
	// peekPlaylist(id) ?? peekPlaylistHint(id): while the fetch is out, the
	// hint the previous page stashed paints the hero, and the rows wait as
	// skeletons (aria.fm-i24e.19.24). The items are the fetch's alone.
	hinted := false
	if p == nil && !done {
		if h := s.peekHintPlaylist(r.id); h != nil {
			p, hinted = h, true
		}
	}
	// The signed-in user id, so the menu can tell whether this playlist is
	// owned (Edit and Delete rather than Save).
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	if p == nil {
		ui.Scroll(c).Grow(1).Padding(24, px+scrollGutter, 24, px).Children(func() {
			if !done {
				s.detailSkeleton(c, w)
				return
			}
			s.pageFault(c, err, func() { s.forget("playlist:" + r.id); s.forget("playlist-rest:" + r.id) })
		})
		return
	}

	// A list or search response carries only the total; the detail fetch
	// fills in the first page of items.
	var items []types.PlaylistTrack
	if p.Tracks != nil && !hinted {
		items = p.Tracks.Items
	}
	paging := false
	if p.Tracks != nil && !hinted && len(items) < p.Tracks.Total {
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
	// The page is one windowed list: the hero, a row for each track, and
	// what closes it (component_tracklist.go, aria.fm-i24e.19.9). A playlist may hold
	// the same track twice, which the position in the list's key keeps
	// apart.
	var tail func()
	switch {
	case len(visible) == 0 && !done:
		tail = func() { s.skeletonList(c, 8) }
	case paging:
		tail = func() {
			textXS.on(ui.Text(c, "Loading…")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).
				TextAlign(ui.Center).PaddingY(12).FillWidth()
		}
	}
	s.headedList(c, &st.list, len(visible),
		func(i int) string { return visible[i].URI },
		func() { s.playlistHero(c, p, totalMs, count, w) },
		func(i int) {
			t := visible[i]
			s.trackRow(c, "row", t, trackRowOpts{
				wrapTitle:    true,
				current:      cur == t.URI,
				playing:      cur == t.URI && s.st.playing,
				pending:      s.pendingPlayURI == t.URI,
				onPlay:       func(uri string) { s.playInContext(p.URI, uri) },
				onAddToQueue: s.addToQueue,
			}, w)
		}, tail).TrackScroll(&st.scroll).Grow(1).Padding(24, px+scrollGutter, 24, px).Gap(listGap)
}

// playlistHero is PlaylistPage's header. A right-click anywhere on it
// opens the playlist's menu, with Edit and Delete for the listener's own.
func (s *Shell) playlistHero(c *ui.Context, p *types.Playlist, totalMs, count int, w float32) {
	k := &s.k
	sm := w >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row(c).Key("header").Margin(0, 0, 32-listGap, 0).Gap(gap).AlignItems(ui.Stretch)
	// The header's onContextMenu, which a right-click on Play bubbles to
	// as well (aria.fm-i24e.19.48).
	menu := func(el ui.Element) {
		s.openMenu(el, func() []menuItem {
			return s.playlistMenu(p,
				func() { s.editPlaylist(p) },
				func() { s.deletePlaylist(p) })
		})
	}
	if header.RightClicked() {
		menu(header)
	}
	header.Children(func() {
		ui.Row(c).Size(cover, cover).Shrink(0).Radius(rounded).Clip().Background(k.Secondary).
			Justify(ui.Center).AlignItems(ui.Center).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
			if bmp := s.art.sized(artURL(p.Images, "large"), cover); bmp != nil {
				ui.Image(c, bmp).Size(cover, cover).Fit(ui.Cover)
			} else {
				ui.Icon(c, thinIcon("list-music", 1.25)).FontSize(48).TextColor(theme.WithAlpha(k.MutedForeground, 0.4))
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
			text10.on(ui.Text(c, strings.ToUpper(kind))).LetterSpacing(1).
				TextColor(theme.WithAlpha(k.Foreground, 0.55))
			size := text2XL
			if sm {
				size = text4XL
			}
			title := size.on(ui.Text(c, p.Name)).FontWeight(300).LineHeight(1.25).MinWidth(0)
			if sm {
				title.SingleLine()
			} else {
				title.MaxLines(2)
			}
			if desc := plainDescription(p.Description); desc != "" {
				textSM.on(ui.Text(c, desc)).TextColor(theme.WithAlpha(k.Foreground, 0.75)).MaxLines(2)
			}
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			textXS.on(ui.Text(c, strings.Join(nonEmpty(
				"by "+owner,
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · "))).TextColor(theme.WithAlpha(k.Foreground, 0.65)).FontFeatures("tnum")
			ui.Row(c).Margin(12, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
				if play := s.playButton(c, p.URI); play.RightClicked() {
					menu(play)
				}
			})
		})
	})
}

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
