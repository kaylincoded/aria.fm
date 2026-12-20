package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("stats-artist", (*Shell).statsArtistPage) }

// An artist in Stats (aria.fm-zb1b). An artist card in Stats opened the
// catalog's artist page, whose "See in Stats" came back to Stats with
// Recents narrowed to the name: a round trip out of Stats for what Stats
// is for. A card now opens the artist as a page of Stats, built as a
// genre's is (page_stats_genres.go): over the name what the period's
// plays of it came to, and its place this year and its first play, which
// are of every play whatever the period; then its top tracks and albums
// as the Overview draws them, and a card of its last twelve months. The
// period and the order are the Overview's. "Go to artist" beside the play
// button opens the catalog's page, which the card's menu has too, and the
// catalog page's "See in Stats" opens this one. The route's id is the
// artist's ref, as the history keeps it. It is a detail page, so the bar
// above it has Back.

// navStatsArtist opens an artist's page in Stats; ref is the artist's.
func (s *Shell) navStatsArtist(ref string) {
	s.navigate(route{kind: "stats-artist", id: ref})
}

// openStatsArtistMenu is an artist card's menu in Stats: the way to the
// catalog's page, which the card no longer opens, over the artist's menu.
func (s *Shell) openStatsArtistMenu(at ui.Point, a *types.Artist) {
	ac := *a
	s.openMenu(at, func() []menuItem {
		return append([]menuItem{{label: "Go to artist", onSelect: func() { s.goToArtist(&ac) }}, menuSep()}, s.artistMenu(&ac)...)
	})
}

// goToArtist opens the catalog's page of a.
func (s *Shell) goToArtist(a *types.Artist) {
	s.hintArtist(a)
	s.navArtist(a.ID)
}

// statsArtistState is what an artist's page keeps while it is open.
type statsArtistState struct {
	// shown is the last answer that arrived, and stays up while another
	// period's is on its way.
	shown *history.ArtistPage
	// gen is the nav's move count the page last read the log at: a new
	// visit reads the log again.
	gen    int
	scroll *ui.ScrollState
}

// statsArtistSum is the line over an artist's name: its plays in the
// period and how long they lasted, then its place this year and when the
// first of all its plays was, which do not move with the period.
func statsArtistSum(p *history.ArtistPage, loc *time.Location) []string {
	period := "NO PLAYS"
	if p.Totals.Count > 0 {
		period = strings.ToUpper(plural(p.Totals.Count, "play") + " · " + statsListened(p.Totals.Ms))
	}
	var ever []string
	if p.Own.Rank > 0 && p.Own.Rank <= ownRankShown {
		ever = append(ever, "YOUR #"+itoa(p.Own.Rank)+" THIS YEAR")
	}
	if p.Own.FirstMs > 0 {
		ever = append(ever, "FIRST PLAYED "+strings.ToUpper(time.UnixMilli(p.Own.FirstMs).In(loc).Format("Jan 2006")))
	}
	if len(ever) == 0 {
		return []string{period}
	}
	return []string{period, strings.Join(ever, " · ")}
}

// statsArtistGo is the "Go to artist" button's words, and
// statsArtistGoWidth its width.
const statsArtistGo = "Go to artist"

func statsArtistGoWidth() float32 {
	return statsPlayWords(statsArtistGo) + 2*16
}

// statsArtistButtons is the room the header's two buttons take: Go to
// artist, and the play button.
func statsArtistButtons() float32 {
	return statsArtistGoWidth() + 8 + statsPlayWidth("Play top 00")
}

// statsArtistLink is the way to the catalog's page of the artist: bordered
// as the period's group is, its words bright and the ground washed under
// the pointer.
func (s *Shell) statsArtistLink(ref string) {
	k := &s.k
	id := refID(ref)
	b := ui.ButtonBase().Key("stats-artist-go").Group().Style(style.NoShrink(true), style.Width(statsArtistGoWidth()), style.Height(statsControl), style.Radius(roundFull), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), style.Justify(style.Center), style.Align(style.Center),
		s.statsHover(func(k *theme.Tokens) style.Attr {
			return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
		})).
		Label(statsArtistGo).Disabled(id == "").DimDisabled(false)
	b.OnClick(s.act(func() {
		if ar := s.statsArtistOf(id); ar != nil {
			s.goToArtist(ar)
			return
		}
		s.navArtist(id)
	}))
	b.Children(func() {
		text13.on(ui.Text(statsArtistGo)).Style(style.NoWrap(true), style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
			s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }))
	})
}

