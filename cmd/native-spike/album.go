package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPage("album", (*shell).albumPage) }

// albumState is AlbumPage's per-route state: where the list is scrolled,
// the focus-track hint it consumes, the row it still has to center, and
// the primary artist's photo the hero backdrop is drawn from.
type albumState struct {
	scroll   ui.ScrollState
	focusURI string
	// didScroll is didScrollRef: the list is aimed once per visit, so
	// playback advancing doesn't yank it; center is the URI still waiting
	// for its row to be laid out.
	didScroll bool
	center    string
	heroURL   string
	// restSaid keeps the second fetch's failure to one toast, as the
	// effect that toasts it runs once.
	restSaid bool
}

// albumPage is AlbumPage.tsx: the cover and its hero, then every track of
// the album in a panel over the backdrop.
func (s *shell) albumPage(c *ui.Context, r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *albumState { return &albumState{} })
	// The hint is consumed on arrival, as takeFocusTrack does on mount; a
	// fresh one re-aims a page that has been visited before.
	if uri := takeFocusTrack(r.id); uri != "" {
		st.focusURI, st.didScroll = uri, false
	}
	a, done, err := load(s, "album:"+r.id, func(b Backend) (*types.Album, error) { return b.GetAlbum(r.id) })
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	// Only the full skeleton when there is nothing at all: the entity cache
	// usually has the album the moment the page opens.
	if a == nil {
		ui.Scroll(c).Grow(1).Padding(24, px, 24, px).Children(func() {
			if !done {
				s.detailSkeleton(c, w)
				return
			}
			s.emptyState(c, "Couldn't load album", formatError(err, ""))
		})
		return
	}

	// A list or search response leaves tracks out altogether; only
	// GetAlbum's detail fetch fills them in.
	var tracks []types.Track
	if a.Tracks != nil {
		tracks = a.Tracks.Items
	}
	// Albums over one page: the rest comes in one call, which fetches the
	// remaining pages concurrently.
	paging := false
	if a.Tracks != nil && len(tracks) < a.Tracks.Total {
		have := len(tracks)
		rest, restDone, restErr := load(s, "album-rest:"+r.id, func(b Backend) ([]types.Track, error) {
			return b.GetAlbumTracksAll(r.id, have)
		})
		paging = !restDone
		switch {
		case restErr != nil && !st.restSaid:
			st.restSaid = true
			s.toast(formatError(restErr, ""), toastError, "")
		case restDone:
			tracks = append(append([]types.Track{}, tracks...), rest...)
		}
	}

	// The album's artists come back without images, so the backdrop photo
	// needs the full artist. Its hero is what HeroBackdrop and the frost
	// behind the rows both read (aria.fm-epux.3, aria.fm-epux.6).
	if len(a.Artists) > 0 {
		id := a.Artists[0].ID
		if ar, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) }); ar != nil {
			st.heroURL = artURL(ar.Images, "large")
			s.art.get(st.heroURL)
		}
	}

	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	target := st.focusURI
	if target == "" {
		target = cur
	}
	if !st.didScroll && target != "" && slices.ContainsFunc(tracks, func(t types.Track) bool { return t.URI == target }) {
		st.didScroll, st.center = true, target
	}

	totalMs := 0
	for i := range tracks {
		totalMs += tracks[i].DurationMs
	}
	count := 0
	if a.Tracks != nil {
		count = a.Tracks.Total
	}
	if count == 0 {
		count = len(tracks)
	}

	scroll := ui.Scroll(c).TrackScroll(&st.scroll).Grow(1).Padding(24, px, 24, px)
	scroll.Children(func() {
		s.albumHero(c, a, totalMs, count, w)
		// FrostPanel.tsx: the translucent card the rows sit on, so track
		// text never sits directly on the hero backdrop. The frosted copy
		// of the hero inside it is FrostPanel's own (aria.fm-epux.6).
		ui.Column(c).Padding(8).Radius(rounded).Clip().Background(withAlpha(k.card, 0.4)).
			BorderWidth(1).BorderColor(withAlpha(k.border, 0.5)).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				if len(tracks) == 0 && !done {
					s.skeletonRows(c, 8)
				}
				for i := range tracks {
					t := &tracks[i]
					n := t.TrackNumber
					if n == 0 {
						n = i + 1
					}
					row := ui.Column(c).Key(albumRowKey(t))
					row.Children(func() {
						s.trackRow(c, "row", t, trackRowOpts{
							trackNumber:  n,
							hideArtists:  singleArtistAlbum(a, t),
							hideAlbum:    true,
							wrapTitle:    true,
							current:      cur == t.URI,
							playing:      cur == t.URI && s.st.playing,
							pending:      s.pendingPlayURI == t.URI,
							onPlay:       func(uri string) { s.playContext(a.URI, uri) },
							onAddToQueue: s.addToQueue,
						}, w)
					})
					if st.center == t.URI {
						s.centerRow(c, &st.scroll, scroll, row, &st.center)
					}
				}
				if paging {
					ui.Text(c, "Loading…").FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).
						TextAlign(ui.Center).PaddingY(12).AlignSelf(ui.Stretch)
				}
			})
		})
	})
}

