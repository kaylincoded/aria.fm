package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// What the Now playing panel says of an episode, where a song has its
// lyrics, its artist and its credits: the podcast, and what the episode is
// about (aria.fm-4ppe.5).

// nowEpisode are the panel's two cards about an episode.
func (s *Shell) nowEpisode(t *types.Track) {
	never := func() bool { return false }
	if p := showOf(t); p.ID != "" {
		s.nowCard("now-podcast", "Podcast", "Open podcast", "Open podcast "+p.Name, never, func() { s.openShow(p) }, func() { s.nowShow(p) })
	}
	e := types.EpisodeOf(t)
	s.nowCard("now-episode", "This episode", "Open episode", "Open episode "+e.Name, never, func() { s.openEpisode(&e) }, func() {
		type shown struct {
			done bool
			e    *types.Episode
		}
		ui.DynamicOn(bind(s, func() shown {
			full, done, _ := load(s, "episode:"+e.ID, func(b Backend) (*types.Episode, error) { return b.GetEpisode(e.ID) })
			return shown{done, full}
		}), func(v shown) {
			if !v.done {
				s.nowSkeletonLines("about", nowBioLines, nowBioSize.line, 11, []float32{96, 90, 94, 60})
				return
			}
			n := notes{}
			if v.e != nil {
				n = parseNotes(v.e.Description)
			}
			if len(n.paras) == 0 {
				textSM.on(ui.Text("No notes for this episode.")).Style(style.TextColor(s.tokenOf(&s.k.MutedForeground)))
				return
			}
			s.nowNotes(n, "Read more about "+e.Name, func() { s.openEpisode(v.e) }, 0)
		})
	})
}

// nowShow is the podcast's card: its cover, name and publisher, over the
// first lines of what it is about and its links, as the artist's card is.
func (s *Shell) nowShow(p *types.Show) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	full := bind(s, func() *types.Show {
		got, _, _ := load(s, "show:"+p.ID, func(b Backend) (*types.Show, error) { return b.GetShow(p.ID) })
		return got
	})
	ui.Row().Key("who").Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(48), style.Height(48), style.NoShrink(true), style.Radius(roundSM), style.Overflow(style.Clip), style.Background(s.color(func() style.Color { return k.Secondary }))).Children(func() {
			ui.DynamicOn(s.text(func() string {
				if f := full(); f != nil {
					return artURL(f.Images, "small")
				}
				return artURL(p.Images, "small")
			}), func(url string) { s.pageArt(url, fixed(float32(48)), style.Of(style.Width(48), style.Height(48))) })
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			textSM.on(ui.Text(p.Name)).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.SingleLine(true), style.MinWidth(0))
			textXS.on(ui.Text(s.text(func() string {
				if f := full(); f != nil {
					return f.Publisher
				}
				return ""
			}))).Style(style.TextColor(muted), style.SingleLine(true), style.MinWidth(0), style.Height(textXS.line))
		})
	})
	ui.DynamicOn(full, func(f *types.Show) {
		if f == nil {
			return
		}
		n := parseNotes(f.Description)
		if len(n.paras) > 0 {
			s.nowNotes(n, "Read more about "+p.Name, func() { s.openShowAbout(f) }, 12)
		}
		var links []types.ArtistLink
		for _, g := range n.links {
			links = append(links, g.links...)
		}
		if len(links) == 0 {
			return
		}
		ui.Box().Key("rule").Style(style.Height(1), style.Margin(12, 0, 10, 0), style.Background(s.color(func() style.Color { return k.Border })))
		ui.Row().Key("links").Style(style.Gap(14), style.Wrap(true)).Children(func() { s.artistLinksOut(links[:min(len(links), nowLinks)], false) })
	})
}

// nowLinks is how many of a podcast's links its card shows; the rest are on
// its page.
const nowLinks = 4

// nowNotes are the first lines of notes on a card, and the way to the rest.
func (s *Shell) nowNotes(n notes, label string, more func(), top float32) {
	k := &s.k
	lead := notesLead(n, nowBioRunes)
	ui.Column().Key("notes").Style(style.Margin(top, 0, 0, 0), style.Align(style.Start)).Children(func() {
		nowBioSize.on(ui.Text(lead)).Style(style.MinWidth(0), style.MaxLines(nowBioLines), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.7) })))
		if textLines(lead, nowBioSize, nowLyricRoom) <= nowBioLines {
			return
		}
		ui.ButtonBase().Key("more").Group().Label(label).Style(style.Margin(6, 0, 0, 0)).OnClick(s.act(more)).Children(func() {
			textXS.on(ui.Text("Read more")).Style(s.themed(func() style.Attr {
				return style.Of(style.TextColor(k.Foreground), style.GroupHover(style.Underline(true)))
			}))
		})
	})
}
