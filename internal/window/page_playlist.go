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

// playlistState is PlaylistPage's per-route state.
type playlistState struct {
	// scroll is the page's place among its rows, which outlives the list.
	scroll *ui.ScrollState
	// restSaid keeps the second fetch's failure to one toast, as the
	// effect that toasts it runs once.
	restSaid bool
}

// playlistData is what the playlist page shows as of a revision.
type playlistData struct {
	p              *types.Playlist
	hinted, done   bool
	err, restErr   error
	visible        []*types.Track
	paging         bool
	totalMs, count int
}

// playlistPage is PlaylistPage.tsx: the cover and its hero, then every
// track of the playlist.
func (s *Shell) playlistPage(r route) {
	st := pageState(s, r, func() *playlistState { return &playlistState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	// What the page shows, read once a revision (aria.fm-gt8g).
	dm := ui.NewMemoFunc(bind(s, func() *playlistData { return s.playlistData(r) }), func(a, b *playlistData) bool { return false })
	data := dm.Get
	ui.Watch(func() bool { return data().restErr != nil }, func(failed, _ bool) {
		if failed && !st.restSaid {
			st.restSaid = true
			s.toast(formatError(dm.Peek().restErr, ""), toastError, "")
			s.touch()
		}
	})
	ui.DynamicOn(func() detailPhase {
		d := data()
		switch {
		case d.p != nil:
			return detailLoaded
		case d.done:
			return detailFailed
		}
		return detailLoading
	}, func(ph detailPhase) {
		switch ph {
		case detailLoading:
			ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(s.detailSkeleton)
		case detailFailed:
			ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(func() {
				s.pageFault(dm.Peek().err, s.act(func() { s.forget("playlist:" + r.id); s.forget("playlist-rest:" + r.id) }))
			})
		default:
			s.playlistBody(st, dm)
		}
	})
}

// playlistData reads what the playlist page shows: the playlist, the rest
// of its items, and the signed-in user, so the menu can tell whether this
// playlist is owned (Edit and Delete rather than Save).
func (s *Shell) playlistData(r route) *playlistData {
	defer s.asking(r.slot())()
	d := &playlistData{}
	p, done, err := load(s, "playlist:"+r.id, func(b Backend) (*types.Playlist, error) { return b.GetPlaylist(r.id) })
	d.done, d.err = done, err
	// peekPlaylist(id) ?? peekPlaylistHint(id): while the fetch is out, the
	// hint the previous page stashed paints the hero, and the rows wait as
	// skeletons (aria.fm-i24e.19.24). The items are the fetch's alone.
	if p == nil && !done {
		if h := s.peekHintPlaylist(r.id); h != nil {
			p, d.hinted = h, true
		}
	}
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	d.p = p
	if p == nil {
		return d
	}
	// A list or search response carries only the total; the detail fetch
	// fills in the first page of items.
	var items []types.PlaylistTrack
	if p.Tracks != nil && !d.hinted {
		items = p.Tracks.Items
	}
	if p.Tracks != nil && !d.hinted && len(items) < p.Tracks.Total {
		have, total := len(items), p.Tracks.Total
		rest, restDone, restErr := load(s, "playlist-rest:"+r.id, func(b Backend) ([]types.PlaylistTrack, error) {
			return b.GetPlaylistTracksAll(r.id, have, total)
		})
		d.paging = !restDone
		switch {
		case restErr != nil:
			d.restErr = restErr
		case restDone:
			items = append(append([]types.PlaylistTrack{}, items...), rest...)
		}
	}
	// Spotify returns track=null where the uploader removed it or the
	// catalog dropped it. Totals count the surviving tracks, so the
	// duration matches what is actually drawn.
	d.visible = make([]*types.Track, 0, len(items))
	for i := range items {
		if t := items[i].Track; t != nil {
			d.visible = append(d.visible, t)
			d.totalMs += t.DurationMs
		}
	}
	if p.Tracks != nil {
		d.count = p.Tracks.Total
	}
	if d.count == 0 {
		d.count = len(d.visible)
	}
	return d
}

// playlistBody is the loaded playlist page: one windowed list, the hero, a
// row for each track, and what closes it (component_tracklist.go,
// aria.fm-i24e.19.9). A playlist may hold the same track twice, which the
// position in the list's key keeps apart.
func (s *Shell) playlistBody(st *playlistState, dm *ui.Memo[*playlistData]) {
	k := &s.k
	data := dm.Get
	rows := bind(s, func() []detailRow {
		d := data()
		out := make([]detailRow, 0, len(d.visible)+2)
		out = append(out, detailRow{key: "head", i: -1, ver: detailHead{
			entity: d.p, hinted: d.hinted, count: d.count, totalMs: d.totalMs, sm: s.winW >= bpSM,
			name: d.p.Name, desc: d.p.Description, public: d.p.Public,
		}})
		for i, t := range d.visible {
			out = append(out, detailRow{key: t.URI + "#" + itoa(i), i: i, ver: s.trackVer(t, "")})
		}
		switch {
		case len(d.visible) == 0 && !d.done:
			out = append(out, detailRow{key: "tail", i: -1, ver: "skeleton"})
		case d.paging:
			out = append(out, detailRow{key: "tail", i: -1, ver: "loading"})
		}
		return out
	})
	s.detailList(st.scroll, playlistLabel, rows, func(row detailRow, at rowAt) {
		d := dm.Peek()
		switch {
		case row.key == "head":
			s.playlistHero(d.p, d.totalMs, d.count)
		case row.i >= 0:
			t, p := d.visible[row.i], d.p
			v := row.ver.(detailTrack)
			s.trackRow("row", t, at.track(t, trackRowOpts{
				wrapTitle:    true,
				current:      fixed(v.current),
				playing:      fixed(v.playing),
				pending:      fixed(v.pending),
				onPlay:       func(uri string) { s.playInContext(p.URI, uri) },
				onAddToQueue: s.addToQueue,
			}))
		case row.ver == "skeleton":
			s.skeletonList(8)
		default:
			textXS.on(ui.Text("Loading…")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.TextAlign(style.Center), style.Padding(12, 0, 12, 0), style.Width(style.Fill))
		}
	}).Style(style.Grow(1), style.Gap(listGap), style.Padding(bind(s, s.detailPadX)))
}

// playlistHero is PlaylistPage's header. A right-click anywhere on it
// opens the playlist's menu, with Edit and Delete for the listener's own.
// It is made for the window's breakpoint and the playlist's values as they
// stand; the list makes it again when they change.
func (s *Shell) playlistHero(p *types.Playlist, totalMs, count int) {
	k := &s.k
	sm := s.winW >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row().Key("header").Style(style.Margin(0, 0, 32-listGap, 0), style.Gap(gap), style.Align(style.Stretch))
	// The header's onContextMenu, which a right-click on Play bubbles to
	// as well (aria.fm-i24e.19.48).
	menu := func(at ui.Point) {
		s.openMenu(at, func() []menuItem {
			return s.playlistMenu(p,
				func() { s.editPlaylist(p) },
				func() { s.deletePlaylist(p) })
		})
	}
	s.onRightClick(header, menu)
	header.Children(func() {
		ui.Row().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })),
			style.Justify(style.Center), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			s.pageArt(artURL(p.Images, "large"), func() float32 { return cover }, style.Of(style.Width(cover), style.Height(cover)), func() {
				ui.Icon(thinIcon("list-music", 1.25)).Style(style.FontSize(48), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
			})
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
			// hero-text-shadow plus foreground-alpha, as AlbumPage has it
			// (aria.fm-jwpx): the muted token is unreadable over a light
			// cover.
			kind := "private playlist"
			if p.Public {
				kind = "playlist"
			}
			text10.on(ui.Text(strings.ToUpper(kind))).Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.55) })))
			size := text2XL
			lines := style.MaxLines(2)
			if sm {
				size, lines = text4XL, style.SingleLine(true)
			}
			size.on(ui.Text(p.Name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.MinWidth(0), lines)
			if desc := plainDescription(p.Description); desc != "" {
				textSM.on(ui.Text(desc)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.75) })), style.MaxLines(2))
			}
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			textXS.on(ui.Text(strings.Join(nonEmpty(
				"by "+owner,
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · "))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.65) })), style.FontFeatures("tnum"))
			ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				play := s.playButton(p.URI)
				s.onRightClick(play, menu)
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
