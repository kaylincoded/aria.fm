package window

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// The artist page's About tab (aria.fm-9ry6), as the approved mock has it:
// the whole biography, and beside it where people listen and the artist's
// pages elsewhere. The page opens on Music, which is the page as it was; an
// artist with nothing to say has no tabs. The Now playing panel's artist
// card is made of the same parts (panel_nowplaying.go).

// bioSize is a line of the biography.
var bioSize = textSize{15, 25}

const (
	// aboutRail is the width of the column beside the biography, and
	// aboutGap the gap between them.
	aboutRail, aboutGap = 264, 56
	// aboutBioMin is the narrowest the biography is set with the column
	// beside it; with less the two stand in one column.
	aboutBioMin = 340
	// aboutBioMax is the widest a line of the biography is set.
	aboutBioMax = 640
	// aboutSolo is the panel's width with no biography in it.
	aboutSolo = 420
	// bioParaGap is the gap between two paragraphs.
	bioParaGap = 16
	// bioShort is how many lines of the biography one column shows before
	// Read more, and bioSpare how many more it may have and be shown whole.
	bioShort, bioSpare = 10, 3
	// cityLine is a city's row.
	cityLine = 25
	// tabsH is the tabs' height, a heroTabPill's.
	tabsH = 24
)

// loadArtistAbout reads what is said of the artist, under one key for the
// page and the Now playing panel.
func (s *Shell) loadArtistAbout(id string) (*types.ArtistAbout, bool) {
	about, done, _ := load(s, "artist:about:"+id, func(b Backend) (*types.ArtistAbout, error) { return b.GetArtistAbout(id) })
	return about, done
}

// artistTabsRow is the row of the page's tabs, and whether there is one.
// The answer usually lands with the catalog or before it. Until it does the
// row keeps its room, and sections that drew under that room keep it when
// the answer is that there are no tabs, so they are never moved.
func (s *Shell) artistTabsRow(st *artistState, d *artistData) (artistRow, bool) {
	if d.artist == nil {
		return artistRow{}, false
	}
	some := !d.about.Empty()
	if !some && d.aboutDone && !st.tabsRoom {
		return artistRow{}, false
	}
	if d.sections && !d.aboutDone {
		st.tabsRoom = true
	}
	return artistRow{key: "tabs", ver: some, build: func() {
		// 24 under the header's figures and 28 over what follows, with the
		// header's own 20 and the first section's 24.
		row := ui.Row().Key("artist-tabs").Style(style.Height(4+tabsH+4), style.Padding(4, 24, 4, 24), style.Gap(4), style.Align(style.Center))
		if !some {
			return
		}
		row.Children(func() {
			tab := func(key, label string, about bool) {
				s.heroTabPill(key, label, s.when(func() bool { return st.about == about })).OnClick(s.act(func() { st.about = about }))
			}
			tab("artist-tab-music", "Music", false)
			tab("artist-tab-about", "About", true)
		})
	}}, true
}

// openArtistAbout opens the artist's page on its About tab, from the top.
// The Now playing panel's Read more is the way here.
func (s *Shell) openArtistAbout(a *types.Artist) {
	s.hintArtist(a)
	s.navArtist(a.ID)
	st := pageState(s, s.nav.current(), func() *artistState { return &artistState{} })
	st.about = true
	if st.scroll != nil {
		st.scroll.ScrollTo(0, 0)
	}
	// The page may have been the one in front, and then nothing moved to
	// close a panel that lies over it (nowPlayingOpened).
	if !s.docked() {
		s.showPanel("")
	}
}

// artistAboutVer is the About row's ver.
type artistAboutVer struct {
	about *types.ArtistAbout
	hero  string
	open  bool
	room  int
	px    float32
}

