package window

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// Podcasts and episodes where they stand among the rest: the
// way to their pages, their menus, hearts, cards and rows, and playing an
// episode from where the listener left it (aria.fm-4ppe).

// The whole-library lists of the three.
const (
	savedShowsKey    = "user:shows"
	savedEpisodesKey = "user:episodes"
	// underWayKey is the episodes the listener started and has not finished.
	underWayKey = "episodes:underway"
)

// subscribersOnly is what a press on an episode behind a podcast's paywall
// says.
const subscribersOnly = "Only for this podcast's subscribers."

const (
	showHintCap    = 100
	episodeHintCap = 100
)

func (s *Shell) hintShow(p *types.Show) {
	h := s.hints()
	cp := *p
	h.shows[p.ID] = &cp
	h.trim("show", p.ID, showHintCap, func(id string) { delete(h.shows, id) })
}

func (s *Shell) hintEpisode(e *types.Episode) {
	h := s.hints()
	cp := *e
	h.episodes[e.ID] = &cp
	h.trim("episode", e.ID, episodeHintCap, func(id string) { delete(h.episodes, id) })
}

// openShow and openEpisode go to a page with what is known
// of it, which its header is drawn from while it is fetched.
func (s *Shell) openShow(p *types.Show) {
	s.hintShow(p)
	s.navigate(route{kind: "show", id: p.ID})
}

func (s *Shell) openEpisode(e *types.Episode) {
	s.hintEpisode(e)
	s.navigate(route{kind: "episode", id: e.ID})
}

// showOf is the podcast an episode carried as a track belongs to: it stands
// in the album's place and in the artist's.
func showOf(t *types.Track) *types.Show {
	return &types.Show{ID: t.Album.ID, Name: t.Album.Name, URI: t.Album.URI, Images: t.Album.Images}
}

// openTrack is a track's title: its album, on the track. An episode's is the
// episode.
func (s *Shell) openTrack(t *types.Track) {
	if t.IsEpisode() {
		e := types.EpisodeOf(t)
		s.openEpisode(&e)
		return
	}
	s.hintAlbum(&t.Album)
	s.hintFocusTrack(t.Album.ID, t.URI)
	s.navAlbum(t.Album.ID)
}

// openTrackAlbum is a track's album, or an episode's podcast.
func (s *Shell) openTrackAlbum(t *types.Track) {
	if t.IsEpisode() {
		if t.Album.ID != "" {
			s.openShow(showOf(t))
		}
		return
	}
	if t.Album.ID != "" {
		s.hintAlbum(&t.Album)
	}
	s.navAlbum(t.Album.ID)
}

// warmTrackAlbum warms what openTrackAlbum opens, and warmTrack what
// openTrack does.
func (s *Shell) warmTrackAlbum(t *types.Track) {
	if t.IsEpisode() {
		s.warmShow(t.Album.ID)
		return
	}
	s.warmAlbum(t.Album.ID)
}

func (s *Shell) warmTrack(t *types.Track) {
	if t.IsEpisode() {
		defer s.asking("warm")()
		_, _, _ = load(s, "episode:"+t.ID, func(b Backend) (*types.Episode, error) { return b.GetEpisode(t.ID) })
		return
	}
	s.warmAlbum(t.Album.ID)
}

func (s *Shell) warmShow(id string) {
	if id == "" {
		return
	}
	defer s.asking("warm")()
	p, _, _ := load(s, "show:"+id, func(b Backend) (*types.Show, error) { return b.GetShow(id) })
	if p != nil {
		s.warmHero(artURL(p.Images, "large"))
	}
}

// openArtist is a click on an artist's name, which for an episode is its
// podcast's.
func (s *Shell) openArtist(a *types.Artist) {
	if id, ok := strings.CutPrefix(a.URI, types.ShowURI); ok {
		s.openShow(&types.Show{ID: id, Name: a.Name, URI: a.URI})
		return
	}
	s.hintArtist(a)
	s.navArtist(a.ID)
}

// ---- where the listener is ----

// episodeAt is how far the listener is in an episode.
type episodeAt struct {
	ms     int
	played bool
}

// episodeOver is how near its end an episode counts as played, as the
// backend has it.
const episodeOver = 30_000

// heard is the places taken in this window, by episode: an episode's row was
// read before it was played, and says where the listener got to all the
// same.
func (s *Shell) heard() map[string]episodeAt {
	return *featureState(s, "episodes-heard", func() *map[string]episodeAt { return &map[string]episodeAt{} })
}

