package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/internal/whatsnew"
)

func init() { registerOverlay("whats-new", (*Shell).whatsNewModal) }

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
func (s *Shell) pendingWhatsNew() {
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

func (s *Shell) whatsNewModal(w float32) {
	c := ui.Current()
	k := &s.k
	st := featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} })
	if st.notes == nil {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, wh := c.Size()
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep st.open in a *ui.Signal and pass it
	d := ui.DialogBase(&st.open, func(backdrop, panel ui.Element) {
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		// Height is bounded too: notes can be any length, and in a short
		// window the centered modal would clip at both ends.
		// TODO(mygo 1.0): .MaxHeight(0.9 * wh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(panel).Style(style.Width(440), style.MaxWidth(0.9*w), style.MaxHeight(0.9*wh), style.Padding(24, 24, 24, 24), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label("What's new in " + st.notes.Version)
		x := ui.ButtonBase().Key("close").Style(style.Position(style.Absolute), style.Top(12), style.Right(12), style.Padding(4), style.Radius(rounded)).
			Label("Close what's new")
		ink := theme.WithAlpha(k.MutedForeground, 0.8)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if x.Hovered() {
			ink = k.Foreground
		}
		// TODO(mygo 1.0): this handler changes st.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		x.OnClick(func() {
			st.open = false
		})
		x.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("x")).Style(style.FontSize(16), style.TextColor(ink))
		})
		s.whatsNewContent(st.notes)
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
func (s *Shell) whatsNewContent(notes *whatsnew.Notes) {
	k := &s.k
	// MinHeight(0) so this can shrink inside a height-bounded parent;
	// without it a flex child refuses to go below its content and the list
	// never scrolls.
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(20)).Children(func() {
		// Outside the scroller so the heading stays put and the scrollbar
		// doesn't pass under the close button.
		// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textLG.on(ui.Text("What's new in "+notes.Version).Style(style.NoShrink(true))).Style(style.FontWeight(300), style.TextColor(k.Foreground))
		// The padding keeps the scrollbar off the text. No max height here:
		// the parent supplies the bound.
		list := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 12, 0, 0))
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		list.PaddingEnd(12 + s.gutterWhileOverflowing("whats-new", list))
		list.Children(func() {
			ui.Column().Style(style.Gap(16)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
							// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textBase.on(ui.Text(headline)).Style(style.FontWeight(300), style.LineHeight(1.375), style.TextColor(k.Foreground))
							if body != "" {
								// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								textSM.on(ui.Text(body)).Style(style.LineHeight(1.625), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.85)))
							}
						})
					})
				}
			})
		})
		// Link is already the accent color, underlined under the pointer,
		// which is what text-primary hover:underline asks for.
		// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Link("Full changelog", notes.ChangelogURL).Style(style.NoShrink(true))).Style(style.TextColor(k.Primary))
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
