package window

import (
	"math/rand/v2"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("library", (*Shell).libraryPage) }

// libraryTabs draw the Library's tabs past Songs, which their tracks
// register (aria.fm-epux.5, aria.fm-4ppe.4). q is the
// filter's query, read in a binding.
var libraryTabs = map[string]func(s *Shell, q func() string){}

// libraryWatch is what the Library's bookkeeping follows: whether it is
// the page in front, the session, the library set, and the pager's state
// (libraryPage).
type libraryWatch struct {
	shown, connected bool
	lib              int
	loaded, failed   bool
	// podcasts is whether the listener follows any, which the rest of that
	// tab is read for.
	podcasts bool
}

// libraryView is what the Library's content is made for: the tab, and
// whether the filter is live. Only a change of either remakes it; each
// tab's list keeps its scroll in a ScrollState across that (aria.fm-gt8g).
type libraryView struct {
	tab       string
	filtering bool
	// list is the Songs list's ScrollState: a session's end replaces
	// Liked Songs and its places with it (resetSession), and the tab is
	// made again on the new one (aria.fm-gt8g).
	list *ui.ScrollState
}

// libraryPage is LibraryPage.tsx: the header and tab strip stay put; only
// the content below scrolls.
func (s *Shell) libraryPage(r route) {
	k := &s.k
	p := &s.songs
	// What the v0.11 page ran on every frame, run as what it follows
	// changes (aria.fm-gt8g): the visible effect, the connect retry, the
	// unsaved sweep, and, once the first Songs page settles, warming the
	// other tabs' caches, so their fan-out doesn't share a rate window with
	// the visible request.
	ui.Watch(bind(s, func() libraryWatch {
		return libraryWatch{
			shown:     len(s.nav.stack) > 0 && s.nav.current().kind == "library",
			connected: s.acct.session == "connected",
			lib:       s.lib.rev, loaded: p.loaded, failed: p.failed,
			podcasts: s.libTabFilled("podcasts"),
		}
	}), func(libraryWatch, libraryWatch) {
		defer s.asking(r.slot())()
		s.libraryShown()
		s.retrySavedTracksOnConnect()
		s.sweepUnsaved()
		if s.songs.loaded {
			s.warmLibraryTabs()
		}
		s.touch()
	})
	// The filter's query, and the pools it matches, as of this revision:
	// every binding that reads the matches reads q first.
	q := bind(s, func() string {
		defer s.asking(r.slot())()
		q := s.filterQuery()
		s.matchPools(q)
		return q
	})
	px := func() float32 { return libraryPadX(s.winW) }
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.NoShrink(true),
			style.Padding(bind(s, func() style.Edges { return style.Pad(24, px()+scrollGutter, 16, px()) })),
			style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			ui.Row().Style(style.Margin(0, 0, 24, 0), style.Align(style.End), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				ui.Column().Style(style.Gap(4)).Children(func() {
					text2XL.on(ui.Text("Library")).Style(style.FontWeight(300))
					caption := s.text(func() string {
						if q() != "" {
							return s.filterCaption()
						}
						return s.tabCaption()
					})
					textXS.on(ui.Text(caption)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.FontFeatures("tnum"))
				})
				s.shuffleButton(q)
			})
			// One keyed element at every width, a row from sm and a column
			// below it, and the filter keyed inside it: the 0.8.x app
			// restacked the same elements with CSS, so the filter keeps the
			// keyboard when the window crosses 640px. By position the filter was
			// child 2 of a row above sm and child 1 of a column below, and
			// MyGo dropped its focus on the way (aria.fm-i24e.19.41). In 1.0
			// the one element changes its direction, so nothing remakes.
			narrow := s.when(func() bool { return s.winW < bpSM })
			ui.Row().Key("library-tabs").Style(style.Dynamic(func() style.Attr {
				if narrow() {
					return libraryTabsNarrow
				}
				return libraryTabsWide
			})).Children(func() {
				ui.Row().Style(style.Gap(4), style.Wrap(true), style.Align(style.Center), style.MinWidth(0),
					style.When(func() bool { return !narrow() }, style.Of(style.Grow(1), style.Basis(0)))).Children(func() {
					ui.For(bind(s, s.libTabs), func(id string) string { return id }, func(id string) {
						s.tabButton(id, libTabLabels[id], q)
					})
				})
				s.libraryFilter()
			})
		})
		ui.DynamicOn(bind(s, func() libraryView {
			return libraryView{tab: s.libTab(), filtering: q() != "", list: s.songsScroll()}
		}), func(v libraryView) {
			if v.tab == "songs" {
				s.songsTab(v.filtering, q)
			} else if fn := libraryTabs[v.tab]; fn != nil {
				fn(s, q)
			}
		})
	})
}