// heardHere is the episodes heard in this window, the last one first. The
// list of those under way is read once, and an episode started since stays
// in it when something else plays (aria.fm-4ppe.6).
func (s *Shell) heardHere() *[]types.Episode {
	return featureState(s, "episodes-heard-here", func() *[]types.Episode { return &[]types.Episode{} })
}

// clearedSlack is how far from where an episode's progress was cleared still
// counts as there, as the backend has it.
const clearedSlack = 3000

// cleared is where the listener was in the episodes whose progress they
// cleared, until they play them again (aria.fm-4ppe): a player paused there
// is not the episode being heard.
func (s *Shell) cleared() map[string]int {
	return *featureState(s, "episodes-cleared", func() *map[string]int { return &map[string]int{} })
}

// clearProgress forgets how far the listener got in e.
func (s *Shell) clearProgress(e *types.Episode) {
	const failMsg = "Could not clear your progress"
	id, at := e.ID, s.placeOf(e)
	was, had := s.heard()[id]
	s.heard()[id], s.cleared()[id] = episodeAt{}, at.ms
	// Played since: there is nothing to put back.
	putBack := func() bool {
		if _, still := s.cleared()[id]; !still {
			return false
		}
		delete(s.cleared(), id)
		if s.heard()[id] = was; !had {
			delete(s.heard(), id)
		}
		return true
	}
	background(func() {
		err := s.b.ClearEpisodeProgress(id, at.ms)
		s.update(func() {
			if err != nil {
				logQuiet("clear-progress", err)
				putBack()
				s.toast(failMsg, toastError, "")
				return
			}
			s.toastAction("Cleared your progress in "+quoted(e.Name)+".", toastInfo, "", "Undo", func() {
				if putBack() {
					s.do("restore-progress", "Could not put your progress back", func() error { return s.b.RestoreEpisodeProgress(id) })
				}
			})
		})
	})
}

// noteHeard takes the place of the episode playing. housekeep runs it after
// every write, so it writes fields and never touches.
func (s *Shell) noteHeard() {
	t := s.st.track
	if t == nil || !t.IsEpisode() || s.st.loading != "" {
		return
	}
	// A player that just took the episode says 0 until it has sought.
	ms := s.st.positionMs(s.now)
	if ms < 1000 {
		return
	}
	if at, ok := s.cleared()[t.ID]; ok {
		if d := ms - at; d > -clearedSlack && d < clearedSlack {
			return
		}
		delete(s.cleared(), t.ID)
	}
	s.heard()[t.ID] = placeAt(ms, t.DurationMs)
	if here := s.heardHere(); len(*here) == 0 || (*here)[0].ID != t.ID {
		rest := slices.DeleteFunc(slices.Clone(*here), func(e types.Episode) bool { return e.ID == t.ID })
		*here = append([]types.Episode{types.EpisodeOf(t)}, rest...)
	}
}

func placeAt(ms, dur int) episodeAt {
	if dur > 0 && dur-ms <= episodeOver {
		return episodeAt{played: true}
	}
	return episodeAt{ms: ms}
}

// placeOf is how far the listener is in e: read in a binding.
func (s *Shell) placeOf(e *types.Episode) episodeAt {
	if at, ok := s.heard()[e.ID]; ok {
		return at
	}
	return episodeAt{ms: e.PositionMs(), played: e.Played()}
}

// left is what is left of an episode dur long, in words.
func (at episodeAt) left(dur int) string { return fmtSpan(dur-at.ms) + " left" }

// frac is how much of an episode dur long is behind the listener.
func (at episodeAt) frac(dur int) float32 {
	return float32(min(1, seekFrac(float64(at.ms), float64(dur))))
}

// episodesUnderWay is the episodes started and not finished, the last heard
// first, with what has been heard since they were read.
func (s *Shell) episodesUnderWay() ([]types.Episode, bool) {
	all, done, _ := load(s, underWayKey, func(b Backend) ([]types.Episode, error) { return b.EpisodesInProgress() })
	here := *s.heardHere()
	out := make([]types.Episode, 0, len(here)+len(all))
	seen := map[string]bool{}
	for _, es := range [][]types.Episode{here, all} {
		for i := range es {
			if at := s.placeOf(&es[i]); seen[es[i].ID] || at.played || at.ms == 0 {
				continue
			}
			seen[es[i].ID] = true
			out = append(out, es[i])
		}
	}
	return out, done
}

// ---- playing ----

