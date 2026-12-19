package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

func init() { registerOverlay("sign-out", (*Shell).signOutConfirm) }

// SignOutConfirm.tsx: sign out sits a few pixels from the settings gear and
// getting back in is a full browser OAuth round trip, so it confirms first
// (aria.fm-so1). Same shape as playlistOps' DeleteConfirm, but not styled
// destructive. Escape closes the dialog rather than reaching the nav stack,
// which would pop a page out from under it.
func (s *Shell) signOutConfirm(w float32) {
	k := &s.k
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep s.confirmSignOut in a *ui.Signal and pass it
	ui.DialogBase(&s.confirmSignOut, func(backdrop, panel ui.Element) {
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		// The overlay layer is outside the shell's root, so the panel
		// takes the body's text itself.
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(panel).Style(style.Width(400), style.MaxWidth(0.9*w), style.Padding(20), style.Gap(16), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label("Sign out")
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("log-out")).Style(style.FontSize(16), style.TextColor(k.MutedForeground))
			textSM.on(ui.Text("Sign out of aria.fm?")).Style(style.FontWeight(500))
		})
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text("This disconnects aria.fm from Spotify and stops playback. You'll need to sign in again to play anything.")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.9)))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			cancel := ui.ButtonBase().Key("cancel").Style(style.Padding(6, 12, 6, 12), style.Radius(rounded)).
				Label("Cancel").AutoFocus()
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if cancel.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes s.confirmSignOut, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			cancel.OnClick(func() {
				s.confirmSignOut = false
			})
			cancel.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("Cancel")).Style(style.TextColor(ink))
			})

			label := "Sign out"
			if s.conn.busy {
				label = "Signing out…"
			}
			out := ui.ButtonBase().Key("confirm").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull)).
				Label(label).Disabled(s.conn.busy)
			bg := k.Primary
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if out.Hovered() {
				bg = theme.WithAlpha(k.Primary, 0.9)
			}
			out.OnClick(func() {
				s.confirmSignOut = false
				s.signOut()
			})
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			out.Background(bg).Style(ui.LiveOpacity(dim(s.conn.busy, 0.4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(label)).Style(style.TextColor(k.PrimaryFg))
			})
		})
	})
}