// The tab strip's two layouts: a column below sm, a row from it.
var (
	libraryTabsNarrow = style.Of(style.Direction(style.Vertical), style.Gap(8), style.Align(style.Stretch))
	libraryTabsWide   = style.Of(style.Direction(style.Horizontal), style.Gap(4), style.Align(style.Center))
)

// libraryPadX is the page's px-4 sm:px-6, which the header and every tab's
// content share, at the window's width w.
func libraryPadX(w float32) float32 {
	if w >= bpSM {
		return 24
	}
	return 16
}

// libFill is a fill that follows the theme, and another under the pointer
// (the hover polls of v0.11 as a style state, aria.fm-gt8g).
func (s *Shell) libFill(rest, hover func() style.Color) style.Attr {
	return style.Dynamic(bind(s, func() style.Attr {
		return style.Of(style.Background(rest()), style.Hover(style.Background(hover())))
	}))
}

// shuffleButton shuffles Liked Songs, or, while the filter is live, the
// matches — which have no context URI, so the list itself becomes the
// context.
func (s *Shell) shuffleButton(q func() string) {
	k := &s.k
	p := &s.songs
	shown := s.when(func() bool {
		if s.libTab() != "songs" {
			return false
		}
		f := q()
		return (f == "" || len(p.matches) != 0) && (f != "" || len(p.tracks) != 0)
	})
	label := s.text(func() string {
		if q() != "" {
			return "Shuffle matches"
		}
		return "Shuffle"
	})
	ui.Show(shown, func() {
		shuffling := s.when(func() bool { return p.shuffling })
		ui.ButtonBase().Key("shuffle-library").Style(style.NoShrink(true), style.Padding(8, 16, 8, 16), style.Radius(roundFull),
			s.libFill(func() style.Color { return k.Primary }, func() style.Color { return theme.WithAlpha(k.Primary, 0.9) }),
			ui.LiveOpacity(func() float32 {
				if shuffling() {
					return 0.6
				}
				return 1
			})).
			Label(label).Disabled(shuffling).DimDisabled(false).
			OnClick(s.act(func() { s.shuffleLibrary(q()) })).
			Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Show(shuffling, func() {
						loaderSpin(14, k.PrimaryFg)
					}, func() {
						ui.Icon(icon("shuffle")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
					})
					textSM.on(ui.Text(label)).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
				})
			})
	})
}

// shuffleLibrary is LibraryPage's handleShuffle.
func (s *Shell) shuffleLibrary(q string) {
	p := &s.songs
	if p.shuffling {
		return
	}
	p.shuffling = true
	done := func() { s.update(func() { s.songs.shuffling = false }) }
	if q == "" {
		s.do("shuffle", "Could not shuffle", func() error {
			defer done()
			return s.b.ShuffleLibrary()
		})
		return
	}
	uris := make([]string, 0, len(p.matches))
	for _, t := range p.matches {
		uris = append(uris, t.URI)
	}
	rand.Shuffle(len(uris), func(i, j int) { uris[i], uris[j] = uris[j], uris[i] })
	// Capped at 100 URIs: /v1/me/player/play documents no max and large
	// lists fail unpredictably. Defensive until measured (aria.fm-vg8).
	uris = uris[:min(len(uris), 100)]
	if len(uris) == 0 {
		done()
		return
	}
	s.playURI(uris[0], func() error {
		defer done()
		return s.b.Play(types.PlayRequest{URIs: uris})
	})
}

// tabButton is one of the tab labels. A tab the filter matches
// nothing in dims — the non-numeric cross-section cue; the only count
// shown is the header's, scoped to the active tab.
func (s *Shell) tabButton(id, label string, q func() string) {
	s.tabPill("tab-"+id, label, s.when(func() bool { return s.libTab() == id })).
		Style(ui.LiveOpacity(bind(s, func() float32 {
			if q() != "" && s.matchCount(id) == 0 {
				return 0.4
			}
			return 1
		}))).
		OnClick(s.act(func() { s.selectTab(id) }))
}