func (s *Shell) statsArtistPage(r route) {
	k := &s.k
	st := pageState(s, r, func() *statsArtistState { return &statsArtistState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	v := &s.statsView
	// A new visit reads the log again: plays have been recorded since.
	s.statsWatchMoves(r, func(m statsMoves) bool {
		if st.gen == m.gen {
			return false
		}
		st.gen = m.gen
		s.forgetUnder("stats:artist:")
		return true
	})
	ref, id := r.id, refID(r.id)
	// answer is the artist as last read, and the failure while none has
	// arrived. It reads the Shell, so it is called in a binding.
	answer := func() (*history.ArtistPage, error) {
		today := s.now
		cur, _, _, period := v.ranges(today)
		key := "stats:artist:" + ref + ":" + period + ":" + itoa(int(v.by)) + ":" + today.Format(time.DateOnly)
		q := history.ArtistQuery{
			ArtistRef: ref, Range: cur, By: v.by, Tracks: statsTopTracks, Albums: statsCards,
			Now: today, Loc: today.Location(),
		}
		p, done, err := load(s, key, func(b Backend) (*history.ArtistPage, error) { return b.StatsArtist(q) })
		if done && err == nil && p != nil {
			st.shown = p
		}
		if st.shown == nil && done {
			return nil, err
		}
		return st.shown, nil
	}
	// The name is the history's; until it is read, the catalog's, which
	// the card that opened the page has read for its picture.
	name := bind(s, func() string {
		if p, _ := answer(); p != nil && p.Name != "" {
			return p.Name
		}
		if ar := s.statsArtistOf(id); ar != nil {
			return ar.Name
		}
		return ""
	})
	sum := func() []string {
		if p, _ := answer(); p != nil {
			return statsArtistSum(p, s.now.Location())
		}
		return nil
	}
	head := ui.NewMemo(bind(s, func() statsGenreHead {
		n := name()
		size, beside := statsGenreNameFit(s.statsInner(), statsArtistButtons()+24, func(size textSize) float32 {
			return statsMeasure(n, size.px, 300) + 2
		})
		return statsGenreHead{size, beside}
	}))
	title := func(h statsGenreHead, sm bool) {
		col := ui.Column().Key("stats-artist-name").Style(style.MinWidth(0), style.Gap(10))
		if h.beside {
			col.Style(style.Grow(1), style.Basis(0))
		}
		// Under the narrowest breakpoint the line over the name is two,
		// as a genre's is: its room is there before the artist is read.
		lines := 1
		if !sm {
			lines = 2
		}
		col.Children(func() {
			ui.Column().Key("stats-artist-sum").Style(style.Gap(4)).Children(func() {
				for i := range lines {
					words := s.text(func() string {
						sum := sum()
						switch {
						case lines == 1:
							return strings.Join(sum, " · ")
						case i < len(sum):
							return sum[i]
						}
						return ""
					})
					text10.on(ui.Text(words).Key(i)).Style(style.Height(12), style.Font(fontMono), style.FontFeatures("tnum"), style.LetterSpacing(0.1*text10.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.NoWrap(true))
				}
			})
			h.size.on(ui.Text(name).Key("stats-artist-title")).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
		})
	}
	buttons := func() {
		ui.Row().Key("stats-artist-buttons").Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			s.statsArtistLink(ref)
			s.statsPlayButton(bind(s, func() []history.TopItem {
				if p, _ := answer(); p != nil {
					return p.Tracks
				}
				return nil
			}))
		})
	}
	type layout struct {
		head statsGenreHead
		sm   bool
	}
	at := bind(s, func() layout { return layout{head.Get(), s.winW >= bpSM} })
	type phase struct {
		p     *history.ArtistPage
		err   string
		by    history.Order
		quiet string
	}
	shown := bind(s, func() phase {
		p, err := answer()
		switch {
		case p != nil:
			return phase{p: p, by: v.by, quiet: v.quiet(s.now)}
		case err != nil:
			return phase{err: formatError(err, "Could not read the history")}
		}
		return phase{}
	})

	ui.Column().Key("stats-artist-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as a genre's is not.
		ui.Column().Key("stats-artist-header").Style(style.NoShrink(true), style.Padding(s.statsPad(24, 16)), style.Gap(20), style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			ui.DynamicOn(at, func(l layout) {
				if l.head.beside {
					ui.Row().Key("stats-artist-head").Style(style.Gap(24), style.Align(style.End)).Children(func() {
						title(l.head, l.sm)
						buttons()
					})
				} else {
					title(l.head, l.sm)
				}
				ui.Row().Key("stats-artist-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					s.statsChoices(v)
					if !l.head.beside {
						ui.Spacer()
						buttons()
					}
				})
			})
		})
		view := ui.ScrollView().Key("stats-artist-scroll").TrackScroll(st.scroll)
		s.holdAnchor(view, st.scroll)
		view.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48))).Children(func() {
			ui.Column().Key("stats-artist").Style(style.Gap(40)).Children(func() {
				ui.DynamicOn(shown, func(p phase) {
					switch {
					case p.p == nil && p.err != "":
						s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
							"Couldn't read your listening history", p.err, nil)
					case p.p == nil:
						s.skeletonRows(8)
					default:
						s.statsArtistBody(p.p, p.by, p.quiet)
					}
				})
			})
		})
	})
}

// statsArtistBody is an artist's page under its header: its tracks, its
// albums, and its last twelve months. quiet names the period, for an
// artist with nothing played in it.
func (s *Shell) statsArtistBody(p *history.ArtistPage, by history.Order, quiet string) {
	today := ui.Untrack(func() time.Time { return s.now })
	switch {
	case p.Totals.Count == 0 && quiet == "":
		// Of all time there is no longer period to point to.
		s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40, "Nothing played yet.", "", nil)
	case p.Totals.Count == 0:
		s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
			"Nothing played "+quiet+".", "A longer period has more.", nil)
	}
	cols := ui.NewMemo(bind(s, s.statsColumns))
	// The rankings are no longer than what is shown of them: no "Show
	// all".
	if n := min(len(p.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, 0, func() int { return n }, func() {
			s.statsTracks(p.Tracks, n, by)
		})
	}
	if n := len(p.Albums); n > 0 {
		s.statsSection(history.KindAlbums, "Top albums", "", 16, 0, func() int { return min(n, cols.Get()) }, func() {
			s.statsCardRow("stats-albums", cols.Get, n, func(i int) { s.statsAlbumCard(&p.Albums[i], i+1, by) })
		})
	}
	s.statsMonths(p.Months, "this artist", today)
}
