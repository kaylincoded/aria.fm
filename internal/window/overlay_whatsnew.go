package window

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/internal/whatsnew"
)

func init() { registerOverlay("whats-new", (*Shell).whatsNewModal) }

// WhatsNew.tsx (aria.fm-7lx1), and the releases before this one
// (aria.fm-obkg, overlay_whatsnew_releases.go). The modal opens on the first
// launch after an update with what the update brought; its "Earlier releases"
// swaps that for the list, which Preferences ▸ What's new shows on demand.

// whatsNew is the modal's state: what it has to show, and whether it is up.
// The backend owns the gate — PendingWhatsNew returning nothing means stay
// silent.
type whatsNew struct {
	// pending is newest first: the release the modal is about, then those
	// the update passed over.
	pending []*whatsnew.Notes
	open    bool
	view    releasesView
}

// pendingWhatsNew asks the backend's auto-show gate once, as App.tsx does on
// mount.
func (s *Shell) pendingWhatsNew() {
	s.run("pending-whats-new", func() error {
		n := s.b.PendingWhatsNew()
		if len(n) > 0 {
			s.update(func() {
				st := featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} })
				st.pending, st.open, st.view = n, true, releasesView{}
			})
		}
		return nil
	})
}

func whatsNewTitle(n *whatsnew.Notes) string { return "What's new in " + n.Version }

func (s *Shell) whatsNewModal() {
	c := ui.Current()
	k := &s.k
	st := featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} })
	// The dialog's signal stands for st.open, which pendingWhatsNew sets
	// and the keymap reads (fieldSignal).
	open := fieldSignal(s, &st.open)
	// Every dismiss path — Escape, a click outside, the X — records the
	// version as seen, so the modal fires once per version.
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was && st.pending != nil {
			st.pending = nil
			s.run("dismiss-whats-new", s.b.DismissWhatsNew)
			s.touch()
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		s.opened(underToasts)
		pending := st.pending
		if len(pending) == 0 {
			return
		}
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, s.modalScrim(0.75), 0)
		// Height is bounded too: notes can be any length, and in a short
		// window the centered modal would clip at both ends. The list of
		// releases always overflows, so it stops short of the window's edges.
		listing := s.when(func() bool { return st.view.at == releasesList })
		s.body(panel).Style(style.Width(440), style.MaxWidth(bind(s, func() float32 { return 0.9 * s.winW })),
			style.MaxHeight(func() float32 {
				h := 0.9 * c.Size().Get().Height
				if listing() {
					h = min(h, 560)
				}
				return h
			}),
			style.Padding(24, 24, 24, 24), style.Radius(rounded),
			style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label(whatsNewTitle(pending[0]))
		x := ui.ButtonBase().Key("close").Style(style.Position(style.Absolute), style.Top(12), style.Right(12), style.Padding(4), style.Radius(rounded)).
			Label("Close what's new").Tooltip("Close what's new")
		x.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
		x.OnClick(func() {
			open.Set(false)
		})
		x.Children(func() {
			ui.Icon(icon("x")).Style(style.FontSize(16))
		})
		oldest := pending[len(pending)-1].Version
		earlier := bind(s, func() []*whatsnew.Notes { return releasesBefore(s.releases(), oldest) })
		// Each view is made anew as it is come to. MinHeight(0) so it can
		// shrink inside the bounded panel; without it a flex child refuses to
		// go below its content and the scroller never scrolls.
		ui.DynamicOn(bind(s, func() string { return st.view.at }), func(at string) {
			ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(20)).Children(func() {
				switch at {
				case "":
					s.whatsNewNews(st, pending, earlier)
				case releasesList:
					s.whatsNewHeading("Earlier releases")
					s.whatsNewScroller(&st.view.scroll, func() { s.releaseRows(&st.view, ui.Untrack(earlier), st.view.openIn(nil)) })
				default:
					s.releaseBack(s.act(st.view.back))
					if n := releaseOf(ui.Untrack(earlier), at); n != nil {
						s.whatsNewHeading(whatsNewTitle(n))
						s.whatsNewScroller(nil, func() { s.whatsNewBullets(n) })
						s.changelogLink(n)
					}
				}
			})
		})
	})
}

// whatsNewNews is what the update brought: the new version under the modal's
// title, as it always was, then each release passed over under its own.
func (s *Shell) whatsNewNews(st *whatsNew, pending []*whatsnew.Notes, earlier func() []*whatsnew.Notes) {
	k := &s.k
	// Outside the scroller so the heading stays put and the scrollbar
	// doesn't pass under the close button.
	s.whatsNewHeading(whatsNewTitle(pending[0]))
	one := len(pending) == 1
	s.whatsNewScroller(nil, func() {
		if one {
			s.whatsNewBullets(pending[0])
			return
		}
		ui.Column().Style(style.Gap(28)).Children(func() {
			for i, n := range pending {
				ui.Column().Key(n.Version).Style(style.Gap(16)).Children(func() {
					if i > 0 {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() { s.releaseName(n) })
					}
					s.whatsNewBullets(n)
					s.changelogLink(n)
				})
			}
		})
	})
	more := s.when(func() bool { return len(earlier()) > 0 })
	ui.Show(s.when(func() bool { return one || more() }), func() {
		ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(16)).Children(func() {
			if one {
				s.changelogLink(pending[0])
			}
			ui.Box().Style(style.Grow(1))
			ui.Show(more, func() {
				b := ui.ButtonBase().Key("earlier").Label("Earlier releases")
				b.Style(s.inkHover(s.tokenOf(&k.MutedForeground), s.tokenOf(&k.Foreground)))
				b.OnClick(s.act(func() { st.view.at = releasesList }))
				b.Children(func() { textXS.on(ui.Text("Earlier releases")) })
			})
		})
	})
}