// tabPill is a tab's label as a page's header draws it: small capitals,
// and a ground behind the tab in front. The Library's tabs and the Stats
// page's are the same part (aria.fm-wl67.21). on says whether it is the
// tab in front, read in a binding. width, when given, is the width the
// pill is sized for, read in a binding: a dialog's rather than the
// window's (the report dialog's categories); without it, the window's
// (aria.fm-gt8g).
func (s *Shell) tabPill(key, label string, on func() bool, width ...func() float32) ui.Element {
	k := &s.k
	return s.tabPillIn(key, label, on, tabInks{
		ground: func() style.Color { return k.Secondary },
		front:  func() style.Color { return k.Foreground },
		rest:   func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) },
	}, width...)
}

// tabInks is what a tabPill is colored with: the ground behind the tab in
// front, its label, and the label of the others.
type tabInks struct{ ground, front, rest func() style.Color }

// heroTabPill is a tabPill over an artist's picture, which shows through
// it: the Library's ground is solid, and over a picture it was a black
// lozenge (aria.fm-9ry6, reported in-app).
func (s *Shell) heroTabPill(key, label string, on func() bool) ui.Element {
	k := &s.k
	return s.tabPillIn(key, label, on, tabInks{
		ground: func() style.Color {
			// Dark ink on a pane of its own color has less to stand on
			// than on the photo (aria.fm-4vgw.4).
			if s.lightGround() {
				return theme.WithAlpha(k.Card, 0.6)
			}
			return theme.WithAlpha(k.Foreground, 0.1)
		},
		front: s.heroInk(1),
		rest:  s.heroInk(0.6),
	})
}

func (s *Shell) tabPillIn(key, label string, on func() bool, inks tabInks, width ...func() float32) ui.Element {
	k := &s.k
	w := func() float32 { return s.winW }
	if len(width) > 0 && width[0] != nil {
		w = width[0]
	}
	sm := s.when(func() bool { return w() >= bpSM })
	b := ui.ButtonBase().Key(key).Group().Style(style.NoShrink(true), style.Radius(rounded),
		style.Padding(func() style.Edges {
			if sm() {
				return style.Pad(4, 12, 4, 12)
			}
			return style.Pad(4, 8, 4, 8)
		}),
		style.Background(s.color(func() style.Color {
			if on() {
				return inks.ground()
			}
			return style.Transparent
		}))).Label(label)
	b.Children(func() {
		// The ink under the pointer is a state of the label's style,
		// following the button as its group (aria.fm-gt8g.1).
		textXS.on(ui.Text(strings.ToUpper(label))).Style(
			style.LetterSpacing(func() float32 {
				if sm() {
					return 1.2 // tracking-widest
				}
				return 0.3 // tracking-wide
			}),
			style.Dynamic(bind(s, func() style.Attr {
				if on() {
					return style.TextColor(inks.front())
				}
				return style.Of(style.TextColor(inks.rest()), style.GroupHover(style.TextColor(theme.WithAlpha(k.Foreground, 0.9))))
			})))
	})
	return b
}

// selectTab changes tab and scrolls to the top: all four tabs share one
// scroller, as they did in the 0.8.x app, so the old offset is meaningless
// in the new list. Done on the click, not on the tab changing, to stay out of the
// nav's scroll restore (aria.fm-reop).
func (s *Shell) selectTab(next string) {
	if next == s.libTab() {
		s.tab = next
		return
	}
	s.tab = next
	switch next {
	case "songs":
		s.songsScroll().ScrollTo(0, 0)
		s.filteredScroll().ScrollTo(0, 0)
	default:
		s.tabList(next).ScrollTo(0, 0)
	}
}

// libraryFilter is the Library's quiet pill input, scoping the tabs.
// Search (the sidebar's) asks the catalog; this asks your shelves.
func (s *Shell) libraryFilter() {
	p := &s.songs
	s.filterField("library-filter", "filter", "Filter library", &p.filter, &p.box,
		s.clearFilter,
		// Escape with nothing to clear hands the focus back to the list
		// under the field.
		func() { s.songs.focusList = true; s.takeListFocus() })
}

