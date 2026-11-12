package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/whatsnew"
)

func init() { registerOverlay("whats-new", (*shell).whatsNewModal) }

// WhatsNew.tsx (aria.fm-7lx1). WhatsNewModal wraps WhatsNewContent for the
// first launch after an update; Preferences ▸ About embeds whatsNewContent
// on demand.

// whatsNew is the state behind both: notes, and whether the modal holds
// them. The backend owns the gate — PendingWhatsNew returning nothing means
// stay silent.
type whatsNew struct {
	notes *whatsnew.Notes
	open  bool
}

// pendingWhatsNew asks the backend's auto-show gate once, as App.tsx does on
// mount.
func (s *shell) pendingWhatsNew() {
	s.run("pending-whats-new", func() error {
		n := s.b.PendingWhatsNew()
		if n != nil {
			s.update(func() {
				st := featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} })
				st.notes, st.open = n, true
			})
		}
		return nil
	})
}

// setWhatsNewAutoShow is Preferences ▸ About's toggle.
func (s *shell) setWhatsNewAutoShow(on bool) {
	s.do("whats-new-auto-show", "Could not save", func() error { return s.b.SetWhatsNewAutoShow(on) })
}

func (s *shell) whatsNewModal(c *ui.Context, w float32) {
	k := &s.k
	st := featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} })
	if st.notes == nil {
		return
	}
	_, wh := c.Size()
	d := ui.DialogBase(c, &st.open, func(backdrop, panel ui.Element) {
		backdrop.Background(withAlpha(k.scrim, 0.75))
		// Height is bounded too: notes can be any length, and in a short
		// window the centered modal would clip at both ends.
		s.body(panel).Width(440).MaxWidth(0.9*w).MaxHeight(0.9*wh).PaddingX(24).PaddingY(24).Radius(rounded).
			Background(k.card).BorderWidth(1).BorderColor(k.border).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Label("What's new in " + st.notes.Version)
		x := ui.ButtonBase(c.Key("close")).Absolute().Top(12).Right(12).Padding(4).Radius(rounded).
			Label("Close what's new")
		ink := withAlpha(k.mutedForeground, 0.8)
		if x.Hovered() {
			ink = k.foreground
		}
		if x.Clicked() {
			st.open = false
		}
		x.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		s.whatsNewContent(c, st.notes)
	})
	// Every dismiss path — Escape, a click outside, the X — records the
	// version as seen, so the modal fires once per version.
	if d.Dismissed() || !st.open {
		if st.notes != nil {
			st.notes = nil
			s.run("dismiss-whats-new", s.b.DismissWhatsNew)
		}
	}
}

// whatsNewContent is the modal's body, which Preferences ▸ About embeds as
// it is.
func (s *shell) whatsNewContent(c *ui.Context, notes *whatsnew.Notes) {
	k := &s.k
	// MinHeight(0) so this can shrink inside a height-bounded parent;
	// without it a flex child refuses to go below its content and the list
	// never scrolls.
	ui.Column(c).Grow(1).MinHeight(0).Gap(20).Children(func() {
		// Outside the scroller so the heading stays put and the scrollbar
		// doesn't pass under the close button.
		textLG.on(ui.Text(c, "What's new in "+notes.Version).Shrink(0)).FontWeight(300).TextColor(k.foreground)
		// The padding keeps the scrollbar off the text. No max height here:
		// the parent supplies the bound.
		list := ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, 12, 0, 0)
		list.PaddingEnd(12 + s.gutterWhileOverflowing(c, "whats-new", list))
		list.Children(func() {
			ui.Column(c).Gap(16).Children(func() {
				for i, b := range notes.Bullets {
					emoji, headline, body := splitBullet(b)
					ui.Row(c).Key(i).Gap(12).AlignItems(ui.Start).Children(func() {
						if emoji != "" {
							// leading-none: a 20px line. An emoji's glyphs
							// are taller than that and MyGo won't draw a
							// line shorter than its glyphs, so the line is
							// this box and the glyph is centered on it.
							ui.Row(c).Height(textXL.px).Shrink(0).Margin(2, 0, 0, 0).AlignItems(ui.Center).Children(func() {
								textXL.on(ui.Text(c, emoji)).LineHeight(1)
							})
						}
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							textBase.on(ui.Text(c, headline)).FontWeight(300).LineHeight(1.375).TextColor(k.foreground)
							if body != "" {
								textSM.on(ui.Text(c, body)).LineHeight(1.625).TextColor(withAlpha(k.mutedForeground, 0.85))
							}
						})
					})
				}
			})
		})
		// Link is already the accent color, underlined under the pointer,
		// which is what text-primary hover:underline asks for.
		textXS.on(ui.Link(c, "Full changelog", notes.ChangelogURL).Shrink(0)).TextColor(k.primary)
	})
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

// splitLeadingEmoji takes the pictographic run the bullet opens with,
// variation selectors and zero-width joiners included. Go's regexp has no
// Extended_Pictographic class, so the ranges below stand in for it: they
// cover the emoji blocks plus the older dingbats and symbols the frontend's
// \p{Extended_Pictographic} matches in practice.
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
func (s *shell) whatsNewOpen() bool {
	return featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} }).open
}
