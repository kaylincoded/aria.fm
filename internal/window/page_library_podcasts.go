package window

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// The Library's Podcasts tab, and which tabs the page shows
// (aria.fm-4ppe.4). Podcasts shows once the listener follows one; any tab can
// be taken off in Preferences > Library.

func init() {
	libraryTabs["podcasts"] = (*Shell).podcastsTab
}

// libTabLabels are settings.LibraryTabs' labels.
var libTabLabels = map[string]string{
	"songs": "Songs", "albums": "Albums", "artists": "Artists", "playlists": "Playlists", "podcasts": "Podcasts",
}

// libTabPrefs is which tabs are off, seeded from the stored setting the
// first time that lands, as explicitPrefs is; Preferences sets it after.
// podcasts is whether any was followed when the list was last in: it stays
// while the list is read again, and starts as the last run left it
// (libraryLast).
type libTabPrefs struct {
	off           []string
	set, podcasts bool
}

func (s *Shell) libTabPrefs() *libTabPrefs {
	p := featureState(s, "library-tabs", func() *libTabPrefs { return &libTabPrefs{} })
	if !p.set {
		cfg, done, err := load(s, "settings", func(b Backend) (settings.Settings, error) { return b.GetSettings(), nil })
		if done && err == nil {
			p.off, p.set = cfg.UI.HiddenLibraryTabs, true
		}
	}
	return p
}

// libTabFilled reports whether a tab has a reason to show, its switch
// aside. The lists are the page's to read (warmLibraryTabs).
func (s *Shell) libTabFilled(id string) bool {
	p := s.libTabPrefs()
	if id != "podcasts" {
		return true
	}
	if shows, in := peek[[]types.Show](s, savedShowsKey); in {
		p.podcasts = len(shows) > 0
	}
	return p.podcasts
}

// libTabs are the tabs the Library shows, in order. There is always one.
func (s *Shell) libTabs() []string {
	off := s.libTabPrefs().off
	var out []string
	for _, id := range settings.LibraryTabs {
		if !slices.Contains(off, id) && s.libTabFilled(id) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		// Every tab but one that has nothing in it is off.
		return []string{"songs"}
	}
	return out
}

// libTab is the tab in front: the one picked, or the first there is once
// that one is gone.
func (s *Shell) libTab() string {
	tabs := s.libTabs()
	if slices.Contains(tabs, s.tab) {
		return s.tab
	}
	return tabs[0]
}

// savedShows is the podcasts the listener follows.
func (s *Shell) savedShows() ([]types.Show, bool) {
	v, done, err := load(s, savedShowsKey, func(b Backend) ([]types.Show, error) { return b.GetSavedShowsAll() })
	return v, done && err == nil
}

func (s *Shell) savedEpisodes() ([]types.Episode, bool) {
	v, done, err := load(s, savedEpisodesKey, func(b Backend) ([]types.Episode, error) { return b.GetSavedEpisodesAll() })
	return v, done && err == nil
}

// followsShow reports whether a podcast is followed, as far as is known.
func (s *Shell) followsShow(id string) bool {
	if saved, known := s.isSaved(libShow, id); known {
		return saved
	}
	all, _ := peek[[]types.Show](s, savedShowsKey)
	return slices.ContainsFunc(all, func(p types.Show) bool { return p.ID == id })
}

// newestDays is how long a podcast's card says it has a new episode.
const newestDays = 30

// followedLine is a followed podcast's line: whether it has an episode out
// lately the listener has not started, before who makes it.
func (s *Shell) followedLine(p *types.Show) string {
	defer s.asking("show-newest")()
	e, _, _ := load(s, "show-newest:"+p.ID, func(b Backend) (*types.Episode, error) {
		page, err := b.GetShowEpisodes(p.ID, 1, 0)
		if err != nil || page == nil || len(page.Items) == 0 {
			return nil, err
		}
		return &page.Items[0], nil
	})
	if e == nil || !recent(e, s.now, newestDays) {
		return showLine(p)
	}
	if at := s.placeOf(e); at.played || at.ms > 0 {
		return showLine(p)
	}
	if p.Publisher == "" {
		return "New episode"
	}
	return "New episode · " + p.Publisher
}

