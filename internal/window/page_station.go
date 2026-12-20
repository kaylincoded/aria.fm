package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("station", (*Shell).stationPage) }

// stationState is what StationPage keeps across its remakes: where the
// list is scrolled, and what its centering effect last ran for.
type stationState struct {
	// scroll is the page's place among its rows, which outlives the list.
	scroll *ui.ScrollState
	// aimedView and aimedURI are the effect's dependencies as it last saw
	// them, [station, currentTrackUri].
	aimedView *types.StationView
	aimedURI  string
}

// stationData is what the station page shows as of a revision.
type stationData struct {
	view          *types.StationView
	done, loading bool
	err           error
	tracks        []types.Track
	name, cover   string
}

// stationPage is StationPage.tsx: the "Go to radio" browse view, a
// point-in-time snapshot of a radio station. Both the header Play button
// and a row click start the station in the order shown. The station is
// dynamic, so this list is a preview, not a playlist.
func (s *Shell) stationPage(r route) {
	st := pageState(s, r, func() *stationState { return &stationState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	seed := r.id
	key := "station:" + seed
	// What the page shows, read once a revision (aria.fm-gt8g).
	dm := ui.NewMemoFunc(bind(s, func() *stationData {
		defer s.asking(r.slot())()
		d := &stationData{name: "Radio"}
		d.view, d.done, d.err = load(s, key, func(b Backend) (*types.StationView, error) { return b.GetStation(seed) })
		d.loading = !d.done
		if d.loading {
			d.name = "Loading…"
		}
		if v := d.view; v != nil {
			d.tracks, d.cover = v.Tracks, v.ImageURL
			if v.Name != "" {
				d.name = v.Name
			}
		}
		return d
	}), func(a, b *stationData) bool { return false })
	data := dm.Get
	ui.DynamicOn(func() bool { d := data(); return d.done && d.err != nil }, func(failed bool) {
		if failed {
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(32, scrollGutter, 32, 0)).Children(func() {
				// Try again runs the fetch for the same seed again, as
				// reloadKey does. The station that lands is a new one, which
				// the centering reads.
				s.pageFault(dm.Peek().err, s.act(func() { s.forget(key) }))
			})
			return
		}
		s.stationBody(st, seed, dm)
	})
}

// stationHead is the station header's ver.
type stationHead struct {
	name, cover string
	loading     bool
}

// stationBody is the station page's one windowed list: the header, a row
// for each track, and what closes it (component_tracklist.go,
// aria.fm-i24e.19.9).
func (s *Shell) stationBody(st *stationState, seed string, dm *ui.Memo[*stationData]) {
	k := &s.k
	data := dm.Get
	// Play the station in the exact order shown, not a fresh StartRadio
	// resolve, which would play a differently-ordered batch than the list.
	uris := func() []string {
		tracks := dm.Peek().tracks
		out := make([]string, 0, len(tracks))
		for i := range tracks {
			out = append(out, tracks[i].URI)
		}
		return out
	}
	rows := bind(s, func() []detailRow {
		d := data()
		out := make([]detailRow, 0, len(d.tracks)+2)
		out = append(out, detailRow{key: "head", i: -1, ver: stationHead{name: d.name, cover: d.cover, loading: d.loading}})
		for i := range d.tracks {
			t := &d.tracks[i]
			out = append(out, detailRow{key: t.URI + "#" + itoa(i), i: i, ver: s.trackVer(t, "")})
		}
		switch {
		case len(d.tracks) == 0 && d.loading:
			out = append(out, detailRow{key: "tail", i: -1, ver: "skeleton"})
		case len(d.tracks) == 0:
			out = append(out, detailRow{key: "tail", i: -1, ver: "empty"})
		}
		return out
	})
	list := s.detailList(st.scroll, stationListLabel, rows, func(row detailRow, at rowAt) {
		d := dm.Peek()
		switch {
		case row.key == "head":
			s.stationHeader(d.name, d.cover, d.loading, func() { s.playStation(seed, uris()) })
		case row.i >= 0:
			t := &d.tracks[row.i]
			v := row.ver.(detailTrack)
			s.trackRow("row", t, at.track(t, trackRowOpts{
				wrapTitle: true,
				current:   fixed(v.current),
				playing:   fixed(v.playing),
				pending:   fixed(v.pending),
				// Play from the clicked track WITHIN the station, which
				// keeps the radio context and its endless continuation;
				// generic Play would clear it.
				onPlay:       func(uri string) { s.playStationFrom(seed, uris(), uri) },
				onAddToQueue: s.addToQueue,
			}))
		case row.ver == "skeleton":
			s.skeletonList(10)
		default:
			textSM.on(ui.Text("No tracks for this station.")).
				Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.Margin(12, 0, 12, 0))
		}
	})
	list.Style(style.Grow(1), style.MinHeight(0), style.Padding(24, 24+scrollGutter, 24, 24), style.Gap(listGap))
	// The backend serves a cached snapshot, so the current track sits
	// wherever it fell in the list (or is absent past row 100). The TSX's
	// effect runs on [station, currentTrackUri] and centers the current row
	// when there is one: on arrival, and again each time the radio moves on
	// (aria.fm-i24e.19.25). Between changes the list is left where the
	// listener put it. scrollRowToCenter with its default behavior is
	// there at once, where the album page's is smooth, and the list finds
	// the row whether or not it is built (row 0 is the header).
	type aim struct {
		view *types.StationView
		uri  string
	}
	ui.Watch(bind(s, func() aim {
		a := aim{view: data().view}
		if s.st.track != nil {
			a.uri = s.st.track.URI
		}
		return a
	}), func(a, _ aim) {
		if a.view == nil || a.uri == "" || (a.view == st.aimedView && a.uri == st.aimedURI) {
			return
		}
		st.aimedView, st.aimedURI = a.view, a.uri
		if i := lastRowOf(a.view.Tracks, a.uri); i >= 0 {
			list.ScrollTo(1+i, style.Center)
		}
	})
}

// stationHeader is the station page's header: the cover, RADIO, the name
// and Play, made for the values as they stand; the list makes it again
// when they change.
func (s *Shell) stationHeader(name, cover string, loading bool, play func()) {
	k := &s.k
	ui.Row().Key("header").Style(style.Gap(24), style.Margin(0, 0, 32-listGap, 0)).Children(func() {
		ui.Box().Style(style.Width(192), style.Height(192), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			s.pageArt(cover, func() float32 { return 192 }, style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)), func() {
				ui.Icon(thinIcon("radio", 1.25)).Style(style.FontSize(48), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
			})
		})
		// Hero text: the same rule as the album and artist headers
		// (aria.fm-jwpx) — foreground alpha over the artwork.
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
			text10.on(ui.Text("RADIO")).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.55) })))
			text4XL.on(ui.Text(name)).Style(style.FontWeight(300), style.LineHeight(1.25), style.SingleLine(true), style.MinWidth(0))
			textSM.on(ui.Text("An endless mix of similar tracks.")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.75) })))
			ui.Row().Style(style.Margin(12, 0, 0, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				opacity := float32(1)
				if loading {
					opacity = 0.5
				}
				ui.ButtonBase().Key("play-station").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull),
					s.libFill(func() style.Color { return k.Primary }, func() style.Color { return theme.WithAlpha(k.Primary, 0.9) }),
					ui.LiveOpacity(opacity)).
					Label("Play").Disabled(loading).DimDisabled(false).
					OnClick(s.act(play)).
					Children(func() {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
							textSM.on(ui.Text("Play")).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
						})
					})
			})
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
