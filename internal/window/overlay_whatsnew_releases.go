package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/internal/whatsnew"
)

// The releases before this one (aria.fm-obkg), in the What's New modal and
// in Preferences ▸ What's new. The list names everything each release brought,
// and a click anywhere on a release opens it whole.

// releasesList is releasesView.at while the list shows.
const releasesList = "list"

// releasesView is where someone reading the releases is.
type releasesView struct {
	// at is releasesList, a release's version, or empty for what comes
	// before the list: the modal's news, and the tab's own start.
	at string
	// from is the release come back from, which takes the focus.
	from string
	// scroll is the list's place, kept while a release is read.
	scroll *ui.ScrollState
}

// openIn opens a release, calling first before, if given.
func (v *releasesView) openIn(before func()) func(version string) {
	return func(version string) {
		if before != nil {
			before()
		}
		v.at, v.from = version, version
	}
}

func (v *releasesView) back() { v.at = releasesList }

// releases are the notes of every release up to this one, newest first.
func (s *Shell) releases() []*whatsnew.Notes {
	rels, _, _ := load(s, "whats-new-history", func(b Backend) ([]*whatsnew.Notes, error) { return b.WhatsNewHistory(), nil })
	return rels
}

// releasesBefore is the part of rels, newest first, older than version.
func releasesBefore(rels []*whatsnew.Notes, version string) []*whatsnew.Notes {
	for i, n := range rels {
		if n.Version == version {
			return rels[i+1:]
		}
	}
	return nil
}

func releaseOf(rels []*whatsnew.Notes, version string) *whatsnew.Notes {
	for _, n := range rels {
		if n.Version == version {
			return n
		}
	}
	return nil
}

// releaseDate is the day of a release, with its year once that isn't this
// one.
func releaseDate(day, now time.Time) string {
	switch {
	case day.IsZero():
		return ""
	case day.Year() == now.Year():
		return day.Format("Jan 2")
	}
	return day.Format("Jan 2, 2006")
}

// releaseName is a release's version and day, in the row around it.
func (s *Shell) releaseName(n *whatsnew.Notes) {
	textSM.on(ui.Text(n.Version)).Style(style.TextColor(s.tokenOf(&s.k.Foreground)))
	if day := releaseDate(n.Date, wallNow()); day != "" {
		textXS.on(ui.Text(day)).Style(style.TextColor(s.tokenAlpha(&s.k.MutedForeground, 0.85)))
	}
}

func (s *Shell) releaseBack(back func()) {
	k := &s.k
	b := ui.ButtonBase().Key("releases-back").Style(style.AlignSelf(style.Start), style.NoShrink(true)).Label("Back").AutoFocus()
	b.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.8), s.tokenOf(&k.Foreground)))
	b.OnClick(back)
	b.Children(func() {
		textXS.on(ui.Text("← Back"))
	})
}

// releaseRows is the list itself. Each release is one button, edge to edge,
// and its arrow is all that answers the pointer: the headlines are there to
// be read. open is given the version clicked.
func (s *Shell) releaseRows(v *releasesView, rels []*whatsnew.Notes, open func(version string)) {
	k := &s.k
	ui.Column().Children(func() {
		for i, n := range rels {
			b := ui.ButtonBase().Key(n.Version).Group().Style(style.Padding(18, 0, 16, 0)).Label("Open " + n.Version)
			if i > 0 {
				b.Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(s.tokenOf(&k.Border)))
			} else {
				b.Style(style.Padding(6, 0, 16, 0))
			}
			if v.from == n.Version {
				b.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
			b.OnClick(s.act(func() { open(n.Version) }))
			b.Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Margin(0, 0, 2, 0), style.Align(style.Center)).Children(func() {
						s.releaseName(n)
						ui.Box().Style(style.Grow(1))
						ui.Icon(icon("chevron-right")).Style(style.FontSize(14), s.themed(func() style.Attr {
							return style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.85)), style.GroupHover(style.TextColor(k.Foreground)))
						}))
					})
					for j, bullet := range n.Bullets {
						ui.Row().Key(j).Style(style.Gap(10), style.Align(style.Start)).Children(func() { s.releaseLine(bullet) })
					}
				})
			})
		}
	})
}

// releaseLine is one thing a release brought, by its headline alone.
func (s *Shell) releaseLine(bullet string) {
	emoji, headline, _ := splitBullet(bullet)
	// As the notes' own emoji: the line is this box, the glyph centered on
	// it.
	ui.Row().Style(style.Width(18), style.Height(textSM.line), style.NoShrink(true), style.Align(style.Center)).Children(func() {
		if emoji != "" {
			textSM.on(ui.Text(emoji)).Style(style.LineHeight(1))
		}
	})
	textSM.on(ui.Text(headline)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.TextColor(s.tokenAlpha(&s.k.Foreground, 0.7)))
}

// whatsNewTab is Preferences ▸ What's new: whether the modal opens by
// itself, and every release, this one first. It is there with the modal
// turned off, which is when it is needed.
func (s *Shell) whatsNewTab(p *prefs) {
	v := &p.releases
	// Made again once the releases have loaded, which About's way in to one
	// may be ahead of.
	type view struct {
		at     string
		loaded bool
	}
	releases := bind(s, s.releases)
	ui.DynamicOn(bind(s, func() view { return view{v.at, len(releases()) > 0} }), func(now view) {
		rels := ui.Untrack(releases)
		if n := releaseOf(rels, now.at); n != nil {
			ui.Column().Style(style.Gap(20)).Children(func() {
				s.releaseBack(s.act(func() {
					v.back()
					p.scroll.ScrollTo(0, p.releasesY)
				}))
				s.whatsNewHeading(whatsNewTitle(n))
				s.whatsNewBullets(n)
				s.changelogLink(n)
			})
			return
		}
		ui.Column().Style(style.Gap(20)).Children(func() {
			s.whatsNewAutoRow(p)
			// The pane is the scroller here, and is one for both views: a
			// release starts at its top, and the list is come back to where
			// it was left.
			s.releaseRows(v, rels, v.openIn(func() {
				p.releasesY = p.scroll.Y()
				p.scroll.ScrollTo(0, 0)
			}))
		})
	})
}

func (s *Shell) whatsNewAutoRow(p *prefs) {
	const title = "Show What's New first launch after updates"
	s.prefsRow("whats-new-auto", title,
		"A short summary of what changed, once per version.", func() {
			s.toggleSwitch("whats-new-toggle", func() bool { return p.settings.Update.WhatsNewAutoShow }, title, func() {
				if !p.loaded {
					return
				}
				whatsNewAuto := p.settings.Update.WhatsNewAutoShow
				p.settings.Update.WhatsNewAutoShow = !whatsNewAuto
				s.prefsSave("SetWhatsNewAutoShow", "Couldn't save setting",
					func() { p.settings.Update.WhatsNewAutoShow = whatsNewAuto },
					func() error { return s.b.SetWhatsNewAutoShow(!whatsNewAuto) })
			})
		})
}
