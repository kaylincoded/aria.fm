package window

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
)

// Signing in with a Client ID the listener registered (aria.fm-gq6v). It has
// no TSX source: it is a new surface, built from the Soloist setup's parts,
// and PARITY.md says so. The steps are Spotifast's (src/ui/login.rs, MIT,
// Copyright (c) 2026 Carmine Paolino).
//
// It stands over the sign-in stage as well as the app, so the root makes it,
// and its state outlives the sign-out it begins with (sessionKeeps).

const (
	clientIDDashboard = "https://developer.spotify.com/dashboard/create"
	// clientIDRedirect is where the provider listens for the consent page
	// (auth.DefaultRedirectURI, which a test holds it to).
	clientIDRedirect = "http://127.0.0.1:8888/callback"
	// What the form asks for besides, so that nobody has to think one up.
	clientIDAppName  = "aria.fm"
	clientIDAppAbout = "My own copy of aria.fm, a desktop music player"
)

// clientIDCheck is the mark in the field.
type clientIDCheck int

const (
	clientIDUnasked clientIDCheck = iota
	clientIDNoAnswer
	clientIDAsking
	clientIDExists
	clientIDMissing
)

type clientIDForm struct {
	open bool
	// saved is the listener's own Client ID, "" while they use aria.fm's.
	saved, id string
	wrong     bool
	// copied is what was last copied from the steps, and picked that id
	// came from the clipboard by itself.
	copied      string
	copiedUntil time.Time
	picked      bool
	// check is what the service says of the id in the field, and checked the
	// id it was asked about.
	check   clientIDCheck
	checked string
	// seen is the clipboard as last read, and unwatch stops the watch on it.
	seen    string
	unwatch func()
	// waiting is a sign-in out in the browser, and try counts them, so one
	// given up on says nothing to the next.
	waiting bool
	try     int
	// done is how many of the browser's two consents are, for whichever
	// sign-in is out there.
	done  int
	fault error
}

func clientIDSetup(s *Shell) *clientIDForm {
	return featureState(s, "client-id", func() *clientIDForm { return &clientIDForm{} })
}

// loadClientID asks which Client ID is in use, for what is made before it
// says.
func (s *Shell) loadClientID() {
	f := clientIDSetup(s)
	background(func() {
		id := s.b.OwnClientID()
		s.update(func() { f.saved = id })
	})
}

// openClientID opens the setup, with the Client ID in use to correct.
func (s *Shell) openClientID() {
	f := clientIDSetup(s)
	s.preferencesOpen = false
	if f.unwatch != nil {
		f.unwatch()
	}
	*f = clientIDForm{open: true, saved: f.saved, id: f.saved, try: f.try}
	if s.clip != nil {
		f.unwatch = s.clip.OnChanged(func() { s.update(s.pickClientID) })
		s.pickClientID()
	}
	s.checkClientID()
	background(func() {
		id := s.b.OwnClientID()
		s.update(func() {
			f.saved = id
			if f.id == "" {
				f.id = id
			}
		})
	})
}

func (s *Shell) closeClientID() {
	s.cancelClientID()
	s.shutClientID()
}

// shutClientID takes the setup down, and with it the watch on the clipboard.
func (s *Shell) shutClientID() {
	f := clientIDSetup(s)
	f.open = false
	if f.unwatch != nil {
		f.unwatch()
		f.unwatch = nil
	}
}

// clipboardSource is the part of the system clipboard the setup listens to.
type clipboardSource interface {
	Text() string
	OnChanged(fn func()) (off func())
}

type systemClipboard struct{}

func (systemClipboard) OnChanged(fn func()) (off func()) { return mygo.Clipboard.OnChanged(fn) }

func (systemClipboard) Text() string {
	b, err := mygo.Clipboard.ReadFormat(transfer.Text)
	if err != nil {
		return ""
	}
	return string(b)
}

var clientIDShape = regexp.MustCompile(`^[0-9a-f]{32}$`)

