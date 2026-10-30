package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerOverlay("credits", (*shell).creditsModal) }

// CreditsModal.tsx with lib/creditsOps.tsx (aria.fm-mtcj). Loading, empty,
// error and ready must stay distinct: most long-tail tracks have no credits,
// and the endpoint is an "experimental" internal spclient view that can
// break on its own, so an outage must not look like an uncredited track.
//
// creditsOps' module-level trigger is menus.go's requestCredits, which sets
// creditsFor; this overlay is the mounted provider, so creditsAvailable
// answers for its registration.
func (s *shell) creditsModal(c *ui.Context, w float32) {
	k := &s.k
	t := s.creditsFor
	if t == nil {
		return
	}
	// DialogBase takes a flag, and the shell holds the track creditsOps
	// hands it; the flag mirrors it for the one frame the dialog is up.
	open := true
	_, wh := c.Size()
	credits, done, err := load(s, "credits:"+t.URI, func(b Backend) (*types.TrackCredits, error) {
		return b.GetTrackCredits(t.URI)
	})
	title := t.Name
	if done && err == nil && credits != nil {
		title = credits.TrackTitle
	}
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(withAlpha(k.scrim, 0.6)).Padding(16)
		// A fixed height, not a max, so the dialog doesn't jump when the
		// credits replace "Loading…"; the max only so a short window cannot
		// push it off screen.
		panel.Width(440).MaxWidth(0.9*w).Height(460).MaxHeight(0.85*wh).Radius(rounded).
			Background(k.card).BorderWidth(1).BorderColor(k.border).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Clip().
			Font(fontSans).TextColor(k.foreground).Label("Credits")
		ui.Row(c).Shrink(0).PaddingX(20).PaddingY(16).Gap(16).AlignItems(ui.Start).Justify(ui.SpaceBetween).
			BorderWidth(0, 0, 1, 0).BorderColor(k.border).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "Credits").FontSize(textSM).FontWeight(500).TextColor(withAlpha(k.foreground, 0.9))
				if title != "" {
					ui.Text(c, title).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.7)).
						SingleLine().MinWidth(0).Margin(2, 0, 0, 0)
				}
			})
			x := ui.ButtonBase(c.Key("close")).Padding(4).Radius(rounded).Shrink(0).
				Label("Close credits").Cursor(ui.CursorPointer)
			ink := withAlpha(k.mutedForeground, 0.8)
			if x.Hovered() {
				ink = k.foreground
			}
			if x.Clicked() {
				open = false
			}
			x.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		})
		ui.Scroll(c).Grow(1).MinHeight(0).PaddingX(20).PaddingY(16).Children(func() {
			if !done || err != nil || credits == nil {
				// The one-line states sit centered; pinned to the top of a
				// 460px box they read as a rendering failure.
				msg, ink := "Loading…", withAlpha(k.mutedForeground, 0.7)
				switch {
				case err != nil:
					msg, ink = formatError(err, "Couldn't load credits"), withAlpha(k.mutedForeground, 0.9)
				case done:
					// nil is "no credits", which the backend is careful to
					// distinguish from a failure. Keep that distinction.
					msg = "Spotify has no credits for this track."
				}
				ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Text(c, msg).FontSize(textXS).TextColor(ink).TextAlign(ui.Center)
				})
				return
			}
			ui.Column(c).Gap(20).Children(func() {
				for i, role := range credits.Roles {
					s.creditRole(c, i, role)
				}
				if len(credits.SourceNames) > 0 {
					ui.Column(c).Padding(4, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(k.border).Children(func() {
						ui.Text(c, strings.Join(credits.SourceNames, " · ")).FontSize(11).
							TextColor(withAlpha(k.mutedForeground, 0.6)).Margin(12, 0, 0, 0)
					})
				}
			})
		})
	})
	if !open {
		// The frontend fetches on every mount, which keeps an outage from
		// being remembered as an uncredited track.
		s.forget("credits:" + t.URI)
		s.creditsFor = nil
	}
}

// creditRole is one heading and the people under it. Subroles narrow the
// heading: under Producers, someone may be "vocal producer".
func (s *shell) creditRole(c *ui.Context, key int, role types.CreditRole) {
	k := &s.k
	ui.Column(c).Key(key).Children(func() {
		ui.Text(c, strings.ToUpper(role.Title)).Font(fontMono).FontSize(text10).LetterSpacing(0.1 * text10).
			TextColor(withAlpha(k.mutedForeground, 0.6))
		ui.Column(c).Gap(6).Margin(8, 0, 0, 0).Children(func() {
			for i, a := range role.Artists {
				ui.Row(c).Key(i).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, a.Name).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.9))
					if len(a.Subroles) > 0 {
						ui.Text(c, strings.Join(a.Subroles, ", ")).FontSize(textXS).
							TextColor(withAlpha(k.mutedForeground, 0.6)).Margin(0, 0, 0, 8)
					}
				})
			}
		})
	})
}
