package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerOverlay("credits", (*Shell).creditsModal) }

// CreditsModal.tsx with lib/creditsOps.tsx (aria.fm-mtcj). Loading, empty,
// error and ready must stay distinct: most long-tail tracks have no credits,
// and the endpoint is an "experimental" internal spclient view that can
// break on its own, so an outage must not look like an uncredited track.
//
// creditsOps' module-level trigger is component_menus.go's requestCredits, which sets
// creditsFor; this overlay is the mounted provider.
func (s *Shell) creditsModal(w float32) {
	c := ui.Current()
	k := &s.k
	t := s.creditsFor
	if t == nil {
		return
	}
	// DialogBase takes a flag, and the shell holds the track creditsOps
	// hands it; the flag mirrors it for the one frame the dialog is up.
	open := true
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, wh := c.Size()
	credits, done, err := load(s, "credits:"+t.URI, func(b Backend) (*types.TrackCredits, error) {
		return b.GetTrackCredits(t.URI)
	})
	title := t.Name
	if done && err == nil && credits != nil {
		title = credits.TrackTitle
	}
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	ui.DialogBase(&open, func(backdrop, panel ui.Element) {
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.6), 0).Style(style.Padding(16))
		// A fixed height, not a max, so the dialog doesn't jump when the
		// credits replace "Loading…"; the max only so a short window cannot
		// push it off screen.
		// TODO(mygo 1.0): .MaxHeight(0.85 * wh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(panel).Style(style.Width(440), style.MaxWidth(0.9*w), style.Height(460), style.MaxHeight(0.85*wh), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Overflow(style.Clip)).Label("Credits")
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.NoShrink(true), style.Padding(16, 20, 16, 20), style.Gap(16), style.Align(style.Start), style.Justify(style.SpaceBetween), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Credits")).Style(style.FontWeight(500), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if title != "" {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(title)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)), style.SingleLine(true), style.MinWidth(0), style.Margin(2, 0, 0, 0))
				}
			})
			x := ui.ButtonBase().Key("close").Style(style.Padding(4), style.Radius(rounded), style.NoShrink(true)).
				Label("Close credits")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if x.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			x.OnClick(func() {
				open = false
			})
			x.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("x")).Style(style.FontSize(16), style.TextColor(ink))
			})
		})
		body := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(16, 20, 16, 20))
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		body.PaddingEnd(20 + s.gutterWhileOverflowing("credits", body))
		body.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !done || err != nil || credits == nil {
				// The one-line states sit centered; pinned to the top of a
				// 460px box they read as a rendering failure.
				msg, ink := "Loading…", theme.WithAlpha(k.MutedForeground, 0.7)
				switch {
				case err != nil:
					msg, ink = formatError(err, "Couldn't load credits"), theme.WithAlpha(k.MutedForeground, 0.9)
				case done:
					// nil is "no credits", which the backend is careful to
					// distinguish from a failure. Keep that distinction.
					msg = "Spotify has no credits for this track."
				}
				ui.Column().Style(style.Grow(1), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(msg)).Style(style.TextColor(ink), style.TextAlign(style.Center))
				})
				return
			}
			ui.Column().Style(style.Gap(20)).Children(func() {
				for i, role := range credits.Roles {
					s.creditRole(i, role)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(credits.SourceNames) > 0 {
					// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Padding(4, 0, 0, 0), style.BorderColor(k.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
						textPx(11).on(ui.Text(strings.Join(credits.SourceNames, " · "))).
							TextColor(theme.WithAlpha(k.MutedForeground, 0.6)).Margin(12, 0, 0, 0)
					})
				}
			})
		})
	})
	if !open {
		// Fetched again on every open, as the 0.8.x app fetched on every
		// mount, which keeps an outage from being remembered as an
		// uncredited track.
		s.forget("credits:" + t.URI)
		s.creditsFor = nil
	}
}

// creditRole is one heading and the people under it. Subroles narrow the
// heading: under Producers, someone may be "vocal producer".
func (s *Shell) creditRole(key int, role types.CreditRole) {
	k := &s.k
	ui.Column().Key(key).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text10.on(ui.Text(strings.ToUpper(role.Title)).Style(style.Font(fontMono))).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
		ui.Column().Style(style.Gap(6), style.Margin(8, 0, 0, 0)).Children(func() {
			for i, a := range role.Artists {
				ui.Row().Key(i).Style(style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textSM.on(ui.Text(a.Name)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
					if len(a.Subroles) > 0 {
						// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textXS.on(ui.Text(strings.Join(a.Subroles, ", "))).
							Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)), style.Margin(0, 0, 0, 8))
					}
				})
			}
		})
	})
}
