package window

import (
	"errors"
	"net/netip"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/firewall"
	"aria.fm/internal/theme"
)

// The firewall in the way of Soloist's setup (aria.fm-4u56): said only when
// it is known to be, with the way through it.

type soloistWall struct {
	// asking is while the system asks for the password, and wallErr how the
	// last time went.
	asking  bool
	wallErr error
	// ruled is the rule of the command that was copied, which outlasts the
	// setup if it was run; port 0 for none.
	ruledNets []netip.Prefix
	ruledPort int
}

func (s *Shell) allowSoloist() {
	f := soloistSetup(s)
	if f.asking {
		return
	}
	f.asking, f.wallErr = true, nil
	background(func() {
		err := s.b.AllowSoloist()
		s.update(func() { f.asking, f.wallErr = false, err })
	})
}

func (s *Shell) copySoloistRule() {
	f := soloistSetup(s)
	w := f.st.Firewall
	if w == nil {
		return
	}
	f.ruledNets, f.ruledPort = w.Nets, w.Port
	s.pendingClipboard = firewall.Command(w.Nets, w.Port)
	s.toast("Command copied. Run it in a terminal.", toastInfo, "")
}

// wallSays is the line under the notice.
func (w *soloistWall) wallSays() string {
	switch {
	case w.asking:
		return "Waiting for your password…"
	case errors.Is(w.wallErr, firewall.ErrDeclined):
		return "Nothing was changed. You can try again, or run the command yourself."
	case errors.Is(w.wallErr, firewall.ErrCannotAsk):
		return "Your system couldn't ask for your password. Copy the command and run it in a terminal instead."
	case w.wallErr != nil:
		return "That didn't work, and nothing was changed. Copy the command and run it in a terminal instead."
	}
	return "This asks for your password. It opens one port to your own network, and closes it when setup is done."
}

func (s *Shell) soloistWallNotice(f *soloistForm) {
	k := &s.k
	type shown struct{ blocked, open bool }
	ui.DynamicOn(bind(s, func() shown {
		w := f.st.Firewall
		return shown{w != nil && !w.Open, w != nil && w.Open}
	}), func(at shown) {
		if !at.blocked && !at.open {
			return
		}
		ui.Column().Key("soloist-firewall").Style(style.NoShrink(true), style.Padding(12, 14, 12, 14), style.Gap(8), style.Radius(rounded),
			style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.5) })),
			style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).Children(func() {
			title := func(words string) {
				textSM.on(ui.Text(words)).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return k.Foreground })))
			}
			if at.open {
				title("Other devices can reach Soloist now")
				s.soloistNote("Your firewall lets them in until setup is done. If Soloist isn't in the list yet, close the list and open it again.")
				return
			}
			title("Your firewall is blocking other devices")
			textSM.on(ui.Text("They can't find Soloist on this computer until you let them in.")).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 0, 0, 0)).Children(func() {
				s.primaryButton("soloist-allow", "Allow on this network", textXS, roundFull, func() bool { return f.asking }).OnClick(s.act(s.allowSoloist))
				b := ui.ButtonBase().Key("soloist-copy-rule").Style(style.Padding(6, 12, 6, 12)).Label("Copy command")
				b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
				b.OnClick(s.act(s.copySoloistRule)).Children(func() { textXS.on(ui.Text("Copy command")) })
			})
			textXS.on(ui.Text(s.text(f.wallSays))).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
		})
	})
}

// soloistWallUndo is how to take back the rule of a copied command: it
// stays, and Soloist listens elsewhere the next time.
func (s *Shell) soloistWallUndo(f *soloistForm) {
	if f.ruledPort == 0 || f.st.Stage != app.SoloistReady {
		return
	}
	undo := firewall.UndoCommand(f.ruledNets, f.ruledPort)
	s.soloistNote("If you ran the firewall command, you can take that rule out again:")
	k := &s.k
	b := ui.ButtonBase().Key("soloist-copy-undo").Style(style.AlignSelf(style.Start)).Label("Copy the command to remove it")
	b.Style(s.inkHover(func() style.Color { return k.Primary }, func() style.Color { return k.Foreground }))
	b.OnClick(s.act(func() {
		s.pendingClipboard = undo
		s.toast("Command copied. Run it in a terminal.", toastInfo, "")
	})).Children(func() { textXS.on(ui.Text("Copy the command to remove it")) })
}