// continueShown is how many episodes under way the tab lists.
const continueShown = 5

// podLibRow is a row of the Podcasts tab: a heading, an episode, or as many
// podcasts as fit across.
type podLibRow struct {
	key, head string
	e         *types.Episode
	from      string // the section the row is of
	shows     string // the cards' ids, which remake the row as they change
	start     int
	cols      int
	q         string
	first     bool
}

// podLib is what the tab lists as of a revision.
type podLib struct {
	under, saved []types.Episode
	shows        []types.Show
	loaded       bool
	q            string
	cols         int
}

func (s *Shell) podLib(q string) podLib {
	l := podLib{q: q, cols: s.pageColumns()}
	l.shows, l.loaded = s.savedShows()
	l.under, _ = s.episodesUnderWay()
	l.saved, _ = s.savedEpisodes()
	if q == "" {
		l.under = l.under[:min(len(l.under), continueShown)]
		return l
	}
	l.shows = pick(l.shows, s.songs.picks["podcasts"])
	keep := func(es []types.Episode) []types.Episode {
		var out []types.Episode
		for _, e := range es {
			if episodeMatches(&e, q) {
				out = append(out, e)
			}
		}
		return out
	}
	l.under, l.saved = nil, keep(l.saved)
	return l
}

func episodeMatches(e *types.Episode, q string) bool {
	return has(e.Name, q) || e.Show != nil && has(e.Show.Name, q)
}

// podcastsTab is what the listener is in the middle of, the podcasts they
// follow, and the episodes they saved.
func (s *Shell) podcastsTab(q func() string) {
	lib := bind(s, func() podLib {
		defer s.asking("tab:podcasts")()
		return s.podLib(q())
	})
	// The rows keep an episode's address while it is the same episode: a
	// row is made for it.
	held := map[string]*types.Episode{}
	hold := func(sec string, e types.Episode) *types.Episode {
		k := sec + e.ID
		if h := held[k]; h != nil && h.Name == e.Name && h.DurationMs == e.DurationMs {
			return h
		}
		held[k] = &e
		return &e
	}
	rows := func() []podLibRow {
		l := lib()
		var out []podLibRow
		section := func(sec, head string, es []types.Episode) {
			if len(es) == 0 {
				return
			}
			out = append(out, podLibRow{key: sec, head: head, first: len(out) == 0})
			seen := map[string]bool{}
			for _, e := range es {
				if e.ID == "" || seen[e.ID] {
					continue
				}
				seen[e.ID] = true
				out = append(out, podLibRow{key: sec + ":" + e.ID, from: sec, e: hold(sec, e), q: l.q})
			}
		}
		section("continue", "Continue listening", l.under)
		if len(l.shows) > 0 {
			out = append(out, podLibRow{key: "following", head: "Following", first: len(out) == 0})
			for i := 0; i < len(l.shows); i += l.cols {
				ids := ""
				for _, p := range l.shows[i:min(len(l.shows), i+l.cols)] {
					ids += p.ID + " "
				}
				out = append(out, podLibRow{key: "shows:" + itoa(i), shows: ids, start: i, cols: l.cols, q: l.q})
			}
		}
		section("saved", "Saved episodes", l.saved)
		return out
	}
	st := s.tabList("podcasts")
	list := ui.List(rows, func(r podLibRow) string { return r.key }, func(r podLibRow, _ ui.ListRow) {
		switch {
		case r.head != "":
			top := float32(28)
			if r.first {
				top = 0
			}
			textLG.on(ui.Text(r.head)).Style(style.Margin(top, 0, 10, 0))
		case r.e != nil:
			s.episodeRow(r.key, r.e, episodeRowOpts{podcast: true, q: r.q})
		default:
			shows := ui.Untrack(lib).shows
			ui.Row().Style(style.Gap(cardGap), style.Align(style.Start), style.Width(style.Fill), style.Margin(0, 0, cardGap-listGap, 0)).Children(func() {
				for col := range r.cols {
					ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						if i := r.start + col; i < len(shows) {
							p := shows[i]
							s.showCard(&p, r.q, func() string { return s.followedLine(&p) })
						}
					})
				}
			})
		}
	}).EstimatedRowHeight(64)
	// Continue listening can come in over the rest: the episodes under way
	// land after the podcasts, or the first one starts. At its top the list
	// shows it, not the row that was there (aria.fm-0noz).
	list.KeepOffset(listAtTop(st))
	list.Style(style.Grow(1), style.Gap(listGap), style.Padding(bind(s, func() style.Edges {
		px := libraryPadX(s.winW)
		return style.Pad(4, px+scrollGutter, 24, px)
	})))
	list.TrackScroll(st).Focusable().Children(func() {
		type none struct {
			none, loaded bool
			q            string
		}
		ui.DynamicOn(bind(s, func() none {
			l := lib()
			return none{none: len(rows()) == 0, loaded: l.loaded, q: l.q}
		}), func(v none) {
			switch {
			case !v.none:
			case v.q != "":
				s.noMatches()
			case !v.loaded:
				s.librarySkeleton(false)
			default:
				s.emptyState("empty", thinIcon("podcast", 1.25), 40, "No podcasts yet", "Follow a podcast from its page and it'll show up here.", nil)
			}
		})
	})
	s.takeGrid(list.Element)
}