// pickClientID fills in a Client ID that was just copied. It runs only while
// the steps are up, and keeps nothing that isn't one. The app's secret has
// the same shape and is on the same page, so what is in the field already
// stays, unless it is the one being changed or no app has it.
func (s *Shell) pickClientID() {
	f := clientIDSetup(s)
	if !f.open || f.waiting || s.clip == nil {
		return
	}
	text := strings.TrimSpace(s.clip.Text())
	if !clientIDShape.MatchString(text) || text == f.seen {
		return
	}
	f.seen = text
	if f.id != "" && f.id != f.saved && f.check != clientIDMissing || text == f.id {
		return
	}
	f.id, f.picked, f.wrong, f.fault = text, true, false, nil
	s.checkClientID()
}

// clientIDPause is how long a field that doesn't hold the usual 32 characters
// is left before it is asked about: it may still be being typed.
const clientIDPause = 700 * time.Millisecond

// checkClientID asks the service about the id in the field, once for each.
// It asks about any shape: the usual one isn't promised, so only the
// clipboard is held to it, where a miss costs a paste.
func (s *Shell) checkClientID() {
	f := clientIDSetup(s)
	id := strings.TrimSpace(f.id)
	if id == f.checked {
		return
	}
	f.checked, f.check = id, clientIDUnasked
	if id != f.seen {
		f.picked = false // changed since, so typed from here on
	}
	// What was said was said of another one.
	f.wrong, f.fault = false, nil
	switch {
	case id == "":
	case clientIDShape.MatchString(strings.ToLower(id)):
		s.askClientID(id)
	default:
		background(func() {
			time.Sleep(clientIDPause)
			s.update(func() {
				if f.open && f.checked == id {
					s.askClientID(id)
				}
			})
		})
	}
}

func (s *Shell) askClientID(id string) {
	f := clientIDSetup(s)
	f.check = clientIDAsking
	background(func() {
		known, err := s.b.CheckClientID(id)
		if err != nil {
			logQuiet("check a Client ID", err)
		}
		s.update(func() {
			switch {
			case f.checked != id:
			case err != nil:
				f.check = clientIDNoAnswer
			case known:
				f.check = clientIDExists
			default:
				f.check = clientIDMissing
			}
		})
	})
}

// clientIDSays is the line under the field: what stopped the last sign-in
// with the id in it, or else what the service says of it.
func (s *Shell) clientIDSays(f *clientIDForm) (line string, ink *style.Color) {
	k := &s.k
	id := strings.TrimSpace(f.id)
	missing := "That one doesn't work. Did you copy the client secret by mistake?"
	if n := utf8.RuneCountInString(id); n != 32 {
		missing = fmt.Sprintf("That doesn't look like a Client ID. They're usually 32 characters, and this is %d.", n)
	}
	switch {
	case f.wrong:
		return missing, &k.Destructive
	case f.fault != nil:
		line, _ = signInFaultCopy(f.fault)
		return line, &k.Destructive
	}
	switch f.check {
	case clientIDAsking:
		return "Checking…", &k.MutedForeground
	case clientIDExists:
		if f.picked && id == f.seen {
			return "Got it from your clipboard. You're ready to sign in.", &k.Success
		}
		return "Looks good. You're ready to sign in.", &k.Success
	case clientIDMissing:
		return missing, &k.Destructive
	case clientIDNoAnswer:
		return "aria.fm couldn't check this one, but you can still try signing in.", &k.MutedForeground
	}
	return "", nil
}

// clientIDMark is the check's mark, at the end of the field.
func (s *Shell) clientIDMark(f *clientIDForm) {
	k := &s.k
	ui.Row().Key("client-id-mark").PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(12), style.Align(style.Center)).Children(func() {
		// One the service knows and still refuses is not a good one.
		refused := func() bool {
			return errors.Is(f.fault, app.ErrNotRegistered) || errors.Is(f.fault, app.ErrNeedsPremium)
		}
		type at struct {
			check   clientIDCheck
			refused bool
		}
		ui.DynamicOn(bind(s, func() at { return at{f.check, refused()} }), func(is at) {
			mark := func(label, glyph string, ink *style.Color) {
				ui.Box().Label(label).Children(func() {
					ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return *ink })))
				})
			}
			if is.refused {
				mark("Spotify refuses this Client ID", "x", &k.Destructive)
				return
			}
			switch is.check {
			case clientIDAsking:
				ui.Box().Label("Checking the Client ID").Children(func() { loaderSpin(14, ui.Untrack(func() style.Color { return k.MutedForeground })) })
			case clientIDExists:
				mark("Client ID found", "check", &k.Success)
			case clientIDMissing:
				mark("Not a Client ID", "x", &k.Destructive)
			}
		})
	})
}