// filterField is the quiet pill input of a page's header, which narrows
// what the page lists: the Library's shelves, the Stats page's history
// (aria.fm-wl67.21). id keys the field and name its input; text is the
// Shell state it edits, and at keeps the input, which "/" focuses. cleared
// runs when the text is cleared, by Escape or the field's own button, and
// left when Escape is pressed with nothing in it; both run as handlers,
// whose changes the field shows (aria.fm-gt8g).
func (s *Shell) filterField(id, name, hint string, text *string, at *ui.Element, cleared, left func()) {
	k := &s.k
	s.filterFieldIn(id, name, hint, text, at, cleared, left, func() style.Color { return k.Card })
}

// filterFieldOver is filterField over a page's picture, which shows through
// it as it does through the tabs there (heroTabPill, aria.fm-4ppe.3).
func (s *Shell) filterFieldOver(id, name, hint string, text *string, at *ui.Element, cleared, left func()) {
	k := &s.k
	s.filterFieldIn(id, name, hint, text, at, cleared, left, func() style.Color { return theme.WithAlpha(k.Card, 0.4) })
}

func (s *Shell) filterFieldIn(id, name, hint string, text *string, at *ui.Element, cleared, left func(), ground func() style.Color) {
	k := &s.k
	// The input edits a signal; the text is Shell state. What the field
	// types goes into the state, and what else writes it (a clear, a
	// seeded query) comes back into the field.
	val := ui.NewSignal(*text)
	ui.Watch(val.Get, func(v, _ string) {
		if *text != v {
			*text = v
			s.touch()
		}
	})
	ui.Watch(bind(s, func() string { return *text }), func(v, _ string) { val.Set(v) })
	clear := s.act(func() {
		val.Set("")
		*text = ""
		cleared()
	})
	// The page the field is on, while it is made: "/" is the field's only
	// while that page is the one in front.
	page := s.asker
	var in *ui.TextInputElement
	// "/" focuses the filter while its page is the visible one. A field
	// taking text keeps the key, the filter itself included, so the filter
	// never steals a keystroke from another input; nor does it from
	// something over the page that takes text.
	ui.Shortcut(0, shortcuts[scFilter].key, func() {
		if in == nil || s.textEntryOpen() || (page != "" && s.nav.current().slot() != page) {
			return
		}
		// focus() then select(), as v0.8.2's handler: typing replaces
		// what the field held. The end is kept within the text.
		in.Focus()
		in.SetTextSelection(0, len(val.Peek()))
	})
	// py-1.5 around the input's own line: text-[13px] in the body's 1.5,
	// 19.5, which with the border is the 33.5 the field stands.
	box := ui.Row().Key(id).Style(style.Padding(6, 12, 6, 12), style.Radius(roundFull), style.BorderWidth(1), style.Gap(8), style.Align(style.Center),
		style.Background(s.color(ground)),
		// 208 from sm; below it, no width at all, so the column stretches
		// it across: 1.0 reads Width(0) as zero wide (aria.fm-gt8g).
		style.When(s.when(func() bool { return s.winW >= bpSM }), style.Width(208)))
	box.Children(func() {
		ui.Icon(icon("search")).Style(style.FontSize(13), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
		in = ui.TextInput(val).Placeholder(hint)
		in.Key(name).Label(hint).Ref(at)
		textPx(13).on(in.Element).Style(style.Grow(1), style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0), style.MinHeight(0), style.MinWidth(0),
			// muted/60 mixed over the card, opaque: 1.0's placeholder over-inks
			// a translucent color where glyphs overlap (aria.fm-gt8g).
			style.PlaceholderColor(s.color(func() style.Color { return lerpColor(k.Card, k.MutedForeground, 0.6) })))
		// Escape in the input is two-stage: the first press clears the
		// query (results snap back), the second is the caller's.
		in.OnKey(func(e ui.KeyEvent) bool {
			if e.Key != ui.KeyEscape || e.Mods != 0 {
				return false
			}
			if val.Peek() != "" {
				clear()
			} else {
				s.act(left)()
			}
			return true
		})
		ui.Show(func() bool { return val.Get() != "" }, func() {
			s.glyphPad("clear-"+name, "x", "Clear filter", 13, 0, s.tokenOf(&k.MutedForeground)).OnClick(func() {
				clear()
				in.Focus()
			})
		}, func() {
			// The hint fades out the moment the field is focused: a hint
			// for a thing you're already doing is noise.
			s.keyCaps(name+"-caps", scFilter).Style(style.Opacity(func() float32 {
				if in.Focused() {
					return 0
				}
				return 1
			}))
		})
	})
	// After the children, so the binding follows the input's focus.
	box.Style(style.BorderColor(s.color(func() style.Color {
		if in.Focused() {
			return theme.WithAlpha(k.MutedForeground, 0.4)
		}
		return k.Border
	})))
}

