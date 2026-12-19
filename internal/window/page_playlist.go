package window

import (
	"html"
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("playlist", (*Shell).playlistPage) }

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
func (s *Shell) playlistPage(r route, w float32) {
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p == nil {
		ui.ScrollView().Style(style.Grow(1), style.Padding(24, px+scrollGutter, 24, px)).Children(func() {
			if !done {
				s.detailSkeleton(w)
				return
			}
			s.pageFault(err, func() { s.forget("playlist:" + r.id); s.forget("playlist-rest:" + r.id) })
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
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case len(visible) == 0 && !done:
		tail = func() { s.skeletonList(8) }
	case paging:
		tail = func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Loading…")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.TextAlign(style.Center), style.Padding(12, 0, 12, 0), style.Width(style.Fill))
		}
	}
	s.headedList(&st.list, len(visible),
		func(i int) string { return visible[i].URI },
		func() { s.playlistHero(p, totalMs, count, w) },
		func(i int) {
			t := visible[i]
			s.trackRow("row", t, trackRowOpts{
				wrapTitle:    true,
				current:      cur == t.URI,
				playing:      cur == t.URI && s.st.playing,
				pending:      s.pendingPlayURI == t.URI,
				onPlay:       func(uri string) { s.playInContext(p.URI, uri) },
				onAddToQueue: s.addToQueue,
			}, w)
		}, tail).TrackScroll(&st.scroll).Style(style.Grow(1), style.Padding(24, px+scrollGutter, 24, px), style.Gap(listGap))
}

// playlistHero is PlaylistPage's header. A right-click anywhere on it
// opens the playlist's menu, with Edit and Delete for the listener's own.
func (s *Shell) playlistHero(p *types.Playlist, totalMs, count int, w float32) {
	k := &s.k
	sm := w >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row().Key("header").Style(style.Margin(0, 0, 32-listGap, 0), style.Gap(gap), style.Align(style.Stretch))
	// The header's onContextMenu, which a right-click on Play bubbles to
	// as well (aria.fm-i24e.19.48).
	menu := func(el ui.Element) {
		s.openMenu(el, func() []menuItem {
			return s.playlistMenu(p,
				func() { s.editPlaylist(p) },
				func() { s.deletePlaylist(p) })
		})
	}
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if header.RightClicked() {
		menu(header)
	}
	header.Children(func() {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip), style.Background(k.Secondary), style.Justify(style.Center), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp := s.art.sized(artURL(p.Images, "large"), cover); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(style.Width(cover), style.Height(cover))
			} else {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(thinIcon("list-music", 1.25)).Style(style.FontSize(48), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			}
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
			// hero-text-shadow plus foreground-alpha, as AlbumPage has it
			// (aria.fm-jwpx): the muted token is unreadable over a light
			// cover.
			kind := "private playlist"
			if p.Public {
				kind = "playlist"
			}
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(kind))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.Foreground, 0.55)))
			size := text2XL
			if sm {
				size = text4XL
			}
			title := size.on(ui.Text(p.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.MinWidth(0))
			if sm {
				// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
				title.SingleLine()
			} else {
				// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
				title.MaxLines(2)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if desc := plainDescription(p.Description); desc != "" {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text(desc)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.75)), style.MaxLines(2))
			}
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(strings.Join(nonEmpty(
				"by "+owner,
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · "))).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.65)), style.FontFeatures("tnum"))
			ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
				if play := s.playButton(p.URI); play.RightClicked() {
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