// albumHero is AlbumPage's header: the cover, the type, the name, the
// artists, the counts and Play. A right-click anywhere on it opens the
// album's menu.
func (s *shell) albumHero(c *ui.Context, a *types.Album, totalMs, count int, w float32) {
	k := &s.k
	sm := w >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row(c).Key("header").Margin(0, 0, 32, 0).Gap(gap).AlignItems(ui.Stretch)
	if header.RightClicked() {
		s.openMenu(header, s.albumMenu(a))
	}
	header.Children(func() {
		ui.Box(c).Size(cover, cover).Shrink(0).Radius(rounded).Clip().Background(k.secondary).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
			if bmp := s.art.get(artURL(a.Images, "large")); bmp != nil {
				ui.Image(c, bmp).Size(cover, cover).Fit(ui.Cover)
			}
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Justify(ui.End).Children(func() {
			// Hero secondary text is foreground-alpha, not the muted token
			// (aria.fm-jwpx): muted-foreground is calibrated for the
			// near-black page and washes out over a light cover.
			kind := a.AlbumType
			if kind == "" {
				kind = "album"
			}
			ui.Text(c, strings.ToUpper(kind)).FontSize(text10).LetterSpacing(1).
				TextColor(withAlpha(k.foreground, 0.55))
			size := float32(text2XL)
			if sm {
				size = text4XL
			}
			title := ui.Text(c, a.Name).FontSize(size).FontWeight(300).LineHeight(1.25).MinWidth(0)
			if sm {
				title.SingleLine()
			} else {
				title.MaxLines(2)
			}
			s.heroArtists(c, a.Artists, w)
			ui.Text(c, strings.Join(nonEmpty(
				formatReleaseDate(a.ReleaseDate, a.ReleaseDatePrecision),
				plural(count, "track"),
				fmtDetailDuration(totalMs),
			), " · ")).FontSize(textXS).TextColor(withAlpha(k.foreground, 0.65)).FontFeatures("tnum")
			ui.Row(c).Margin(12, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
				s.playButton(c, a.URI)
			})
		})
	})
}

// heroArtists are a detail hero's artist links: text-sm, set in the
// foreground rather than the muted token, as the rest of the hero is.
func (s *shell) heroArtists(c *ui.Context, as []types.Artist, w float32) {
	k := &s.k
	ui.Row(c).Key("hero-artists").MinWidth(0).Clip().Children(func() {
		for i := range as {
			a := &as[i]
			if i > 0 {
				ui.Text(c, ", ").FontSize(textSM).TextColor(withAlpha(k.foreground, 0.85)).Shrink(0)
			}
			b := ui.ButtonBase(c.Key(i)).MinWidth(0).Label(a.Name).Cursor(ui.CursorPointer)
			if b.Clicked() {
				s.navArtist(a.ID)
			}
			ink := withAlpha(k.foreground, 0.85)
			if b.Hovered() {
				ink = k.foreground
				// warmArtist: the page under the pointer is fetched
				// before it is asked for.
				id := a.ID
				load(s, "artist:"+id, func(bk Backend) (*types.Artist, error) { return bk.GetArtist(id) })
			}
			b.Children(func() {
				l := ui.Text(c, a.Name).FontSize(textSM).TextColor(ink).SingleLine().MinWidth(0)
				if b.Hovered() {
					l.Underline()
				}
			})
		}
	})
}

// playButton is the hero's Play: it starts the album or playlist in its
// own context, so the rest of it follows.
func (s *shell) playButton(c *ui.Context, contextURI string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("play-context")).PaddingX(16).PaddingY(8).Radius(roundFull).
		Label("Play").Cursor(ui.CursorPointer)
	bg := k.primary
	if b.Hovered() {
		bg = withAlpha(k.primary, 0.9)
	}
	if b.Clicked() {
		s.playContext(contextURI, "")
	}
	b.Background(bg).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if s.pendingPlayURI == contextURI {
				ui.Spinner(c).Size(14, 14).TextColor(k.primaryFg)
			} else {
				ui.Icon(c, solidIcon("play")).FontSize(14).TextColor(k.primaryFg)
			}
			ui.Text(c, "Play").FontSize(textSM).TextColor(k.primaryFg)
		})
	})
}