// artistAboutRow is the About tab.
func (s *Shell) artistAboutRow(st *artistState, d *artistData) artistRow {
	px := libraryPadX(s.winW)
	room := s.pageWidth() - 2*px - scrollGutter
	about, hero, name := d.about, d.heroURL, d.artist.Name
	return artistRow{key: "about", ver: artistAboutVer{about: about, hero: hero, open: st.bioOpen, room: int(room), px: px}, build: func() {
		pad := float32(24)
		if s.winW < bpSM {
			pad = 16
		}
		// The panel's border and its padding, either side.
		inner := room - 2 - 2*pad
		beside := len(about.Bio) > 0 && (len(about.Cities) > 0 || len(about.Links) > 0) && inner-aboutRail-aboutGap >= aboutBioMin
		ui.Column().Key("about").Style(style.Padding(24, px, 24, px)).Children(func() {
			out := ui.Column()
			if len(about.Bio) == 0 {
				out.Style(style.MaxWidth(aboutSolo))
			}
			out.Children(func() {
				s.frostPanel("about-panel", hero, st.stage, pad, func() {
					if len(about.Bio) == 0 {
						s.aboutFacts(about, false)
						return
					}
					if beside {
						ui.Row().Style(style.Gap(aboutGap), style.Align(style.Start)).Children(func() {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { s.aboutBio(st, about, name, 0) })
							ui.Column().Style(style.Width(aboutRail), style.NoShrink(true)).Children(func() { s.aboutFacts(about, false) })
						})
						return
					}
					s.aboutBio(st, about, name, min(inner, aboutBioMax))
					if len(about.Cities) > 0 || len(about.Links) > 0 {
						ui.Column().Style(style.Margin(20, 0, 0, 0)).Children(func() { s.aboutFacts(about, true) })
					}
				})
			})
		})
	}}
}

// aboutBio is the biography and who wrote it. With a room given it is
// shortened to what bioCut says fits, with Read more under it.
func (s *Shell) aboutBio(st *artistState, about *types.ArtistAbout, name string, room float32) {
	k := &s.k
	n, last, long := len(about.Bio), 0, false
	if room > 0 {
		var cutN, cutLast int
		cutN, cutLast, long = bioCut(about.Bio, func(p types.BioParagraph) int { return bioLines(p, room) })
		if long && !st.bioOpen {
			n, last = cutN, cutLast
		}
	}
	ui.Column().Key("bio").Style(style.Gap(bioParaGap), style.MaxWidth(aboutBioMax)).Children(func() {
		for i, p := range about.Bio[:n] {
			para := bioSize.on(ui.RichText(func() { s.bioRuns(p) }).Key(i)).Style(style.MinWidth(0),
				style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) })))
			if last > 0 && i == n-1 {
				para.Style(style.MaxLines(last))
			}
		}
		if by := bioBy(about, name); by != "" && last == 0 {
			text13.on(ui.Text(by)).Style(style.LineHeight(18/text13.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		}
	})
	if long {
		label := "Read more"
		if st.bioOpen {
			label = "Show less"
		}
		s.outlinePill("bio-more", label).Style(style.Margin(12, 0, 0, 0)).OnClick(s.act(func() { st.bioOpen = !st.bioOpen }))
	}
}

// bioBy is who wrote the biography, "" where the answer doesn't say.
func bioBy(about *types.ArtistAbout, name string) string {
	switch {
	case about.BioBy != "":
		return "Written by " + about.BioBy
	case about.BioOwn:
		return "Written by " + name
	}
	return ""
}

// bioRuns makes a paragraph's runs inside a RichText: its words, and the
// artists it names as links to their pages.
func (s *Shell) bioRuns(p types.BioParagraph) {
	k := &s.k
	for _, r := range p {
		run := ui.Text(r.Text)
		if r.ArtistID == "" {
			continue
		}
		run.Style(style.Underline(true), s.themed(func() style.Attr {
			return style.Of(style.TextColor(k.Foreground), style.DecorationColor(theme.WithAlpha(k.Foreground, 0.3)), style.Hover(style.DecorationColor(k.Foreground)))
		})).OnClick(s.act(func() {
			s.hintArtist(&types.Artist{ID: r.ArtistID, Name: r.Text})
			s.navArtist(r.ArtistID)
		}))
	}
}

// bioText is a paragraph's words.
func bioText(p types.BioParagraph) string {
	var b strings.Builder
	for _, r := range p {
		b.WriteString(r.Text)
	}
	return b.String()
}

// textLines is how many lines text wraps to at size in room, measured as
// it is drawn.
func textLines(text string, size textSize, room float32) int {
	return len(ui.ShapeText(text, style.Of(style.Font(fontFor(size.px)), style.FontSize(size.px), style.LetterSpacing(bodyTracking)), room).Lines)
}

func bioLines(p types.BioParagraph, room float32) int { return textLines(bioText(p), bioSize, room) }

