package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
)

func init() { registerOverlay("sign-out", (*Shell).signOutConfirm) }

// SignOutConfirm.tsx: sign out sits a few pixels from the settings gear and
// getting back in is a full browser OAuth round trip, so it confirms first
// (aria.fm-so1). Same shape as playlistOps' DeleteConfirm, but not styled
// destructive. Escape closes the dialog rather than reaching the nav stack,
// which would pop a page out from under it.
func (s *Shell) signOutConfirm() {
	k := &s.k
	// The dialog's signal stands for s.confirmSignOut, which the gear, the
	// palette and the keymap read and write (fieldSignal).
	open := fieldSignal(s, &s.confirmSignOut)
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		s.opened(overToasts)
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		// The overlay layer is outside the shell's root, so the panel
		// takes the body's text itself.
		s.body(panel).Style(style.Width(400), style.MaxWidth(bind(s, func() float32 { return 0.9 * s.winW })), style.Padding(20), style.Gap(16), style.Radius(rounded),
			style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Label("Sign out")
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("log-out")).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
			textSM.on(ui.Text("Sign out of aria.fm?")).Style(style.FontWeight(500))
		})
		textSM.on(ui.Text("This disconnects aria.fm from Spotify and stops playback. You'll need to sign in again to play anything.")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		// Signing out forgets the key, which is that account's. Not a word of
		// it to who has none (aria.fm-hlxw.12).
		f := soloistSetup(s)
		s.loadSoloist()
		ui.Show(s.when(func() bool { return f.st.Stage != "" && f.st.Stage != app.SoloistOff }), func() {
			textSM.on(ui.Text("Your Soloist key is removed too, so you'd have to set Soloist up again.")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			cancel := ui.ButtonBase().Key("cancel").Style(style.Padding(6, 12, 6, 12), style.Radius(rounded)).
				Label("Cancel").AutoFocus()
			cancel.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			cancel.OnClick(s.act(func() {
				s.confirmSignOut = false
			}))
			cancel.Children(func() {
				textXS.on(ui.Text("Cancel"))
			})

			busy := s.when(func() bool { return s.conn.busy })
			label := s.text(func() string {
				if s.conn.busy {
					return "Signing out…"
				}
				return "Sign out"
			})
			out := ui.ButtonBase().Key("confirm").Style(style.Padding(6, 16, 6, 16), style.Radius(roundFull)).
				Label(label).Disabled(busy).DimDisabled(false)
			out.Style(s.themed(func() style.Attr {
				return style.Of(style.Background(k.Primary), style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.9))))
			}))
			out.OnClick(s.act(func() {
				s.confirmSignOut = false
				s.signOut()
			}))
			out.Style(ui.LiveOpacity(func() float32 { return dim(busy(), 0.4) })).Children(func() {
				textXS.on(ui.Text(label)).Style(style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
			})
		})
	})
}
