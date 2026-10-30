package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPage("library", (*shell).libraryPage) }

// libraryTabs draw the Library's tabs past Songs: albums, artists and
// playlists, which their track registers (aria.fm-epux.5).
var libraryTabs = map[string]func(s *shell, c *ui.Context, w float32, q string){}

// libraryPage is LibraryPage.tsx: the header and tab strip stay put; only
// the content below scrolls.
func (s *shell) libraryPage(c *ui.Context, _ route, w float32) {
	k := &s.k
	px := float32(16)
	if w >= bpSM {
		px = 24
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Shrink(0).Padding(24, px, 16, px).Background(k.background).Children(func() {
			ui.Row(c).Margin(0, 0, 24, 0).AlignItems(ui.End).Justify(ui.SpaceBetween).Gap(16).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "Library").FontSize(text2XL).FontWeight(300)
					caption := "Liked Songs"
					if s.songs.total > 0 {
						caption += " · " + plural(s.songs.total, "track")
					}
					ui.Text(c, caption).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).FontFeatures("tnum")
				})
				if s.tab == "songs" && len(s.songs.tracks) > 0 {
					b := ui.ButtonBase(c.Key("shuffle-library")).PaddingX(16).PaddingY(8).Radius(roundFull).Label("Shuffle").Cursor(ui.CursorPointer)
					bg := k.primary
					if b.Hovered() {
						bg = withAlpha(k.primary, 0.9)
					}
					if b.Clicked() {
						s.do("shuffle", "Could not shuffle", s.b.ShuffleLibrary)
					}
					b.Background(bg).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icon("shuffle")).FontSize(14).TextColor(k.primaryFg)
							ui.Text(c, "Shuffle").FontSize(textSM).TextColor(k.primaryFg)
						})
					})
				}
			})
			tabsRow := ui.Row(c).Gap(4).AlignItems(ui.Center)
			if w < bpSM {
				tabsRow = ui.Column(c).Gap(8)
			}
			tabsRow.Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					for _, t := range [][2]string{{"songs", "Songs"}, {"albums", "Albums"}, {"artists", "Artists"}, {"playlists", "Playlists"}} {
						s.tabButton(c, t[0], t[1], w)
					}
				})
				if w >= bpSM {
					ui.Spacer(c)
				}
				s.libraryFilter(c, w)
			})
		})
		q := normQuery(strings.TrimSpace(s.songs.filter))
		ui.Scroll(c).Grow(1).Padding(4, px, 24, px).Children(func() {
			if s.tab == "songs" {
				s.songsTab(c, w, q)
			} else if fn := libraryTabs[s.tab]; fn != nil {
				fn(s, c, w, q)
			}
		})
	})
}

func (s *shell) tabButton(c *ui.Context, id, label string, w float32) {
	k := &s.k
	b := ui.ButtonBase(c.Key("tab-" + id)).PaddingY(4).Radius(rounded).Label(label).Cursor(ui.CursorPointer)
	spacing := float32(0.3) // tracking-wide
	if w >= bpSM {
		b.PaddingX(12)
		spacing = 1.2 // tracking-widest
	} else {
		b.PaddingX(8)
	}
	ink := withAlpha(k.mutedForeground, 0.8)
	switch {
	case s.tab == id:
		b.Background(k.secondary)
		ink = k.foreground
	case b.Hovered():
		ink = withAlpha(k.foreground, 0.9)
	}
	if b.Clicked() {
		s.tab = id
	}
	b.Children(func() { ui.Text(c, strings.ToUpper(label)).FontSize(textXS).LetterSpacing(spacing).TextColor(ink) })
}

// libraryFilter is the Library's quiet pill input, scoping the tabs.
func (s *shell) libraryFilter(c *ui.Context, w float32) {
	k := &s.k
	box := ui.Row(c).Height(30).Radius(roundFull).Background(k.card).BorderWidth(1).BorderColor(k.border).
		PaddingX(12).Gap(8).AlignItems(ui.Center)
	if w >= bpSM {
		box.Width(208)
	}
	box.Children(func() {
		ui.Icon(c, icon("search")).FontSize(13).TextColor(withAlpha(k.mutedForeground, 0.8))
		in := ui.TextInput(c.Key("filter"), &s.songs.filter).Placeholder("Filter library").Label("Filter library").
			Grow(1).FontSize(13).Background(ui.Color{}).BorderWidth(0).Padding(0)
		// "/" focuses the filter while the Library is the visible view. The
		// web skips the key on an editable target; here a focused input
		// takes it as text, so Shortcut never sees it (aria.fm-epux.4).
		if pressed(c, scFilter) {
			in.Focus()
		}
		switch {
		case s.songs.filter != "":
			if s.glyphPad(c, "clear-filter", "x", "Clear filter", 13, 0, k.mutedForeground).Clicked() {
				s.songs.filter = ""
			}
		case !in.Focused():
			// The hint goes where the clear × would be, and not while the
			// field has the focus: a hint for the thing you are doing is
			// noise.
			s.keyCaps(c, "filter-caps", scFilter)
		}
	})
}

// songsTab is the Songs tab: a TrackRow for each liked track.
func (s *shell) songsTab(c *ui.Context, w float32, q string) {
	k := &s.k
	switch {
	case s.songs.failed:
		ui.Column(c).PaddingY(64).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Couldn't load your library.").FontSize(textSM).TextColor(k.mutedForeground)
			msg := "Waiting for the connection — this will retry on its own."
			if s.acct.session == "connected" {
				msg = "Something went wrong fetching your saved tracks."
			}
			ui.Text(c, msg).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.7))
		})
		return
	case !s.songs.loaded:
		s.skeletonRows(c, 8)
		return
	}
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	ui.Column(c).Gap(2).Children(func() {
		for i := range s.songs.tracks {
			t := &s.songs.tracks[i]
			if q != "" && !strings.Contains(normQuery(t.Name+" "+artistNames(t.Artists)+" "+t.Album.Name), q) {
				continue
			}
			s.trackRow(c, "row-"+t.URI, t, trackRowOpts{
				current:      cur == t.URI,
				playing:      cur == t.URI && s.st.playing,
				pending:      s.pendingPlayURI == t.URI,
				highlight:    q,
				onPlay:       func(uri string) { s.playURI(uri, func() error { return s.b.PlayFromLibrary(uri) }) },
				onAddToQueue: s.addToQueue,
			}, w)
		}
	})
}

// setLikedSongs takes the first page of Liked Songs: every track on it is
// saved, which the library set learns once, as preloadAsSaved does.
func (s *shell) setLikedSongs(page *types.SavedTracksPage) {
	s.songs.loaded, s.songs.total = true, page.Total
	s.songs.tracks = s.songs.tracks[:0]
	ids := make([]string, 0, len(page.Items))
	for _, it := range page.Items {
		s.songs.tracks = append(s.songs.tracks, it.Track)
		ids = append(ids, it.Track.ID)
	}
	s.preloadSaved(libTrack, ids)
}

// skeletonRows is Skeleton.tsx's SkeletonRows: placeholder rows while a
// list loads.
func (s *shell) skeletonRows(c *ui.Context, n int) {
	k := &s.k
	for i := range n {
		ui.Row(c).Key(i).Height(52).PaddingX(8).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(40, 40).Radius(roundSM).Background(k.secondary)
			ui.Column(c).Gap(6).Children(func() {
				ui.Box(c).Size(180, 10).Radius(roundFull).Background(k.secondary)
				ui.Box(c).Size(110, 8).Radius(roundFull).Background(k.secondary)
			})
		})
	}
}