// cancelClientID gives up on the browser and goes back to the steps.
func (s *Shell) cancelClientID() {
	f := clientIDSetup(s)
	if !f.waiting {
		return
	}
	f.waiting, s.conn.busy = false, false
	f.try++
	background(s.b.CancelSignIn)
}

// signInWithClientID signs in with id. Nothing offers aria.fm's own: the
// service lets five accounts at most through it.
func (s *Shell) signInWithClientID(id string) {
	f := clientIDSetup(s)
	f.try++
	try := f.try
	f.waiting, f.wrong, f.fault, f.done = true, false, nil, 0
	s.conn.busy, s.conn.signInFault = true, nil
	background(func() {
		err := s.b.SignInWithClientID(id)
		in, saved := s.b.IsSignedIn(), s.b.OwnClientID()
		if err != nil {
			logQuiet("sign-in with a Client ID", err)
		}
		s.update(func() {
			if f.try != try {
				return
			}
			f.waiting, s.conn.busy = false, false
			f.saved = saved
			s.acct.signedIn = in
			switch {
			case err == nil:
				s.shutClientID()
				s.acct.signedIn = true
			case errors.Is(err, app.ErrClientID):
				f.wrong = true
			case !errors.Is(err, app.ErrSignInCanceled):
				f.fault = err
			}
		})
	})
}

func (s *Shell) clientIDOverlay() {
	c := ui.Current()
	f := clientIDSetup(s)
	k := &s.k
	fill := style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	ui.Show(s.when(func() bool { return f.open }), func() {
		ui.Overlay(func() {
			s.opened(underToasts)
			modal := ui.Box().Key("client-id-modal").Style(fill).Modal()
			s.modalKeys(modal)
			modal.Children(func() {
				scrim := ui.ButtonBase().Key("client-id-scrim").Style(fill).Label("Close Client ID setup").TabStop(false)
				backdropBlur(scrim, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
				scrim.OverlayShortcut(0, ui.KeyEscape, s.act(s.closeClientID))
				s.body(ui.Row()).Key("client-id-center").Style(fill, style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
					keepsPresses(ui.Column().Key("client-id")).Label("Set up a Client ID").Style(
						style.Width(bind(s, func() float32 { return min(480, s.winW*0.9) })),
						style.MaxHeight(func() float32 { return c.Size().Get().Height * 0.9 }),
						style.Radius(rounded), style.Background(s.color(func() style.Color { return k.Card })),
						style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
						style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}),
						style.Overflow(style.Clip)).Children(func() {
						ui.DynamicOn(bind(s, func() bool { return f.waiting }), func(waiting bool) { s.clientIDStep(f, waiting) })
					})
				})
			})
		})
	})
}

func (s *Shell) clientIDStep(f *clientIDForm, waiting bool) {
	k := &s.k
	title := "Register aria.fm with Spotify"
	if waiting {
		title = "Finish in your browser"
	}
	ui.Row().Key("client-id-head").Style(style.NoShrink(true), style.Padding(14, 20, 14, 20), style.Gap(12), style.Align(style.Center), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text(title)).Style(style.Grow(1), style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
		s.glyphPad("client-id-close", "x", "Close Client ID setup", 16, 4, s.tokenAlpha(&k.MutedForeground, 0.8)).OnClick(s.act(s.closeClientID))
	})
	ui.ScrollView().Key("client-id-body").Style(style.MinHeight(0), style.Padding(16, 20, 16, 20)).Children(func() {
		ui.Column().Style(style.Gap(16)).Children(func() {
			if waiting {
				s.clientIDWaiting(f)
			} else {
				s.clientIDSteps(f)
			}
		})
	})
	ui.Row().Key("client-id-foot").Style(style.NoShrink(true), style.Padding(12, 20, 12, 20), style.Gap(8), style.Justify(style.End), style.Align(style.Center), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		plain := func(key, label string, fn func()) {
			b := ui.ButtonBase().Key(key).Style(style.Padding(6, 12, 6, 12)).Label(label)
			b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			b.OnClick(s.act(fn)).Children(func() { textXS.on(ui.Text(label)) })
		}
		if waiting {
			plain("client-id-cancel", "Go back", s.cancelClientID)
			return
		}
		plain("client-id-later", "Not now", s.closeClientID)
		s.primaryButton("client-id-go", "Sign in", textXS, roundFull, func() bool { return f.id == "" }).OnClick(s.act(func() { s.signInWithClientID(f.id) }))
	})
}