// bioCut is the first of a long biography: how many paragraphs, and how
// many lines the last of them is cut to (0 where it is whole). long is
// false, and the rest meaningless, where the whole is not much longer.
func bioCut(bio []types.BioParagraph, lines func(types.BioParagraph) int) (n, last int, long bool) {
	total := 0
	for i, p := range bio {
		l := lines(p)
		if n == 0 && total+l >= bioShort {
			n, last = i+1, bioShort-total
			if l == last {
				// It ends where the cut is, and has nothing to cut.
				last = 0
			}
		}
		total += l
		if total > bioShort+bioSpare {
			return n, last, true
		}
	}
	return 0, 0, false
}

// aboutFacts is where people listen, and the artist's links: one under the
// other, or for flat, where they stand under the biography, in a row.
func (s *Shell) aboutFacts(about *types.ArtistAbout, flat bool) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	head := func(title string) {
		text13.on(ui.Text(title)).Style(style.LineHeight(18/text13.px), style.TextColor(muted), style.Margin(0, 0, 7, 0))
	}
	if len(about.Cities) > 0 {
		ui.Column().Key("cities").Children(func() {
			head("Where people listen")
			for i, c := range about.Cities {
				ui.Row().Key(i).Style(style.Height(cityLine), style.Gap(8), style.Align(style.Center)).Children(func() {
					textSM.on(ui.Text(c.Name)).Style(style.SingleLine(true), style.MinWidth(0))
					textXS.on(ui.Text(countryName(c.Country))).Style(style.TextColor(muted), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
					textXS.on(ui.Text(comma(int(c.Listeners)))).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted), style.NoWrap(true), style.NoShrink(true))
				})
			}
		})
	}
	if len(about.Links) > 0 {
		links := ui.Column().Key("links")
		if len(about.Cities) > 0 {
			gap := float32(28)
			if flat {
				gap = 20
			}
			links.Style(style.Margin(gap, 0, 0, 0))
		}
		links.Children(func() {
			head("Links")
			if flat {
				ui.Row().Style(style.Gap(18), style.Wrap(true)).Children(func() { s.artistLinksOut(about.Links, true) })
				return
			}
			ui.Column().Style(style.Gap(cityLine-textSM.line), style.Align(style.Start)).Children(func() { s.artistLinksOut(about.Links, true) })
		})
	}
}

// artistLinksOut are the artist's pages elsewhere, each opened in the
// browser. Under a heading they are set as the cities' names are, so the
// heading reads as one; without, as on the panel's card, they are quiet.
func (s *Shell) artistLinksOut(links []types.ArtistLink, headed bool) {
	k := &s.k
	size, rest := textXS, func() style.Color { return k.MutedForeground }
	if headed {
		size, rest = textSM, func() style.Color { return k.Foreground }
	}
	for i, l := range links {
		b := ui.ButtonBase().Key("out-" + itoa(i)).Group().Role(ui.RoleLink).Label(l.Name).Tooltip(l.URL).Style(style.NoShrink(true))
		b.OnClick(s.act(func() { openLink(l.URL) }))
		b.Children(func() {
			ink := s.themed(func() style.Attr {
				return style.Of(style.TextColor(rest()), style.GroupHover(style.TextColor(k.Foreground), style.Underline(headed)))
			})
			arrow := s.themed(func() style.Attr {
				return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
			})
			ui.Row().Style(style.Gap(3), style.Align(style.Center)).Children(func() {
				size.on(ui.Text(l.Name)).Style(ink, style.NoWrap(true))
				ui.Icon(icon("arrow-up-right")).Style(style.FontSize(12), arrow)
			})
		})
	}
}

// countryName is the country of a two-letter code in words, the longest two
// in the letters they go by, and "" where the code is no country's.
func countryName(code string) string {
	switch code {
	case "US", "":
		return code
	case "GB":
		return "UK"
	}
	r, err := language.ParseRegion(code)
	if err != nil || !r.IsCountry() {
		return ""
	}
	return display.English.Regions().Name(r)
}

// The Now playing panel's part of it.

// nowBioSize is a line of the biography on the panel's artist card.
var nowBioSize = textSize{13, 20}

const (
	// nowBioLines is how many lines of the biography the card shows.
	nowBioLines = 4
	// nowBioRunes is as much of it as those lines could ever hold: a
	// biography can run to thousands of words, and the rest isn't shaped.
	nowBioRunes = 600
	// nowCities is how many cities the card names.
	nowCities = 3
)