func (s *Shell) clearFilter() {
	p := &s.songs
	p.filter, p.filterQ, p.pending = "", "", ""
}

// takeListFocus hands the keyboard focus to the tab's list, which is where
// Escape from an empty filter leaves it. A list not built yet takes it as
// it is made (songsTab).
func (s *Shell) takeListFocus() {
	if !s.songs.focusList {
		return
	}
	var el ui.Element
	switch {
	case s.libTab() != "songs":
		el = s.libraryLists().grid
	case s.songs.filterQ != "":
		el = s.libraryLists().filtered
	default:
		el = s.libraryLists().songs
	}
	if el != (ui.Element{}) {
		el.Focus()
		s.songs.focusList = false
	}
}

// libraryLists are the Library's lists as they are made, for the focus
// Escape hands them (takeListFocus). The grid is the tab's card grid.
type libraryLists struct {
	songs, filtered, grid ui.Element
	// songsList is the Songs tab's list itself, which the tests scroll
	// by row, as v0.11's ListState did (aria.fm-gt8g).
	songsList *ui.ListElement[libTrackItem, string]
}

func (s *Shell) libraryLists() *libraryLists {
	return featureState(s, "library-lists", func() *libraryLists { return &libraryLists{} })
}

// textEntryOpen reports whether something over the page is taking text, so
// the filter's unchorded "/" stays out of it.
func (s *Shell) textEntryOpen() bool {
	return s.paletteOpen || s.preferencesOpen || s.newPlaylistOpen || s.confirmSignOut || s.creditsFor != nil || s.reportOpen() || soloistSetup(s).open || soloistSetup(s).removing
}

// songsView is what the Songs tab shows: its rows, or without any, that the
// load failed, isn't done yet, or found nothing.
type songsView int

const (
	songsEmpty songsView = iota
	songsFailed
	songsLoading
	songsRows
)

// songsTab is the Songs tab: a TrackRow for each liked track, windowed, so
// a library of thousands of tracks costs only the rows in view.
func (s *Shell) songsTab(filtering bool, q func() string) {
	k := &s.k
	p := &s.songs
	lists := s.libraryLists()
	if filtering {
		l := s.trackList(s.filteredScroll(), func() []*types.Track { q(); return p.matches }, func() string { return p.filterQ }, func() bool { return false }, s.noMatches)
		lists.filtered = l.Element
		ui.OnCleanup(func() { lists.filtered = ui.Element{} })
		s.takeListFocus()
		return
	}
	rows := func() []*types.Track {
		out := make([]*types.Track, len(p.tracks))
		for i := range p.tracks {
			out[i] = &p.tracks[i]
		}
		return out
	}
	// Made anew for each thing it has to say without rows: a list doesn't
	// lay out again what is in it besides them, and what took the skeleton's
	// place was 0 wide (aria.fm-gq6v).
	ui.DynamicOn(bind(s, func() songsView {
		switch {
		case len(p.tracks) > 0:
			return songsRows
		case p.failed:
			return songsFailed
		case !p.loaded:
			return songsLoading
		}
		return songsEmpty
	}), func(v songsView) {
		st := s.songsScroll()
		list := s.trackList(st, rows, func() string { return "" }, func() bool { return p.loading }, func() {
			switch v {
			case songsFailed:
				ui.Column().Style(style.Padding(64, 0, 64, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
					textSM.on(ui.Text("Couldn't load your library.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					msg := s.text(func() string {
						if s.acct.session == "connected" {
							return "Something went wrong fetching your saved tracks."
						}
						return "Waiting for the connection — this will retry on its own."
					})
					textXS.on(ui.Text(msg)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })), style.TextAlign(style.Center))
					ui.ButtonBase().Key("retry").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull),
						s.libFill(func() style.Color { return k.Secondary }, func() style.Color { return theme.WithAlpha(k.Secondary, 0.8) })).
						Label("Try again").
						OnClick(s.act(s.loadMoreSavedTracks)).
						Children(func() {
							textSM.on(ui.Text("Try again")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
						})
				})
			case songsLoading:
				// Inside the list's own padding already: the skeleton stands
				// where the rows will (aria.fm-i24e.19.48).
				s.skeletonRows(8)
			default:
				s.emptyState("empty", thinIcon("heart", 1.25), 40, "No saved tracks yet",
					"Tap the heart on any track and it'll show up here.", nil)
			}
		})
		lists.songs, lists.songsList = list.Element, list
		ui.OnCleanup(func() {
			// The list that takes this one's place is made first.
			if lists.songsList == list {
				lists.songs, lists.songsList = ui.Element{}, nil
			}
		})
		// The list is asked for more when its end comes into view, as
		// Virtuoso's endReached is: on the edge, once, and again only when the
		// list or the cursor has moved under an end still in view (the next
		// page landed). Asked on every frame the end showed, a page that failed
		// was fetched again by the frame its own failure drew, without end, and
		// so was an empty page under a total the server never fills
		// (aria.fm-i24e.19.2). Leaving the end and coming back asks again.
		// What is in view is read after each frame is laid out: a page that
		// lands with the end still in view moves no scroll, and the rows it
		// added are in view only once the frame after it has laid them out
		// (aria.fm-gt8g). Setting the value it has asks for no frame.
		shownTo := ui.NewSignal(0)
		ui.AfterFrame(func() {
			_, last := list.Visible()
			shownTo.Set(last)
		})
		ui.Watch(bind(s, func() endMark {
			n := len(p.tracks)
			if last := shownTo.Get(); n == 0 || last < n {
				return endMark{}
			}
			return endMark{rows: n, offset: p.offset, at: true}
		}), func(m, _ endMark) {
			if m == p.end {
				return
			}
			p.end = m
			if m.at {
				s.loadMoreSavedTracks()
				s.touch()
			}
		})
		s.takeListFocus()
	})
}

