package window

import (
	"errors"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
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
	switch {
	case err == nil:
		return "", false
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
// pointer that had just pressed it.
func (s *Shell) signInFault(c *ui.Context, width float32) {
	line, again := signInFaultCopy(s.conn.signInFault)
	if line == "" {
		return
	}
	k := &s.k
	ui.Box(c.Key("sign-in-fault")).Height(0).Children(func() {
		ui.Row(c).Absolute().Top(20).Left(0).Width(width).Gap(16).AlignItems(ui.Center).Children(func() {
			textPx(13).on(ui.Text(c, line)).LineHeight(1.5).TextColor(k.Foreground).Grow(1).MinWidth(0)
			if !again {
				return
			}
			b := ui.ButtonBase(c.Key("sign-in-again")).Label(signInAgain).Disabled(s.conn.busy)
			if b.Clicked() {
				s.signIn()
			}
			b.Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				textPx(13).on(ui.Text(c, signInAgain)).LineHeight(1.5).TextColor(k.Foreground).Underline()
			})
		})
	})
}