// takeGrid keeps a tab's list as the one Escape from an empty filter hands
// the focus to (takeListFocus).
func (s *Shell) takeGrid(el ui.Element) {
	lists := s.libraryLists()
	lists.grid = el
	ui.OnCleanup(func() {
		if lists.grid == el {
			lists.grid = ui.Element{}
		}
	})
	s.takeListFocus()
}

// ---- Preferences > Library ----

// libraryPrefsTab is a switch for each of the Library's tabs.
func (s *Shell) libraryPrefsTab(p *prefs) {
	k := &s.k
	hints := map[string]string{
		"songs": "The songs you liked.", "albums": "The albums you saved.", "artists": "The artists you follow.",
		"playlists": "The playlists you made or follow.", "podcasts": "Appears once you follow a podcast.",
	}
	ui.Column().Style(style.Gap(16)).Children(func() {
		ui.Column().Key("library-head").Children(func() {
			textSM.on(ui.Text("Library tabs")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			textXS.on(ui.Text("Choose what the Library page shows. Hiding a tab removes nothing from your library.")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
		})
		for _, id := range settings.LibraryTabs {
			label := libTabLabels[id]
			on := func() bool { return !slices.Contains(p.settings.UI.HiddenLibraryTabs, id) }
			last := s.when(func() bool { return on() && len(p.settings.UI.HiddenLibraryTabs) == len(settings.LibraryTabs)-1 })
			ui.DynamicOn(last, func(last bool) {
				hint := hints[id]
				if last {
					hint = "At least one tab stays on."
				}
				s.prefsRow("tab-row-"+id, label, hint, func() {
					sw := s.toggleSwitch("library-tab-"+id, on, "Show "+label, func() { s.toggleLibraryTab(p, id) }).Disabled(fixed(last))
					_ = sw
				})
			})
		}
	})
}

func (s *Shell) toggleLibraryTab(p *prefs, id string) {
	before := p.settings.UI.HiddenLibraryTabs
	hide := !slices.Contains(before, id)
	next := slices.DeleteFunc(slices.Clone(before), func(t string) bool { return t == id })
	if hide {
		next = append(next, id)
	}
	set := func(off []string) {
		p.settings.UI.HiddenLibraryTabs = off
		t := s.libTabPrefs()
		t.off, t.set = off, true
	}
	set(next)
	s.prefsSave("library-tabs", "Could not save that", func() { set(before) }, func() error { return s.b.SetLibraryTabHidden(id, hide) })
}