func (s *Shell) clientIDSteps(f *clientIDForm) {
	k := &s.k
	textSM.on(ui.Text("Spotify lets only a few accounts share one app's registration, so you make your own. It takes a few minutes, and you do it once. You need Spotify Premium: a Free account gets a Client ID too, but Spotify won't let it work.")).
		Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
	// First, for whoever has one: the steps below are only for making it.
	ui.Column().Style(style.Gap(6)).Children(func() {
		textSM.on(ui.Text("Already have a Client ID? Paste it here.")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
		ui.Watch(bind(s, func() string { return f.id }), func(_, _ string) { s.checkClientID() })
		// The input is made in the box, which is what the mark is placed in.
		ui.Box().Style(style.Position(style.Relative)).Children(func() {
			in := ui.TextInputBase(fieldSignal(s, &f.id)).Placeholder("Client ID").OnSubmit(s.act(func() {
				if f.id != "" {
					s.signInWithClientID(f.id)
				}
			}))
			s.dialogInput(textSM.on(in.Key("client-id-in").Label("Client ID"))).Style(style.Padding(8, 38, 8, 12))
			s.clientIDMark(f)
		})
		type said struct {
			line string
			ink  *style.Color
		}
		ui.DynamicOn(bind(s, func() said { line, ink := s.clientIDSays(f); return said{line, ink} }), func(is said) {
			if is.line == "" {
				return
			}
			textXS.on(ui.Text(is.line)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return *is.ink })))
		})
	})
	textSM.on(ui.Text("Don't have one? Make it here:")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
	s.soloistSay(1, "Open Spotify's form, with the account you listen on.", func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				textSM.on(ui.Link("developer.spotify.com/dashboard/create", clientIDDashboard)).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
			})
			s.clientIDCopyButton(f, "link", clientIDDashboard)
		})
	})
	s.soloistSay(2, "Paste these in:", func() {
		s.clientIDCopy(f, "App name", clientIDAppName)
		s.clientIDCopy(f, "App description", clientIDAppAbout)
		s.clientIDCopy(f, "Redirect URIs", clientIDRedirect)
	})
	s.soloistSay(3, "Accept the terms and save. The rest can stay empty.", nil)
	s.soloistSay(4, "Copy the Client ID it gives you, then come back. aria.fm fills it in for you. Leave the client secret where it is.", nil)
	// Changing it, over a sign-in that works.
	ui.Show(s.when(func() bool { return s.acct.signedIn && s.blockedState() == "" }), func() {
		s.soloistNote("Signing in with a different Client ID signs you out first.")
	})
	s.soloistNote("Spotify wants a verified email address first. If it says your account is not ready, wait a few minutes and try again. You can close aria.fm and come back.")
	// Seen on a real Premium account: everything worked but the sound.
	s.soloistNote("This opens your library in aria.fm. Whether your account can play music here is up to Spotify. If it can't, aria.fm tells you what else you can do.")
}

// clientIDCopy is one of the form's fields: its name there, what goes in it,
// and a button that copies that.
func (s *Shell) clientIDCopy(f *clientIDForm, field, value string) {
	k := &s.k
	ui.Row().Key("client-id-field-"+field).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(1)).Children(func() {
			textPx(11).on(ui.Text(field)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
			textXS.on(ui.Text(value)).Style(style.TextColor(s.color(func() style.Color { return k.Foreground }))).Selectable()
		})
		s.clientIDCopyButton(f, field, value)
	})
}

// clientIDCopyButton copies value, and says so for a moment.
func (s *Shell) clientIDCopyButton(f *clientIDForm, field, value string) {
	k := &s.k
	b := ui.ButtonBase().Style(style.NoShrink(true), style.Padding(4, 12, 4, 12), style.Radius(roundFull), style.BorderWidth(1)).Label("Copy " + field)
	b.Style(s.themed(func() style.Attr {
		return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.85)), style.BorderColor(k.Border),
			style.Hover(style.TextColor(k.Foreground), style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.6)), style.Background(theme.WithAlpha(k.Foreground, 0.05))))
	}))
	c := ui.Current()
	b.OnClick(s.act(func() {
		f.copied = field
		s.copyFor(c, value, &f.copiedUntil)
	}))
	b.Children(func() {
		textXS.on(ui.Text(s.text(func() string {
			if f.copied == field && f.copiedUntil.After(s.now) {
				return "Copied"
			}
			return "Copy"
		})))
	})
}