// episodeBlocked is why e will not play, playable when it will.
func (s *Shell) episodeBlocked(e *types.Episode) string {
	t := e.Track()
	return s.blocked(&t)
}

// playEpisode plays e from where the listener left it, or stops it when it
// is the one playing. It plays in its podcast, so the next one follows.
func (s *Shell) playEpisode(e *types.Episode) {
	// Paused where its progress was cleared, it starts over.
	_, cleared := s.cleared()[e.ID]
	if s.playingURI() == e.URI && !cleared {
		s.togglePlay()
		return
	}
	at := s.placeOf(e)
	if at.played {
		at.ms = 0
	}
	s.playEpisodeAt(e, at.ms)
}

// playEpisodeAt plays e from ms.
func (s *Shell) playEpisodeAt(e *types.Episode, ms int) {
	if why := s.episodeBlocked(e); why != playable {
		s.sayBlocked(e.Name, why)
		return
	}
	t := e.Track()
	s.askedTrack = &t
	// Not heard from here on until the player says so: a place noted before
	// would hold the row at its end.
	if _, cleared := s.cleared()[e.ID]; ms == 0 && !cleared {
		delete(s.heard(), e.ID)
	}
	req := types.PlayRequest{URIs: []string{e.URI}, PositionMs: ms}
	if e.Show != nil && e.Show.ID != "" {
		req = types.PlayRequest{ContextURI: types.ShowURI + e.Show.ID, OffsetURI: e.URI, PositionMs: ms}
	}
	s.playURI(e.URI, func() error { return s.b.Play(req) })
}

// queueEpisode is an episode's Add to queue. A subscribers' one is refused
// here: the service takes it, and the player then stops at it.
func (s *Shell) queueEpisode(e *types.Episode) {
	if why := s.episodeBlocked(e); why != playable {
		s.sayBlocked(e.Name, why)
		return
	}
	s.menuAddToQueue(e.URI)
}

// ---- menus ----

func (s *Shell) openEpisodeMenu(at ui.Point, e *types.Episode) {
	ec := *e
	s.openMenu(at, func() []menuItem { return s.episodeMenu(&ec) })
}

func (s *Shell) openShowMenu(at ui.Point, p *types.Show) {
	pc := *p
	s.openMenu(at, func() []menuItem { return s.showMenu(&pc, nil) })
}

// openOutItem opens a thing's page on Spotify.
func openOutItem(link string) menuItem {
	return menuItem{label: "Open in Spotify", trailing: "external", onSelect: func() { openLink(link) }}
}

func (s *Shell) episodeMenu(e *types.Episode) []menuItem {
	defer s.asking("menu")()
	saved, known := s.isSaved(libEpisode, e.ID)
	label := "Save episode"
	if saved {
		label = "Remove from your episodes"
	}
	closed := s.episodeBlocked(e) != playable
	items := []menuItem{
		{label: label, check: saved, onSelect: func() { s.saveOrRemove(libEpisode, e.ID, e.Name) }},
		s.addToPlaylistItem(e.URI),
		{label: "Add to queue", disabled: closed, onSelect: func() { s.queueEpisode(e) }},
	}
	if at := s.placeOf(e); e.ID != "" && at.ms > 0 && !at.played {
		// One playing is getting further as it is cleared.
		items = append(items, menuItem{label: "Clear progress", disabled: s.st.playing && s.playingURI() == e.URI, onSelect: func() { s.clearProgress(e) }})
	}
	if p := e.Show; p != nil && p.ID != "" {
		items = append(items, menuSep(), menuItem{label: "Go to podcast", onSelect: func() { s.openShow(p) }})
	}
	if e.ID != "" {
		items = append(items, menuSep(), s.copyLinkItem("Copy link to episode", episodeURL(e.ID)), openOutItem(episodeURL(e.ID)))
	}
	if !known {
		s.menuEnsure(libEpisode, e.ID)
	}
	return items
}

// showMenu is a podcast's. refresh is offered on its own page alone.
func (s *Shell) showMenu(p *types.Show, refresh func()) []menuItem {
	defer s.asking("menu")()
	followed, known := s.isSaved(libShow, p.ID)
	label := "Follow"
	if followed {
		label = "Unfollow"
	}
	items := []menuItem{{label: label, check: followed, onSelect: func() { s.saveOrRemove(libShow, p.ID, p.Name) }}}
	if refresh != nil {
		items = append(items, menuItem{label: "Refresh", onSelect: refresh})
	}
	if p.ID != "" {
		items = append(items, menuSep(), s.copyLinkItem("Copy link to podcast", showURL(p.ID)), openOutItem(showURL(p.ID)))
	}
	if !known {
		s.menuEnsure(libShow, p.ID)
	}
	return items
}