func (s *Shell) whatsNewHeading(title string) {
	k := &s.k
	textLG.on(ui.Text(title).Style(style.NoShrink(true))).Style(style.FontWeight(300), style.TextColor(s.color(func() style.Color { return k.Foreground })))
}

// whatsNewScroller scrolls what the modal's height doesn't hold. Given at, it
// keeps its place there, and starts from it when it is made again.
func (s *Shell) whatsNewScroller(at **ui.ScrollState, fn func()) {
	// The padding keeps the scrollbar off the text. No max height here:
	// the parent supplies the bound.
	list := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 12, 0, 0))
	scroll := ui.NewScrollState()
	if at != nil {
		if *at == nil {
			*at = scroll
		}
		scroll = *at
	}
	gutter := overflowGutter(list, scroll)
	list.Style(style.PaddingEnd(func() float32 { return 12 + gutter() }))
	list.Children(fn)
}

// whatsNewBullets is a release's notes: an emoji, a claim and a sentence
// under it, for each.
func (s *Shell) whatsNewBullets(notes *whatsnew.Notes) {
	k := &s.k
	ui.Column().Style(style.Gap(16)).Children(func() {
		for i, b := range notes.Bullets {
			emoji, headline, body := splitBullet(b)
			ui.Row().Key(i).Style(style.Gap(12), style.Align(style.Start)).Children(func() {
				if emoji != "" {
					// leading-none: a 20px line. An emoji's glyphs
					// are taller than that and MyGo won't draw a
					// line shorter than its glyphs, so the line is
					// this box and the glyph is centered on it.
					ui.Row().Style(style.Height(textXL.px), style.NoShrink(true), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
						textXL.on(ui.Text(emoji)).Style(style.LineHeight(1))
					})
				}
				ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
					textBase.on(ui.Text(headline)).Style(style.FontWeight(300), style.LineHeight(1.375), style.TextColor(s.color(func() style.Color { return k.Foreground })))
					if body != "" {
						textSM.on(ui.Text(sentence(body))).Style(style.LineHeight(1.625), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.85) })))
					}
				})
			})
		}
	})
}

// changelogLink opens the release's page. Link is already the accent color,
// underlined under the pointer, which is what text-primary hover:underline
// asks for.
func (s *Shell) changelogLink(notes *whatsnew.Notes) {
	k := &s.k
	textXS.on(ui.Link("Full changelog", notes.ChangelogURL).Style(style.NoShrink(true), style.AlignSelf(style.Start))).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
}

// splitBullet reads a bullet authored "emoji headline — detail": the part
// before the first spaced em-dash is the claim line, the rest the supporting
// sub. The emoji and the dash are both optional.
func splitBullet(bullet string) (emoji, headline, body string) {
	emoji, text := splitLeadingEmoji(bullet)
	if dash := strings.Index(text, " — "); dash >= 0 {
		return emoji, text[:dash], text[dash+len(" — "):]
	}
	return emoji, text, ""
}

// sentence is a bullet's body as it is shown, on a line of its own: with its
// first letter raised, unless its first word has a
// way of its own to be written: aria.fm, macOS.
func sentence(text string) string {
	word, _, _ := strings.Cut(text, " ")
	if word == "" || strings.Contains(strings.TrimRight(word, ".,;:"), ".") || strings.ToLower(word) != word {
		return text
	}
	r, n := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[n:]
}

// splitLeadingEmoji takes the pictographic run the bullet opens with,
// variation selectors and zero-width joiners included. Go's regexp has no
// Extended_Pictographic class, so the ranges below stand in for it: they
// cover the emoji blocks plus the older dingbats and symbols the 0.8.x
// app's \p{Extended_Pictographic} matched in practice.
func splitLeadingEmoji(bullet string) (emoji, rest string) {
	n := 0
	for _, r := range bullet {
		if isPictographic(r) || (n > 0 && (r == 0xFE0F || r == 0x200D)) {
			n += len(string(r))
			continue
		}
		break
	}
	if n == 0 {
		return "", bullet
	}
	return bullet[:n], strings.TrimLeft(bullet[n:], " ")
}

func isPictographic(r rune) bool {
	switch {
	case r == 0xA9 || r == 0xAE || r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139:
		return true
	case r >= 0x2194 && r <= 0x21AA, r >= 0x231A && r <= 0x231B, r == 0x2328, r == 0x23CF:
		return true
	case r >= 0x23E9 && r <= 0x23F3, r >= 0x23F8 && r <= 0x23FA, r == 0x24C2:
		return true
	case r >= 0x25AA && r <= 0x25FE, r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x2934 && r <= 0x2935, r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	}
	return false
}

// whatsNewOpen is App.tsx's whatsNew !== null: the modal is up, and the
// keymap waits for it as for the other overlays.
func (s *Shell) whatsNewOpen() bool {
	return featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} }).open
}
