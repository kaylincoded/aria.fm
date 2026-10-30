package main

import "github.com/egoist/mygo/ui"

func init() { registerOverlay("sign-out", (*shell).signOutConfirm) }

// SignOutConfirm.tsx: sign out sits a few pixels from the settings gear and
// getting back in is a full browser OAuth round trip, so it confirms first
// (aria.fm-so1). Same shape as playlistOps' DeleteConfirm, but not styled
// destructive. Escape closes the dialog rather than reaching the nav stack,
// which would pop a page out from under it.
func (s *shell) signOutConfirm(c *ui.Context, w float32) {
	k := &s.k
	ui.DialogBase(c, &s.confirmSignOut, func(backdrop, panel ui.Element) {
		backdrop.Background(withAlpha(k.scrim, 0.75))
		// The overlay layer is outside the shell's root, so the panel
		// names the app's face and ink itself.
		panel.Width(400).MaxWidth(0.9*w).Padding(20).Gap(16).Radius(rounded).
			Background(k.card).BorderWidth(1).BorderColor(k.border).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).
			Font(fontSans).TextColor(k.foreground).Label("Sign out")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("log-out")).FontSize(16).TextColor(k.mutedForeground)
			ui.Text(c, "Sign out of aria.fm?").FontSize(textSM).FontWeight(500)
		})
		ui.Text(c, "This disconnects aria.fm from Spotify and stops playback. You'll need to sign in again to play anything.").
			FontSize(textSM).TextColor(withAlpha(k.mutedForeground, 0.9))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			cancel := ui.ButtonBase(c.Key("cancel")).PaddingX(12).PaddingY(6).Radius(rounded).
				Label("Cancel").AutoFocus().Cursor(ui.CursorPointer)
			ink := withAlpha(k.mutedForeground, 0.8)
			if cancel.Hovered() {
				ink = k.foreground
			}
			if cancel.Clicked() {
				s.confirmSignOut = false
			}
			cancel.Children(func() { ui.Text(c, "Cancel").FontSize(textXS).TextColor(ink) })

			label := "Sign out"
			if s.conn.busy {
				label = "Signing out…"
			}
			out := ui.ButtonBase(c.Key("confirm")).PaddingX(16).PaddingY(6).Radius(roundFull).
				Label(label).Disabled(s.conn.busy).Cursor(ui.CursorPointer)
			bg := k.primary
			if out.Hovered() {
				bg = withAlpha(k.primary, 0.9)
			}
			if out.Clicked() {
				s.confirmSignOut = false
				s.signOut()
			}
			out.Background(bg).Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				ui.Text(c, label).FontSize(textXS).TextColor(k.primaryFg)
			})
		})
	})
}
