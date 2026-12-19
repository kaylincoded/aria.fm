package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("station", (*Shell).stationPage) }

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
func (s *Shell) stationPage(r route, w float32) {
	k := &s.k
	st := pageState(s, r, func() *stationState { return &stationState{} })
	seed := r.id
	key := "station:" + seed
	view, done, err := load(s, key, func(b Backend) (*types.StationView, error) { return b.GetStation(seed) })
	loading := !done

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if done && err != nil {
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(32, scrollGutter, 32, 0)).Children(func() {
			// Try again runs the fetch for the same seed again, as
			// reloadKey does. The station that lands is a new one, which
			// the centering reads.
			s.pageFault(err, func() { s.forget(key) })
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
			st.list.ScrollTo(1+i, style.Center)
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
		ui.Row().Key("header").Style(style.Gap(24), style.Margin(0, 0, 32-listGap, 0)).Children(func() {
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(192), style.Height(192), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip), style.Background(k.Secondary), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				if bmp := s.art.sized(cover, 192); bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
				} else {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(thinIcon("radio", 1.25)).Style(style.FontSize(48), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
				}
			})
			// Hero text: the same rule as the album and artist headers
			// (aria.fm-jwpx) — foreground alpha over the artwork.
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text("RADIO")).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(theme.WithAlpha(k.Foreground, 0.55)))
				text4XL.on(ui.Text(name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.SingleLine(true), style.MinWidth(0))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("An endless mix of similar tracks.")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.75)))
				ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
					b := ui.ButtonBase().Key("play-station").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull)).
						Label("Play").Disabled(loading)
					bg := k.Primary
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						bg = theme.WithAlpha(k.Primary, 0.9)
					}
					b.OnClick(func() {
						s.playStation(seed, uris)
					})
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(bg).Style(ui.LiveOpacity(dim(loading, 0.5))).Children(func() {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(k.PrimaryFg))
							// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textSM.on(ui.Text("Play")).Style(style.TextColor(k.PrimaryFg))
						})
					})
				})
			})
		})
	}
	var tail func()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case len(tracks) == 0 && loading:
		tail = func() { s.skeletonList(10) }
	case len(tracks) == 0:
		tail = func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("No tracks for this station.")).
				Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.Margin(12, 0, 12, 0))
		}
	}
	s.headedList(&st.list, len(tracks),
		func(i int) string { return tracks[i].URI },
		head,
		func(i int) {
			t := &tracks[i]
			isCur := cur == t.URI
			s.trackRow("row", t, trackRowOpts{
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
		}, tail).TrackScroll(&st.scroll).Style(style.Grow(1), style.MinHeight(0), style.Padding(24, 24+scrollGutter, 24, 24), style.Gap(listGap))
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