// songsScroll and filteredScroll are the ScrollStates the Songs list and
// the filter's matches keep their places in, made as they are first
// needed: Liked Songs starts without them, and a session's end replaces it
// with a value that has none (resetSession) (aria.fm-gt8g).
func (s *Shell) songsScroll() *ui.ScrollState {
	if s.songs.list == nil {
		s.songs.list = ui.NewScrollState()
	}
	return s.songs.list
}

func (s *Shell) filteredScroll() *ui.ScrollState {
	if s.songs.filtered == nil {
		s.songs.filtered = ui.NewScrollState()
	}
	return s.songs.filtered
}

// libTrackItem is one row of a Library track list: a track, under its key,
// with what its row shows of the playback, so the row is made again when
// that changes; or the "Loading…" line under a list fetching another page.
type libTrackItem struct {
	key                       string
	t                         *types.Track
	current, playing, pending bool
	highlight                 string
}

// trackList is the Songs tab's windowed list: the rows, the gap under each
// (pb-0.5), and the "Loading…" line under a list that is fetching another
// page. rows, highlight and loading are read in a binding; empty is made
// while there are no rows. The list keeps its scroll in st.
func (s *Shell) trackList(st *ui.ScrollState, rows func() []*types.Track, highlight func() string, loading func() bool, empty func()) *ui.ListElement[libTrackItem, string] {
	k := &s.k
	items := bind(s, func() []libTrackItem {
		ts, hl := rows(), highlight()
		cur := ""
		if s.st.track != nil {
			cur = s.st.track.URI
		}
		keys := trackKeys(ts)
		out := make([]libTrackItem, 0, len(ts)+1)
		for i, t := range ts {
			out = append(out, libTrackItem{
				key: keys[i], t: t, highlight: hl,
				current: cur == t.URI,
				playing: cur == t.URI && s.st.playing,
				pending: s.pendingPlayURI == t.URI,
			})
		}
		if loading() && len(out) > 0 {
			out = append(out, libTrackItem{key: "loading"})
		}
		return out
	})
	// A track row is 56 high: estimated at that, a list that has measured
	// no row yet builds the rows that show and not twice as many, each
	// asking for its cover (what firstRows did in v0.11, aria.fm-i24e.24).
	var opts *trackOptions
	list := ui.List(items, func(it libTrackItem) string { return it.key }, func(it libTrackItem, lr ui.ListRow) {
		if it.t == nil {
			// "Loading…" is no option of the list (aria.fm-q8sq).
			lr.Element().Role(ui.RoleGroup)
			textXS.on(ui.Text("Loading…")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.Padding(12, 0, 12, 0), style.Width(style.Fill), style.TextAlign(style.Center))
			return
		}
		t := it.t
		lr.Element().Label(t.Name)
		s.trackRow("row-"+t.URI, t, trackRowOpts{
			list:         opts,
			listKey:      it.key,
			current:      fixed(it.current),
			playing:      fixed(it.playing),
			pending:      fixed(it.pending),
			highlight:    it.highlight,
			onPlay:       func(uri string) { s.playURI(uri, func() error { return s.b.PlayFromLibrary(uri) }) },
			onAddToQueue: s.addToQueue,
		})
	}).EstimatedRowHeight(56)
	opts = selectTracks(s, list, libraryListLabel, func() []string {
		its := items()
		ks := make([]string, len(its))
		for i, it := range its {
			ks[i] = it.key
		}
		return ks
	}, func(key string) bool { return key != "loading" })
	list.Style(style.Grow(1), style.Gap(2),
		style.Padding(bind(s, func() style.Edges {
			px := libraryPadX(s.winW)
			return style.Pad(4, px+scrollGutter, 24, px)
		})))
	// A list takes the keyboard focus, as v0.11's did: Escape from an
	// empty filter hands it there (takeListFocus).
	// A song just liked comes in at the top (aria.fm-0noz).
	list.KeepOffset(listAtTop(st))
	list.TrackScroll(st).Focusable().Children(func() {
		if empty != nil {
			empty()
		}
	})
	return list
}

