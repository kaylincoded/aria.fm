package main

import (
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPage("station", (*shell).stationPage) }

// stationState is what StationPage keeps between frames: where the list is
// scrolled, and what its centering effect last ran for.
type stationState struct {
	scroll ui.ScrollState
	// aimedView and aimedURI are the effect's dependencies as it last saw
	// them, [station, currentTrackUri]; center is the row still waiting to
	// be laid out so it can be centered, -1 with none.
	aimedView *types.StationView
	aimedURI  string
	center    int
}

// stationPage is StationPage.tsx: the "Go to radio" browse view, a
// point-in-time snapshot of a radio station. Both the header Play button
// and a row click start the station in the order shown. The station is
// dynamic, so this list is a preview, not a playlist.
func (s *shell) stationPage(c *ui.Context, r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *stationState { return &stationState{center: -1} })
	seed := r.id
	key := "station:" + seed
	view, done, err := load(s, key, func(b Backend) (*types.StationView, error) { return b.GetStation(seed) })
	loading := !done

	if done && err != nil {
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c.Key("station-error")).PaddingX(24).PaddingY(96).Gap(16).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Box(c).Size(64, 64).Radius(roundFull).Background(k.secondary).
					Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, thinIcon("radio", 1.25)).FontSize(28).TextColor(withAlpha(k.mutedForeground, 0.5))
				})
				ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Couldn't load this radio").FontSize(textSM).FontWeight(500).TextColor(k.foreground)
					ui.Text(c, formatError(err, "Could not load radio")).FontSize(textXS).
						TextColor(withAlpha(k.mutedForeground, 0.7)).TextAlign(ui.Center)
				})
				b := ui.ButtonBase(c.Key("retry")).PaddingX(16).PaddingY(8).Radius(roundFull).Label("Try again")
				bg := k.secondary
				if b.Hovered() {
					bg = withAlpha(k.secondary, 0.8)
				}
				// Re-run the fetch for the same seed, as reloadKey does. The
				// station that lands is a new one, which the centering reads.
				if b.Clicked() {
					s.forget(key)
				}
				b.Background(bg).Children(func() {
					ui.Text(c, "Try again").FontSize(textSM).TextColor(k.foreground)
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
	// listener put it.
	if view != nil && cur != "" && (view != st.aimedView || cur != st.aimedURI) {
		st.aimedView, st.aimedURI = view, cur
		st.center = lastRowOf(tracks, cur)
	}
	// Play the station in the exact order shown, not a fresh StartRadio
	// resolve, which would play a differently-ordered batch than the list.
	uris := make([]string, 0, len(tracks))
	for i := range tracks {
		uris = append(uris, tracks[i].URI)
	}

	front := s.nav.current().slot() == r.slot()
	scroll := ui.Scroll(c).TrackScroll(&st.scroll).Grow(1).MinHeight(0).PaddingX(24).PaddingY(24)
	scroll.Children(func() {
		ui.Row(c.Key("header")).Gap(24).Margin(0, 0, 32, 0).Children(func() {
			ui.Box(c).Size(192, 192).Shrink(0).Radius(rounded).Clip().Background(k.secondary).
				Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				if bmp := s.art.get(cover); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				} else {
					ui.Icon(c, thinIcon("radio", 1.25)).FontSize(48).TextColor(withAlpha(k.mutedForeground, 0.4))
				}
			})
			// Hero text: the same rule as the album and artist headers
			// (aria.fm-jwpx) — foreground alpha over the artwork.
			ui.Column(c).Grow(1).MinWidth(0).Gap(8).Justify(ui.End).Children(func() {
				ui.Text(c, "RADIO").FontSize(text10).LetterSpacing(0.1 * text10).TextColor(withAlpha(k.foreground, 0.55))
				ui.Text(c, name).FontSize(text4XL).FontWeight(300).LineHeight(1.25).SingleLine().MinWidth(0)
				ui.Text(c, "An endless mix of similar tracks.").FontSize(textSM).TextColor(withAlpha(k.foreground, 0.75))
				ui.Row(c).Margin(12, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					b := ui.ButtonBase(c.Key("play-station")).PaddingX(16).PaddingY(8).Radius(roundFull).
						Label("Play").Disabled(loading)
					bg := k.primary
					if b.Hovered() {
						bg = withAlpha(k.primary, 0.9)
					}
					if b.Clicked() {
						s.playStation(seed, uris)
					}
					b.Background(bg).Opacity(dim(loading, 0.5)).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, solidIcon("play")).FontSize(14).TextColor(k.primaryFg)
							ui.Text(c, "Play").FontSize(textSM).TextColor(k.primaryFg)
						})
					})
				})
			})
		})
		ui.Column(c.Key("tracks")).Gap(2).Children(func() {
			if len(tracks) == 0 && loading {
				s.skeletonRows(c, 10)
			}
			for i := range tracks {
				t := &tracks[i]
				isCur := cur == t.URI
				row := ui.Column(c.Key(i)).Children(func() {
					s.trackRow(c, "row", t, trackRowOpts{
						wrapTitle: true,
						current:   isCur,
						playing:   isCur && s.st.playing,
						pending:   s.pendingPlayURI == t.URI,
						// Play from the clicked track WITHIN the station,
						// which keeps the radio context and its endless
						// continuation; generic Play would clear it.
						onPlay:       func(uri string) { s.playStationFrom(seed, uris, uri) },
						onAddToQueue: s.addToQueue,
					}, w)
				})
				// scrollRowToCenter with its default behavior: at once, where
				// the album page's is smooth. A station under another page
				// waits until it is in front again: its rows have no box to
				// measure there, and asking for one would redraw the window
				// every frame until the listener came back.
				if st.center == i && front && s.centerRow(c, &st.scroll, scroll, row, false) {
					st.center = -1
				}
			}
			if !loading && len(tracks) == 0 {
				ui.Text(c, "No tracks for this station.").FontSize(textSM).
					TextColor(withAlpha(k.mutedForeground, 0.8)).Margin(12, 0, 12, 0)
			}
		})
	})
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
func (s *shell) playStation(seed string, uris []string) {
	b := s.b
	go func() {
		err := b.PlayStation(seed, uris)
		s.update(func() {
			if err != nil {
				s.toast(formatError(err, "Could not start radio"), toastError, "")
			} else {
				s.toast("Starting radio…", toastInfo, "spinner")
			}
		})
	}()
}

// playStationFrom is StationPage's playFrom: the station from the clicked
// track on, so the radio context survives the click. Nothing is marked
// pending, as the TSX marks nothing: the station restarts rather than one
// track starting.
func (s *shell) playStationFrom(seed string, uris []string, uri string) {
	ordered := uris
	for i, u := range uris {
		if u == uri {
			ordered = uris[i:]
			break
		}
	}
	s.do("play-station", "Could not play track", func() error { return s.b.PlayStation(seed, ordered) })
}