// bioLead is the biography's first words as one paragraph, max runes and
// the run they end in.
func bioLead(bio []types.BioParagraph, max int) types.BioParagraph {
	var out types.BioParagraph
	n := 0
	for i, p := range bio {
		if i > 0 && n < max {
			out = append(out, types.BioRun{Text: " "})
		}
		for _, r := range p {
			if n >= max {
				return out
			}
			if c := utf8.RuneCountInString(r.Text); r.ArtistID == "" && n+c > max {
				r.Text = string([]rune(r.Text)[:max-n])
			}
			n += utf8.RuneCountInString(r.Text)
			r.Text = strings.ReplaceAll(r.Text, "\n", " ")
			out = append(out, r)
		}
	}
	return out
}

// nowAboutShown is what the card's second part shows.
type nowAboutShown struct {
	done  bool
	about *types.ArtistAbout
}

// nowAbout is the artist card's second part: the biography's first lines,
// where most people listen, and the artist's links. An artist without one
// of them has no line about it. While the answer is out the part keeps the
// height it had for the last song, so what is under the card moves once at
// most, when the answer is another height.
func (s *Shell) nowAbout(st *nowPanel, a *types.Artist) {
	k := &s.k
	part := ui.Column().Key("about")
	size := part.Size()
	shown := bind(s, func() nowAboutShown {
		if s.readsWait() {
			return nowAboutShown{}
		}
		about, done := s.loadArtistAbout(a.ID)
		return nowAboutShown{done: done, about: about}
	})
	ui.Watch(func() float32 {
		if !shown().done {
			return -1
		}
		return size.Get().Height
	}, func(h, _ float32) {
		if h >= 0 {
			st.aboutH = h
		}
	})
	muted := s.color(func() style.Color { return k.MutedForeground })
	part.Children(func() {
		ui.DynamicOn(shown, func(v nowAboutShown) {
			if !v.done {
				if held := st.aboutH; held > 0 {
					ui.Column().Key("held").Style(style.Height(held), style.Padding(12, 0, 0, 0), style.Overflow(style.Clip)).Children(func() {
						s.nowSkeletonLines("bio", min(nowBioLines, int((held-12)/nowBioSize.line)), nowBioSize.line, 11, []float32{96, 90, 94, 60})
					})
				}
				return
			}
			if v.about.Empty() {
				return
			}
			about := v.about
			if len(about.Bio) > 0 {
				lead := bioLead(about.Bio, nowBioRunes)
				nowBioSize.on(ui.RichText(func() { s.bioRuns(lead) }).Key("bio")).Style(style.Margin(12, 0, 0, 0), style.MinWidth(0), style.MaxLines(nowBioLines),
					style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.7) })))
				if textLines(bioText(lead), nowBioSize, nowLyricRoom) > nowBioLines {
					b := ui.ButtonBase().Key("bio-more").Group().Label("Read more about "+a.Name).Style(style.Margin(6, 0, 0, 0), style.AlignSelf(style.Start))
					b.OnClick(s.act(func() { s.openArtistAbout(a) }))
					b.Children(func() {
						textXS.on(ui.Text("Read more")).Style(s.themed(func() style.Attr {
							return style.Of(style.TextColor(k.Foreground), style.GroupHover(style.Underline(true)))
						}))
					})
				}
			}
			if len(about.Cities) == 0 && len(about.Links) == 0 {
				return
			}
			ui.Box().Key("rule").Style(style.Height(1), style.Margin(12, 0, 10, 0), style.Background(s.color(func() style.Color { return k.Border })))
			if n := min(nowCities, len(about.Cities)); n > 0 {
				textXS.on(ui.RichText(func() {
					ui.Text("Biggest in ")
					for i, c := range about.Cities[:n] {
						switch {
						case i > 0 && i == n-1:
							ui.Text(" and ")
						case i > 0:
							ui.Text(", ")
						}
						ui.Text(c.Name).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
					}
				}).Key("cities")).Style(style.LineHeight(1.5), style.MinWidth(0), style.TextColor(muted))
			}
			if len(about.Links) > 0 {
				gap := float32(8)
				if len(about.Cities) == 0 {
					gap = 0
				}
				ui.Row().Key("links").Style(style.Margin(gap, 0, 0, 0), style.Gap(14), style.Wrap(true)).Children(func() { s.artistLinksOut(about.Links, false) })
			}
		})
	})
}