// ---- cards ----

// showLine is a podcast's second line on a card: who makes it, where the
// service says.
func showLine(p *types.Show) string {
	if p.Publisher != "" {
		return p.Publisher
	}
	return "Podcast"
}

// showCard is a podcast's card. line is its second line, read in a binding.
func (s *Shell) showCard(p *types.Show, q string, line func() string) {
	s.podcastCard("show-"+p.ID, p.Name, artURL(p.Images, "large"), "podcast", q, line,
		func() { s.openShow(p) }, func(at ui.Point) { s.openShowMenu(at, p) })
}

// podcastCard is playlistCard's shape for a podcast: the cover, which zooms
// under the pointer, the title and one line.
func (s *Shell) podcastCard(key, name, cover, glyph, q string, line func() string, open func(), menu func(at ui.Point)) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(style.Justify(style.Start)).Label(name).Group()
	s.anchorable(key, b)
	b.OnClick(s.act(open))
	s.onRightClick(b, menu)
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Box().Key("art").Children(func() {
				s.cardCover(cover, name, rounded, true, func() {
					ui.Icon(thinIcon(glyph, 1.25)).Style(style.FontSize(28), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
				})
			})
			ui.DynamicOn(bind(s, func() style.Color { return k.Foreground }), func(ink style.Color) {
				textSM.on(emph(name, q, ink, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Margin(8, 0, 0, 0))
			})
			textXS.on(ui.Text(s.text(line))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// ---- the episode's row ----

// episodeRowOpts is what a row shows past the episode.
type episodeRowOpts struct {
	// podcast puts the podcast's name under the title, as a link to it;
	// without it line stands there, plain.
	podcast bool
	line    string
	// lite is the row beside a card or in a short list: a smaller cover,
	// and no date.
	lite bool
	// q is a filter's match, emphasized.
	q string
}

// episodeRowState is what an episode's row says of the player and of the
// listener's place.
type episodeRowState struct {
	current, playing, pending bool
	why                       string
	played                    bool
	// left is the words for what is left, "" for one not started; frac how
	// far the bar beside them is.
	left string
	frac float32
}

func (s *Shell) episodeRowState(e *types.Episode) episodeRowState {
	cur := s.playingURI() == e.URI
	st := episodeRowState{current: cur, playing: cur && s.st.playing, pending: s.pendingPlayURI == e.URI, why: s.episodeBlocked(e)}
	at := s.placeOf(e)
	st.played = at.played
	if !at.played && at.ms > 0 && e.DurationMs > 0 {
		// To a step of the bar's 64 DIPs: the row is made anew as this
		// changes, and a playing episode moves every second.
		st.left, st.frac = at.left(e.DurationMs), float32(int(at.frac(e.DurationMs)*64))/64
	}
	return st
}

// The widths of an episode row's cells, and the row's width below which the
// date and the state go under the title.
const (
	episodeDateW  = 84
	episodeStateW = 104
	episodeFold   = 560
	episodeBarW   = 64
)

// episodeRow is one episode: the cover, which plays it, the title over the
// line, the day it came out, the heart, and how long it is or how far the
// listener got. The rest of the row opens the episode's page. One for
// subscribers alone is dimmed, with a lock where its time would stand.
func (s *Shell) episodeRow(key string, e *types.Episode, o episodeRowOpts) {
	k := &s.k
	label := e.Name
	if e.Explicit {
		label += ", explicit"
	}
	row := ui.ButtonBase().Key(key).Group().Label(label)
	s.anchorable("episode:"+key, row)
	st := bind(s, func() episodeRowState { return s.episodeRowState(e) })
	padX, padY, cover, gap := float32(12), float32(8), float32(48), float32(14)
	if o.lite {
		padX, padY, cover, gap = 8, 6, 40, 12
	}
	row.Style(style.Padding(padY, padX, padY, padX), style.Radius(rounded), style.Cursor(style.CursorPointer), style.Width(style.Fill),
		s.themed(func() style.Attr {
			if s.playingURI() == e.URI {
				return style.Of(style.Background(theme.WithAlpha(k.Primary, 0.10)), style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.15))))
			}
			return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
		}))
	menu := func(at ui.Point) { s.openEpisodeMenu(at, e) }
	row.OnClick(s.act(func() { s.openEpisode(e) }))
	s.onRightClick(row, menu)
	muted := s.color(func() style.Color { return k.MutedForeground })
	fold := func() bool {
		w := row.Size().Get().Width
		return !o.lite && w > 0 && w < episodeFold
	}
	row.Children(func() {
		ui.DynamicOn(ui.NewMemoFunc(fold, func(a, b bool) bool { return a == b }).Get, func(fold bool) {
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(gap), style.Align(style.Center)).Children(func() {
				ui.Show(func() bool { return st().current }, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Left(-padX), style.Top(6-padY), style.Bottom(6-padY), style.Width(2), style.Radius(roundFull),
						style.Background(s.color(func() style.Color { return k.Primary })), style.Shadow(playingBoxShadow))
				})
				s.episodeCover(e, cover, st, menu)
				ui.Column().Key("text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					ui.Row().Key("title-line").Style(style.MinWidth(0), style.Align(style.Center), style.Gap(explicitGap)).Children(func() {
						ink := s.color(func() style.Color {
							v := st()
							if !v.current && (v.played || v.why != playable) {
								return k.MutedForeground
							}
							return k.Foreground
						})
						ui.DynamicOn(ink, func(c style.Color) {
							textSM.on(emph(e.Name, o.q, c, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Shrink(1),
								style.When(func() bool { return st().current }, style.Of(style.FontWeight(700), playingShadow)))
						})
						if e.Explicit {
							s.explicitTag()
						}
					})
					switch {
					case o.podcast && e.Show != nil && e.Show.Name != "":
						s.artistLinks("podcast", []types.Artist{{Name: e.Show.Name, URI: types.ShowURI + e.Show.ID}}, muted, o.q, false, func(at ui.Point, _ *types.Artist) { s.openShowMenu(at, e.Show) })
					case o.line != "":
						textXS.on(ui.Text(o.line).Key("line")).Style(style.TextColor(muted), style.SingleLine(true), style.MinWidth(0))
					}
					if fold {
						ui.DynamicOn(st, func(v episodeRowState) {
							ui.Row().Key("under").Style(style.Gap(6), style.Align(style.Center), style.Margin(2, 0, 0, 0)).Children(func() {
								if d := s.episodeDate(e); d != "" {
									textXS.on(ui.Text(d+" ·")).Style(style.TextColor(muted), style.NoWrap(true), style.NoShrink(true))
								}
								s.episodeStateWords(e, v)
							})
							if v.left != "" {
								s.episodeBar(v.frac, 0)
							}
						})
					}
				})
				if !fold && !o.lite {
					textXS.on(ui.Text(s.text(func() string { return s.episodeDate(e) })).Key("date")).Style(style.Width(episodeDateW), style.NoShrink(true), style.TextColor(muted), style.TextAlign(style.End), style.FontFeatures("tnum"), style.NoWrap(true))
				}
				s.onRightClick(s.saveHeart("save", libEpisode, e.ID, 14, 6), menu)
				if !fold {
					ui.DynamicOn(st, func(v episodeRowState) {
						ui.Column().Key("state").Style(style.Width(episodeStateW), style.NoShrink(true), style.Gap(6), style.Align(style.End)).Children(func() {
							s.episodeStateWords(e, v)
							if v.left != "" {
								s.episodeBar(v.frac, episodeBarW)
							}
						})
					})
				}
			})
		})
	})
}

