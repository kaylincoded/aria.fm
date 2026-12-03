package window

import (
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("station", (*Shell).stationPage) }

// stationState is what StationPage keeps between frames: where the list is
// scrolled, and what its centering effect last ran for.
type stationState struct {
	// list is the page's place among its rows, and scroll its offset.
	list   ui.ListState
	scroll ui.ScrollState
	// aimedView and aimedURI are the effect's dependencies as it last saw
	// them, [station, currentTrackUri].
	aimedView *types.StationView
	aimedURI  string
}

// stationPage is StationPage.tsx: the "Go to radio" browse view, a
// point-in-time snapshot of a radio station. Both the header Play button
// and a row click start the station in the order shown. The station is
// dynamic, so this list is a preview, not a playlist.
func (s *Shell) stationPage(c *ui.Context, r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *stationState { return &stationState{} })
	seed := r.id
	key := "station:" + seed
	view, done, err := load(s, key, func(b Backend) (*types.StationView, error) { return b.GetStation(seed) })
	loading := !done

	if done && err != nil {
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, scrollGutter, 0, 0).Children(func() {
			ui.Column(c.Key("station-error")).PaddingX(24).PaddingY(96).Gap(16).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Box(c).Size(64, 64).Radius(roundFull).Background(k.Secondary).
					Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, thinIcon("radio", 1.25)).FontSize(28).TextColor(theme.WithAlpha(k.MutedForeground, 0.5))
				})
				ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
					textSM.on(ui.Text(c, "Couldn't load this radio")).FontWeight(500).TextColor(k.Foreground)
					textXS.on(ui.Text(c, formatError(err, "Could not load radio"))).
						TextColor(theme.WithAlpha(k.MutedForeground, 0.7)).TextAlign(ui.Center)
				})
				b := ui.ButtonBase(c.Key("retry")).PaddingX(16).PaddingY(8).Radius(roundFull).Label("Try again")
				bg := k.Secondary
				if b.Hovered() {
					bg = theme.WithAlpha(k.Secondary, 0.8)
				}
				// Re-run the fetch for the same seed, as reloadKey does. The
				// station that lands is a new one, which the centering reads.
				if b.Clicked() {
					s.forget(key)
				}
				b.Background(bg).Children(func() {
					textSM.on(ui.Text(c, "Try again")).TextColor(k.Foreground)
				})
			})
		})
		return
	}

	var tracks []types.Track
	name, cover := "Radio", ""
	if loading {
		name = "Loading…"
	}
	if view != nil {
		tracks = view.Tracks
		cover = view.ImageURL
		if view.Name != "" {
			name = view.Name
		}
	}
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	// The backend serves a cached snapshot, so the current track sits
	// wherever it fell in the list (or is absent past row 100). The TSX's
	// effect runs on [station, currentTrackUri] and centers the current row
	// when there is one: on arrival, and again each time the radio moves on
	// (aria.fm-i24e.19.25). Between changes the list is left where the
	// listener put it. scrollRowToCenter with its default behavior is
	// there at once, where the album page's is smooth, and the list finds
	// the row whether or not it is built (row 0 is the header).
	if view != nil && cur != "" && (view != st.aimedView || cur != st.aimedURI) {
		st.aimedView, st.aimedURI = view, cur
		if i := lastRowOf(tracks, cur); i >= 0 {
			st.list.ScrollTo(1+i, ui.Center)
		}
	}
	// Play the station in the exact order shown, not a fresh StartRadio
	// resolve, which would play a differently-ordered batch than the list.
	uris := make([]string, 0, len(tracks))
	for i := range tracks {
		uris = append(uris, tracks[i].URI)
	}

	// The page is one windowed list: the header, a row for each track, and
	// what closes it (component_tracklist.go, aria.fm-i24e.19.9).
	head := func() {
		ui.Row(c.Key("header")).Gap(24).Margin(0, 0, 32-listGap, 0).Children(func() {
			ui.Box(c).Size(192, 192).Shrink(0).Radius(rounded).Clip().Background(k.Secondary).
				Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				if bmp := s.art.sized(cover, 192); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				} else {
					ui.Icon(c, thinIcon("radio", 1.25)).FontSize(48).TextColor(theme.WithAlpha(k.MutedForeground, 0.4))
				}
			})
			// Hero text: the same rule as the album and artist headers
			// (aria.fm-jwpx) — foreground alpha over the artwork.
			ui.Column(c).Grow(1).MinWidth(0).Gap(8).Justify(ui.End).Children(func() {
				text10.on(ui.Text(c, "RADIO")).LetterSpacing(0.1 * text10.px).TextColor(theme.WithAlpha(k.Foreground, 0.55))
				text4XL.on(ui.Text(c, name)).FontWeight(300).LineHeight(1.25).SingleLine().MinWidth(0)
				textSM.on(ui.Text(c, "An endless mix of similar tracks.")).TextColor(theme.WithAlpha(k.Foreground, 0.75))
				ui.Row(c).Margin(12, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					b := ui.ButtonBase(c.Key("play-station")).PaddingX(16).PaddingY(8).Radius(roundFull).
						Label("Play").Disabled(loading)
					bg := k.Primary
					if b.Hovered() {
						bg = theme.WithAlpha(k.Primary, 0.9)
					}
					if b.Clicked() {
						s.playStation(seed, uris)
					}
					b.Background(bg).Opacity(dim(loading, 0.5)).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, solidIcon("play")).FontSize(14).TextColor(k.PrimaryFg)
							textSM.on(ui.Text(c, "Play")).TextColor(k.PrimaryFg)
						})
					})
				})
			})
		})
	}
	var tail func()
	switch {
	case len(tracks) == 0 && loading:
		tail = func() { s.skeletonList(c, 10) }
	case len(tracks) == 0:
		tail = func() {
			textSM.on(ui.Text(c, "No tracks for this station.")).
				TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).Margin(12, 0, 12, 0)
		}
	}
	s.headedList(c, &st.list, len(tracks),
		func(i int) string { return tracks[i].URI },
		head,
		func(i int) {
			t := &tracks[i]
			isCur := cur == t.URI
			s.trackRow(c, "row", t, trackRowOpts{
				wrapTitle: true,
				current:   isCur,
				playing:   isCur && s.st.playing,
				pending:   s.pendingPlayURI == t.URI,
				// Play from the clicked track WITHIN the station, which
				// keeps the radio context and its endless continuation;
				// generic Play would clear it.
				onPlay:       func(uri string) { s.playStationFrom(seed, uris, uri) },
				onAddToQueue: s.addToQueue,
			}, w)
		}, tail).TrackScroll(&st.scroll).Grow(1).MinHeight(0).Padding(24, 24+scrollGutter, 24, 24).Gap(listGap)
}

