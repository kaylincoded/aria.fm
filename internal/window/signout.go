package window

import (
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

func init() { registerOverlay("sign-out", (*Shell).signOutConfirm) }

// SignOutConfirm.tsx: sign out sits a few pixels from the settings gear and
// getting back in is a full browser OAuth round trip, so it confirms first
// (aria.fm-so1). Same shape as playlistOps' DeleteConfirm, but not styled
// destructive. Escape closes the dialog rather than reaching the nav stack,
// which would pop a page out from under it.
func (s *Shell) signOutConfirm(c *ui.Context, w float32) {
	k := &s.k
	ui.DialogBase(c, &s.confirmSignOut, func(backdrop, panel ui.Element) {
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		// The overlay layer is outside the shell's root, so the panel
		// takes the body's text itself.
		s.body(panel).Width(400).MaxWidth(0.9*w).Padding(20).Gap(16).Radius(rounded).
			Background(k.Card).BorderWidth(1).BorderColor(k.Border).
			Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Label("Sign out")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("log-out")).FontSize(16).TextColor(k.MutedForeground)
			textSM.on(ui.Text(c, "Sign out of aria.fm?")).FontWeight(500)
		})
		textSM.on(ui.Text(c, "This disconnects aria.fm from Spotify and stops playback. You'll need to sign in again to play anything.")).TextColor(theme.WithAlpha(k.MutedForeground, 0.9))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			cancel := ui.ButtonBase(c.Key("cancel")).PaddingX(12).PaddingY(6).Radius(rounded).
				Label("Cancel").AutoFocus()
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if cancel.Hovered() {
				ink = k.Foreground
			}
			if cancel.Clicked() {
				s.confirmSignOut = false
			}
			cancel.Children(func() { textXS.on(ui.Text(c, "Cancel")).TextColor(ink) })

			label := "Sign out"
			if s.conn.busy {
				label = "Signing out…"
			}
			out := ui.ButtonBase(c.Key("confirm")).PaddingX(16).PaddingY(6).Radius(roundFull).
				Label(label).Disabled(s.conn.busy)
			bg := k.Primary
			if out.Hovered() {
				bg = theme.WithAlpha(k.Primary, 0.9)
			}
			if out.Clicked() {
				s.confirmSignOut = false
				s.signOut()
			}
			out.Background(bg).Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				textXS.on(ui.Text(c, label)).TextColor(k.PrimaryFg)
			})
		})
	})
}