// episodeStateWords are the row's words for an episode: that it is for
// subscribers, that it was played, what is left, or how long it is.
func (s *Shell) episodeStateWords(e *types.Episode, v episodeRowState) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	words, glyph := "", ""
	switch {
	case v.why == blockedPaywall:
		words, glyph = "Subscribers", "lock"
	case v.played:
		words, glyph = "Played", "check"
	case v.left != "":
		words = v.left
	case e.DurationMs > 0:
		words = fmtSpan(e.DurationMs)
	}
	ui.Row().Key("words").Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if glyph != "" {
			ui.Icon(icon(glyph)).Style(style.FontSize(12), style.TextColor(muted))
		}
		t := textXS.on(ui.Text(words)).Style(style.TextColor(muted), style.FontFeatures("tnum"), style.NoWrap(true))
		if v.why == blockedPaywall {
			t.Tooltip(subscribersOnly)
		}
	})
}

// episodeBar is how far the listener is, w wide, or as wide as there is
// room for 0.
func (s *Shell) episodeBar(frac, w float32) {
	k := &s.k
	bar := ui.Row().Key("bar").Style(style.Height(3), style.Radius(roundFull), style.Overflow(style.Clip), style.NoShrink(true), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.16) })))
	if w > 0 {
		bar.Style(style.Width(w))
	} else {
		bar.Style(style.Width(style.Fill), style.Margin(6, 0, 2, 0))
	}
	bar.Children(func() {
		ui.Box().Style(style.Height(3), style.Width(style.Percent(100*frac)), style.MinWidth(3), style.Radius(roundFull), style.Background(s.color(func() style.Color { return k.Primary })))
	})
}