// lastRowOf is the row currentRowRef ends up on: every current row sets
// the ref as it renders, so with the same track twice in a snapshot the
// last one holds it. -1 when the track isn't in the list.
func lastRowOf(tracks []types.Track, uri string) int {
	if uri == "" {
		return -1
	}
	for i := len(tracks) - 1; i >= 0; i-- {
		if tracks[i].URI == uri {
			return i
		}
	}
	return -1
}

// playStation is StationPage's startRadio: the station in the order shown.
func (s *Shell) playStation(seed string, uris []string) {
	b := s.b
	background(func() {
		err := b.PlayStation(seed, uris)
		s.update(func() {
			if err != nil {
				s.toast(formatError(err, "Could not start radio"), toastError, "")
			} else {
				s.toast("Starting radio…", toastInfo, "spinner")
			}
		})
	})
}

// playStationFrom is StationPage's playFrom: the station from the clicked
// track on, so the radio context survives the click. Nothing is marked
// pending, as the TSX marks nothing: the station restarts rather than one
// track starting.
func (s *Shell) playStationFrom(seed string, uris []string, uri string) {
	ordered := uris
	for i, u := range uris {
		if u == uri {
			ordered = uris[i:]
			break
		}
	}
	s.do("play-station", "Could not play track", func() error { return s.b.PlayStation(seed, ordered) })
}
