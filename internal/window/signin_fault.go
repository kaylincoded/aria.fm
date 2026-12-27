package window

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// The sign-in stage says what stopped a sign-in, in one line with the one
// thing to do about it (aria.fm-0hrx.23). A failed sign-in was a toast of
// the error's text over a stage that had not changed.
//
// Two causes can be read off the error a sign-in fails with, both from the
// request that trades the browser's answer for the account's grant: it got
// no answer, or the network's proxy refused to carry it before a sign-in of
// its own. Every other failure reads as the error does, after "Could not
// sign in". What the music service may answer once the account is known (an
// account away from its country too long, a build too old for it, a profile
// left unfinished) reaches this app as nothing it can tell from any other
// failed session, so none of those has a line here.

// proxyRefusal is the reason a proxy gives with a 407, which is all of its
// answer Go's transport keeps when it refuses the tunnel.
const proxyRefusal = "Proxy Authentication Required"

const (
	signInUnreached = "aria.fm could not reach the music service. A firewall may be blocking it."
	// aria.fm has no proxy settings to open: it follows the environment's
	// proxy. The line says what stopped it and offers nothing to press.
	signInProxy = "Your network's proxy asks for a sign-in before aria.fm can connect."
	signInAgain = "Try again"
)

// signInFaultCopy is the line for a sign-in that failed with err, and
// whether trying again is the thing to do about it.
func signInFaultCopy(err error) (line string, again bool) {
	var sent *url.Error
	var port *net.OpError
	switch {
	case err == nil:
		return "", false
	case errors.Is(err, app.ErrNotRegistered):
		return "That Client ID belongs to a different Spotify account. Use one made with the account you're signing in with, or add this account to that app under User Management.", false
	case errors.Is(err, app.ErrNeedsPremium):
		return "aria.fm needs Spotify Premium, and the account that made this Client ID doesn't have it. If you just upgraded, give Spotify a few hours and try again.", false
	// The browser comes back to a fixed port on this computer, which another
	// program can be holding (aria.fm-gq6v).
	case errors.As(err, &port) && port.Op == "listen" && port.Addr != nil:
		_, n, _ := net.SplitHostPort(port.Addr.String())
		return "Another program on this computer is using port " + n + ", which signing in needs. Close it and try again.", true
	case errors.As(err, &sent) && sent.Err != nil && strings.Contains(sent.Err.Error(), proxyRefusal):
		return signInProxy, false
	case errors.As(err, &sent):
		return signInUnreached, true
	}
	return formatError(err, "Could not sign in"), true
}

// signInFault draws the line under the stage's fine print, width wide. It
// hangs from a box of no height: the column over it is centered in the
// window, and one that grew by a line would move the button under the
// pointer that had just pressed it. The line is made again when the fault
// does; the width follows the window (aria.fm-gt8g).
func (s *Shell) signInFault(width func() float32) {
	type fault struct {
		line  string
		again bool
	}
	k := &s.k
	ui.DynamicOn(bind(s, func() fault {
		line, again := signInFaultCopy(s.conn.signInFault)
		return fault{line, again}
	}), func(f fault) {
		if f.line == "" {
			return
		}
		ui.Box().Key("sign-in-fault").Style(style.Height(0)).Children(func() {
			ui.Row().Style(style.Position(style.Absolute), style.Top(20), style.Left(0), style.Width(width), style.Gap(16), style.Align(style.Center)).Children(func() {
				textPx(13).on(ui.Text(f.line)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return k.Foreground })), style.Grow(1), style.MinWidth(0))
				if !f.again {
					return
				}
				b := ui.ButtonBase().Key("sign-in-again").Label(signInAgain).Disabled(s.when(func() bool { return s.conn.busy })).DimDisabled(false)
				b.OnClick(s.act(s.signIn))
				b.Style(style.Opacity(bind(s, func() float32 { return dim(s.conn.busy, 0.4) }))).Children(func() {
					textPx(13).on(ui.Text(signInAgain)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return k.Foreground })), style.Underline(true))
				})
			})
		})
	})
}
