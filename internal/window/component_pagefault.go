package window

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/internal/webapi"
)

// A page that cannot be shown says which of three things stopped it, with
// the button that helps (aria.fm-0hrx.11): nothing is behind the link, the
// page's request failed, or what it asked for is kept from the account's
// country. Album, artist, playlist and radio pages share it, where each
// had a "Couldn't load" of its own that carried the error's text.

type pageFault int

const (
	// faultLoad is the general one: the request failed, and may not the
	// next time. A failure that cannot be told from the other two is this.
	faultLoad pageFault = iota
	// faultMissing is an answer that there is no such thing.
	faultMissing
	// faultRegion is an answer that the thing is withheld for legal
	// reasons, which is how HTTP says a country may not have it.
	faultRegion
)

// faultOf reads the fault off a failed load. Only an answer's own status
// says a thing is missing or withheld: a request that got no answer, or an
// answer that is some other error, is a load that failed.
func faultOf(err error) pageFault {
	var api *webapi.APIError
	if errors.As(err, &api) {
		switch api.Status {
		case http.StatusNotFound:
			return faultMissing
		case http.StatusUnavailableForLegalReasons:
			return faultRegion
		}
	}
	return faultLoad
}

// faultCopy is what the page says: which of the three, and the line under
// it. A failed load's line says only what is known of it, that the request
// got no answer or that the answer was an error, and nothing where neither
// is known.
func faultCopy(err error) (title, hint string) {
	switch faultOf(err) {
	case faultMissing:
		return "Nothing here.", "The link may be wrong, or what it led to was removed."
	case faultRegion:
		return "Not available in your country.", "The music service does not offer this where your account is registered."
	}
	var api *webapi.APIError
	var sent *url.Error
	switch {
	case errors.As(err, &api):
		hint = "The music service answered with an error."
	case errors.As(err, &sent):
		hint = "The music service did not answer."
	}
	return "This page could not be loaded.", hint
}

// pageFault draws the page for a load that failed with err: EmptyState's
// geometry, and under it the way back and the top of the Library for a
// missing page, the way back for a withheld one, and Try again for a
// failed load, which runs retry.
func (s *Shell) pageFault(err error, retry func()) {
	title, hint := faultCopy(err)
	fault := faultOf(err)
	s.emptyState("error", nil, 0, title, hint, func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			if fault == faultLoad {
				if s.faultButton("retry", "Try again") {
					retry()
				}
				return
			}
			if s.faultButton("fault-back", "Back") {
				s.nav.back()
			}
			if fault == faultMissing && s.faultButton("fault-library", "Library") {
				s.lyricsOpen, s.navOpen = false, false
				// A missing page is not one to come back to: it leaves for
				// good, and Back from the Library returns to the page
				// before it (aria.fm-hjy1).
				s.nav.drop()
				s.nav.reset("library")
			}
		})
	})
}

// faultButton is the pill the radio page's Try again was.
func (s *Shell) faultButton(key, label string) bool {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull)).Label(label)
	bg := k.Secondary
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = theme.WithAlpha(k.Secondary, 0.8)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(bg).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text(label)).Style(style.TextColor(k.Foreground))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}