// episodeCover is the row's cover, a button that plays the episode: the
// glyph shows with the pointer on the row, the equalizer while it plays, and
// on one the listener can't play, a lock.
func (s *Shell) episodeCover(e *types.Episode, size float32, st func() episodeRowState, menu func(at ui.Point)) {
	k := &s.k
	label := s.text(func() string {
		v := st()
		switch {
		case v.why == blockedPaywall:
			return subscribersOnly
		case v.playing:
			return "Pause " + e.Name
		}
		return "Play " + e.Name
	})
	b := ui.ButtonBase().Key("cover").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(roundSM), style.Overflow(style.Clip),
		style.Background(s.color(func() style.Color { return k.Secondary }))).Label(label).KeepFocus()
	b.OnClick(s.act(func() { s.playEpisode(e) }))
	s.onRightClick(b, menu)
	b.Children(func() {
		ui.Box().Key("art").Style(style.Width(size), style.Height(size), ui.LiveOpacity(bind(s, func() float32 {
			v := st()
			return dim(v.why != playable && !v.current, blockedDim)
		}))).Children(func() {
			s.pageArt(artURL(e.Images, "small"), fixed(size), style.Of(style.Width(size), style.Height(size)))
		})
		type shownAs struct{ pending, current, playing, locked bool }
		ui.DynamicOn(bind(s, func() shownAs {
			v := st()
			return shownAs{v.pending, v.current, v.playing, v.why == blockedPaywall}
		}), func(v shownAs) {
			layer := func(shown style.Attr, fn func()) {
				ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center),
					style.Background(s.color(func() style.Color { return theme.WithAlpha(k.ScrimArtwork, 0.6) })), shown).Children(fn)
			}
			onArt := s.color(func() style.Color { return k.OnArtwork })
			onHover := style.Of(style.Opacity(0), style.GroupHover(style.Opacity(1)))
			glyph := "play"
			switch {
			case v.pending:
				layer(style.Of(), func() { loaderSpin(14, ui.Untrack(func() style.Color { return k.Primary })) })
				return
			case v.locked:
				layer(onHover, func() { ui.Icon(icon("lock")).Style(style.FontSize(14), style.TextColor(onArt)) })
				return
			case v.current:
				layer(style.GroupHover(style.Opacity(0)), func() { s.eqGlyph(fixed(v.playing)) })
				if v.playing {
					glyph = "pause"
				}
			}
			layer(onHover, func() { ui.Icon(solidIcon(glyph)).Style(style.FontSize(14), style.TextColor(onArt)) })
		})
	})
}

// episodeDate is the day an episode came out, short: "Dec 12", with the year
// when it is not this one.
func (s *Shell) episodeDate(e *types.Episode) string {
	return shortDate(e.ReleaseDate, e.ReleaseDatePrecision, s.now)
}

func shortDate(date, precision string, now time.Time) string {
	if precisionOf(date, precision) != "day" {
		return formatReleaseDate(date, precision)
	}
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return formatReleaseDate(date, precision)
	}
	if t.Year() == now.Year() {
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2, 2006")
}

// recent reports whether an episode came out within days of now.
func recent(e *types.Episode, now time.Time, days int) bool {
	t, err := time.Parse("2006-01-02", e.ReleaseDate)
	return err == nil && now.Sub(t) < time.Duration(days)*24*time.Hour
}

// episodePreview is the one line of an episode's notes its row shows: the
// first that the episode beside it does not have too, since many podcasts
// begin every one with the same words.
func episodePreview(e, beside *types.Episode) string {
	shared := map[string]bool{}
	if beside != nil {
		for _, l := range noteLines(beside.Description) {
			shared[l] = true
		}
	}
	lines := noteLines(e.Description)
	for _, l := range lines {
		if !shared[l] {
			return l
		}
	}
	if len(lines) > 0 {
		return lines[0]
	}
	return ""
}