// playContext is App.tsx's handlePlayInContext: a row or a hero's Play
// button, started in the album's or playlist's context URI.
func (s *shell) playContext(contextURI, trackURI string) {
	pending := trackURI
	if pending == "" {
		pending = contextURI
	}
	s.playURI(pending, func() error {
		return s.b.Play(types.PlayRequest{ContextURI: contextURI, OffsetURI: trackURI})
	})
}

// centerRow is lib/scroll.ts's scrollRowToCenter, a frame late: an
// element's bounds are the last frame's, so the page asks for the frame
// that will have them and moves then. done is cleared once it has moved.
func (s *shell) centerRow(c *ui.Context, st *ui.ScrollState, scroll, row ui.Element, done *string) {
	rb, sb := row.Bounds(), scroll.Bounds()
	if rb.H == 0 || sb.H == 0 {
		c.AnimationFrame()
		return
	}
	st.ScrollTo(0, max(0, st.Y+(rb.Y-sb.Y)-(sb.H-rb.H)/2), ui.Smooth)
	*done = ""
}

// detailSkeleton is the hero and rows a detail page shows while it has
// nothing at all: AlbumPage's and PlaylistPage's placeholder, which are
// the same markup.
func (s *shell) detailSkeleton(c *ui.Context, w float32) {
	k := &s.k
	gap, cover := float32(16), float32(112)
	if w >= bpSM {
		gap, cover = 24, 192
	}
	ui.Row(c).Margin(0, 0, 32, 0).Gap(gap).Children(func() {
		ui.Box(c).Size(cover, cover).Shrink(0).Radius(rounded).Background(k.secondary)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(12).Justify(ui.End).Children(func() {
			ui.Box(c).Size(80, 12).Radius(rounded).Background(withAlpha(k.secondary, 0.6))
			ui.Box(c).Height(32).WidthPercent(66).Radius(rounded).Background(k.secondary)
			ui.Box(c).Height(12).WidthPercent(33).Radius(rounded).Background(withAlpha(k.secondary, 0.6))
		})
	})
	s.skeletonRows(c, 10)
}

// emptyState is EmptyState.tsx: a title and the hint under it, centered.
func (s *shell) emptyState(c *ui.Context, title, hint string) {
	k := &s.k
	ui.Column(c).Padding(64, 24, 64, 24).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.6)).
				MaxWidth(384).LineHeight(1.625).TextAlign(ui.Center)
		}
	})
}

// albumRowKey is the key an album row is kept under: the track's id, or
// its URI where Spotify left the id out.
func albumRowKey(t *types.Track) string {
	if t.ID != "" {
		return "t-" + t.ID
	}
	return "u-" + t.URI
}

// singleArtistAlbum hides the artist sub-line on tracks whose artists
// exactly match the album's. Featuring artists on a single track still
// show — useful signal on a compilation.
func singleArtistAlbum(a *types.Album, t *types.Track) bool {
	if len(a.Artists) != len(t.Artists) {
		return false
	}
	ids := func(as []types.Artist) []string {
		out := make([]string, 0, len(as))
		for i := range as {
			out = append(out, as[i].ID)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(ids(a.Artists), ids(t.Artists))
}

// fmtDetailDuration is AlbumPage's fmtAlbumDuration and PlaylistPage's
// fmtPlaylistDuration, which are the same: "1h 23m" / "42m 05s" / "48s",
// Spotify's detail-page convention rather than fmtTime's m:ss.
func fmtDetailDuration(ms int) string {
	total := max(ms, 0) / 1000
	h, m, sec := total/3600, (total%3600)/60, total%60
	switch {
	case h > 0:
		return itoa(h) + "h " + itoa(m) + "m"
	case m > 0:
		return itoa(m) + "m " + pad2(sec) + "s"
	}
	return itoa(sec) + "s"
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// nonEmpty is the hero meta line's .filter(Boolean).
func nonEmpty(parts ...string) []string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// focusTrack is lib/hints.ts's: the row a navigation to an album means,
// which the album page centers once. The command palette's track rows set
// it (aria.fm-epux.4).
var focusTrack struct{ albumID, uri string }

func hintFocusTrack(albumID, uri string) { focusTrack.albumID, focusTrack.uri = albumID, uri }

func takeFocusTrack(albumID string) string {
	if focusTrack.albumID == "" || focusTrack.albumID != albumID {
		return ""
	}
	uri := focusTrack.uri
	focusTrack.albumID, focusTrack.uri = "", ""
	return uri
}