func (s *Shell) clientIDWaiting(f *clientIDForm) {
	k := &s.k
	say := func(words string) {
		textSM.on(ui.Text(words)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
	}
	s.signInSteps()
	say("Spotify asks you to agree twice, in the same tab: once for your library and once for playback.")
	say("Check that the page names the account you registered with. If it doesn't, choose “Not you?” there.")
	s.soloistNote("Does the page show an error instead? “Invalid client” means the Client ID is wrong. “Invalid redirect URI” means the address in your app isn't exactly the one in step 2. Go back, fix it and try again.")
	textXS.on(ui.Text("Waiting for you to agree…")).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
}

// signInSteps is the browser's two consents, ticked off as they are given:
// the header of the pages it shows between them (the provider's pages.go).
func (s *Shell) signInSteps() {
	f := clientIDSetup(s)
	k := &s.k
	ui.DynamicOn(bind(s, func() int { return f.done }), func(done int) {
		said := "Step 1 of 2: library"
		if done > 0 {
			said = "Step 2 of 2: playback"
		}
		ui.Row().Key("sign-in-steps").Label(said).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			for i, name := range []string{"Library", "Playback"} {
				if i > 0 {
					ui.Box().Style(style.Width(24), style.Height(1), style.Background(s.color(func() style.Color {
						if done >= i {
							return k.Primary
						}
						return k.Border
					})))
				}
				ui.Row().Style(style.Width(18), style.Height(18), style.Radius(roundFull), style.BorderWidth(1), style.Justify(style.Center), style.Align(style.Center),
					style.BorderColor(s.color(func() style.Color {
						if i <= done {
							return k.Primary
						}
						return k.Border
					})), style.Background(s.color(func() style.Color {
						if i < done {
							return k.Primary
						}
						return style.Color{}
					}))).Children(func() {
					if i < done {
						ui.Icon(icon("check")).Style(style.FontSize(11), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
						return
					}
					textPx(10.5).on(ui.Text(strconv.Itoa(i + 1))).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
				})
				textXS.on(ui.Text(name)).Style(style.TextColor(s.color(func() style.Color {
					if i <= done {
						return k.Foreground
					}
					return theme.WithAlpha(k.MutedForeground, 0.8)
				})))
			}
		})
	})
}

// clientIDLink is the line under the sign-in button: the way back to the
// setup once there is a Client ID, which the button itself starts at until
// there is. While a sign-in is out in the browser it has the steps instead,
// and the way back from a page that was closed.
func (s *Shell) clientIDLink() {
	f := clientIDSetup(s)
	k := &s.k
	s.loadClientID()
	ui.Show(s.when(func() bool { return s.conn.busy }), func() {
		ui.Row().Key("sign-in-progress").Style(style.Height(18), style.Margin(8, 0, 0, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
			s.signInSteps()
			c := ui.ButtonBase().Key("sign-in-cancel").Label("Cancel sign-in")
			c.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) }, func() style.Color { return k.Foreground }))
			c.OnClick(s.act(func() { background(s.b.CancelSignIn) })).Children(func() { textXS.on(ui.Text("Cancel")).Style(style.Underline(true)) })
		})
	}, func() {
		// Its height is there before the Client ID is known, so the button
		// over it stays put.
		ui.Row().Key("client-id-line").Style(style.Height(18), style.Margin(8, 0, 0, 0)).Children(func() {
			ui.Show(s.when(func() bool { return f.saved != "" }), func() {
				const label = "Change your Client ID"
				b := ui.ButtonBase().Key("client-id-open").Label(label)
				b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) }, func() style.Color { return k.Foreground }))
				b.OnClick(s.act(s.openClientID)).Children(func() {
					textXS.on(ui.Text(label)).Style(style.LineHeight(1.5), style.Underline(true))
				})
			})
		})
	})
}