// trackKeys are the keys of the rows of a windowed list of tracks: each
// track's URI, and, after its first time in the list, how many times it
// came before. The URI alone keeps a row its identity as the list changes
// around it. The count tells apart a track listed twice, or two with no
// URI at all, which would otherwise share one row's state: a hover lights
// both and a click fires both (aria.fm-i24e.19.48). In 1.0 a list asks
// every item's key at once, so they are counted in one pass rather than
// by looking back from each row as v0.11's trackKey did (aria.fm-gt8g).
func trackKeys(rows []*types.Track) []string {
	keys := make([]string, len(rows))
	seen := make(map[string]int, len(rows))
	for i, t := range rows {
		n := seen[t.URI]
		seen[t.URI] = n + 1
		if n == 0 {
			keys[i] = t.URI
		} else {
			keys[i] = t.URI + "#" + itoa(n)
		}
	}
	return keys
}

// setLikedSongs takes the first page of Liked Songs into the pager, as its
// own first fetch would: every track on it is saved, which the library set
// learns once.
func (s *Shell) setLikedSongs(page *types.SavedTracksPage) {
	p := &s.songs
	p.tracks = p.tracks[:0]
	for _, it := range page.Items {
		p.tracks = append(p.tracks, it.Track)
	}
	p.offset, p.total = len(page.Items), page.Total
	p.loaded, p.started, p.inFlight = true, true, false
	// The seed is the first visit's fetch, already made.
	p.visible = true
	p.seq++
	p.rev++
	s.takeSavedPage(page.Items)
}

// skeletonRows is Skeleton.tsx's SkeletonRows: placeholder rows in the
// shape of a TrackRow while a list loads, 2 apart. Each is SkeletonRow's
// five boxes: the cover, a title bar half the text column wide over a
// third-width one at 60%, and at 40% the album bar (from md) and the
// duration bar (aria.fm-i24e.19.48).
func (s *Shell) skeletonRows(n int) {
	k := &s.k
	md := s.when(func() bool { return s.winW >= bpMD })
	full := s.color(func() style.Color { return k.Secondary })
	soft := s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.6) })
	faint := s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.4) })
	ui.Column().Key("skeleton-rows").Style(style.Gap(2)).Children(func() {
		for i := range n {
			ui.Row().Key(i).Style(style.Padding(6, 8, 6, 8), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Radius(roundSM), style.Background(full))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Box().Style(style.Height(12), style.Width(style.Percent(50)), style.Radius(roundFull), style.Background(full))
					ui.Box().Style(style.Height(10), style.Width(style.Percent(100.0/3)), style.Radius(roundFull), style.Background(soft))
				})
				ui.Box().Style(style.Width(128), style.Height(12), style.NoShrink(true), style.Radius(roundFull), style.Background(faint)).
					Hidden(func() bool { return !md() })
				ui.Box().Style(style.Width(40), style.Height(12), style.NoShrink(true), style.Radius(roundFull), style.Background(faint))
			})
		}
	})
}
