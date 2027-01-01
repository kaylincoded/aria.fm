package window

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/soloist"
	"aria.fm/internal/theme"
	"aria.fm/internal/webapi"
)

func init() { registerOverlay("soloist", (*Shell).soloistOverlay) }

func init() { registerOverlay("soloist-remove", (*Shell).soloistRemoveConfirm) }

// Setting up Soloist, the service's own player, for an account it lets play
// nothing here (aria.fm-hlxw.1). It has no TSX source: it is a new surface,
// built from the report dialog's parts, and PARITY.md says so. The order of
// the steps and the advice for a Soloist that is not in the list are
// Spotifast's (src/ui/soloist.rs, MIT, Copyright (c) 2026 Carmine Paolino).
//
// What it shows is App's stage, so closing it and coming back, or starting
// aria.fm again, finds the step it was at.

const soloistKeyURL = "https://developer.spotify.com/dashboard/soloist"

type soloistForm struct {
	// removing is that Remove was pressed and waits for a yes.
	removing bool
	open     bool
	st       app.SoloistState
	// key is what was typed, dropped as soon as it is handed over; again is
	// a failed setup going back to it, and wrong that it cannot be a key.
	key          string
	again, wrong bool
	// picked is the key that came from the clipboard by itself, and gave the
	// sum of the last one handed over, which is likely still on it.
	picked string
	gave   [sha256.Size]byte
	// unwatch stops the watch on the clipboard, nil while there is none.
	unwatch func()
	// hid is that it was closed while it waited to be picked.
	hid bool
	soloistWall
}

func soloistSetup(s *Shell) *soloistForm {
	return featureState(s, "soloist", func() *soloistForm { return &soloistForm{} })
}

// openSoloist opens the setup at the step it is at.
func (s *Shell) openSoloist() {
	f := soloistSetup(s)
	s.preferencesOpen = false
	*f = soloistForm{open: true, st: f.st, gave: f.gave, unwatch: f.unwatch, soloistWall: f.soloistWall}
	s.watchSoloistKey()
	s.loadSoloist()
}

// loadSoloist asks how far along it is, for what is made before it says.
func (s *Shell) loadSoloist() {
	f := soloistSetup(s)
	background(func() {
		st := s.b.Soloist()
		s.update(func() {
			f.st = st
			s.watchSoloistKey()
		})
	})
}

func (s *Shell) closeSoloist() {
	f := soloistSetup(s)
	if !f.open {
		return
	}
	skipped := f.step() == app.SoloistOff
	f.hid = f.step() == app.SoloistPairing
	f.open, f.key, f.picked, f.again, f.wrong = false, "", "", false, false
	s.watchSoloistKey()
	if skipped {
		background(func() { logQuiet("SkipSoloist", s.b.SkipSoloist()) })
	}
}

func (s *Shell) submitSoloistKey() {
	f := soloistSetup(s)
	key := f.key
	background(func() {
		err := s.b.SetUpSoloist(key)
		s.update(func() {
			if err != nil {
				f.wrong = true
				return
			}
			f.gave = sha256.Sum256([]byte(strings.TrimSpace(key)))
			f.key, f.picked, f.again, f.wrong = "", "", false, false
			s.watchSoloistKey()
		})
	})
}

// soloistKeyShape is what the keys look like (aria.fm-hlxw.18). The service
// doesn't promise it, so only the clipboard is held to it, where a miss costs
// a paste.
var soloistKeyShape = regexp.MustCompile(`^spak_[0-9A-Za-z]{32}$`)

// watchSoloistKey listens to the clipboard while the setup asks for the key,
// and at no other time.
func (s *Shell) watchSoloistKey() {
	f := soloistSetup(s)
	asks := f.open && f.st.Stage != "" && f.step() == app.SoloistOff
	switch {
	case !asks && f.unwatch != nil:
		f.unwatch()
		f.unwatch = nil
	case asks && f.unwatch == nil && s.clip != nil:
		var off func()
		off = s.clip.OnChanged(func() {
			s.update(func() {
				if soloistSetup(s) != f {
					off() // signed out since
					return
				}
				s.pickSoloistKey()
			})
		})
		f.unwatch = off
		s.pickSoloistKey()
	}
}

// pickSoloistKey fills in a key that was just copied. What was typed stays,
// unless it was no key, and one that was handed over doesn't come back: when
// the setup asks again, that is the one that was refused.
func (s *Shell) pickSoloistKey() {
	f := soloistSetup(s)
	if f.unwatch == nil {
		return
	}
	text := strings.TrimSpace(s.clip.Text())
	if !soloistKeyShape.MatchString(text) || sha256.Sum256([]byte(text)) == f.gave {
		return
	}
	if f.key != "" && f.key != f.picked && !f.wrong {
		return
	}
	f.key, f.picked, f.wrong = text, text, false
}

// pickedKey is whether the key in the field is the clipboard's, untouched.
func (f *soloistForm) pickedKey() bool { return f.picked != "" && f.key == f.picked }

// step is what the dialog shows: App's stage, or the key over a failure.
func (f *soloistForm) step() app.SoloistStage {
	if f.st.Stage == "" || f.st.Stage == app.SoloistFailed && (f.again || f.refused()) {
		return app.SoloistOff
	}
	return f.st.Stage
}

// refused is whether it failed for its key, which the key's step says.
func (f *soloistForm) refused() bool {
	return f.st.Stage == app.SoloistFailed && errors.Is(f.st.Err, soloist.ErrKeyRefused)
}

// soloistMoved takes in how far along it is. A key turns out to be refused
// when the listener picks Soloist in the service's app, so the setup comes
// back for another if it was closed.
func (s *Shell) soloistMoved(st app.SoloistState) {
	f := soloistSetup(s)
	was, wasRefused := f.st.Stage, f.refused()
	f.st = st
	s.watchSoloistKey()
	switch {
	case f.open:
	case f.refused() && !wasRefused:
		s.openSoloist()
	case st.Stage == app.SoloistOff:
		f.hid = false
	case st.Stage == app.SoloistPairing && was != st.Stage && !f.hid && !s.preferencesOpen:
		// Left at this step when aria.fm was last closed, or on the way to
		// it; Preferences has a row for it. One that was picked before is here
		// too, until it has signed in.
		background(func() {
			time.Sleep(soloistSignsIn)
			s.update(func() {
				if f.st.Stage == app.SoloistPairing && !f.open && !f.hid && !s.preferencesOpen {
					s.openSoloist()
				}
			})
		})
	}
}

// soloistSignsIn is how long one that was picked before has to sign in.
var soloistSignsIn = 5 * time.Second

// playFailed says why something didn't play. With no device to play on and
// Soloist not set up to the end, that is why, and waiting doesn't help.
func (s *Shell) playFailed(err error, prefix string) {
	f := soloistSetup(s)
	if errors.Is(err, webapi.ErrNoActiveDevice) {
		switch f.st.Stage {
		case app.SoloistGetting, app.SoloistStarting, app.SoloistPairing, app.SoloistFailed:
			s.openSoloist()
			return
		}
	}
	s.toast(formatError(err, prefix), toastError, "")
}

// soloistProblem is why it failed, for the listener.
func soloistProblem(err error) string {
	switch {
	case errors.Is(err, app.ErrSoloistDownload):
		return "Soloist couldn't be downloaded from Spotify. Check your connection and try again."
	case errors.Is(err, soloist.ErrExpired):
		return "This version of Soloist has expired, and Spotify had no newer one yet."
	case errors.Is(err, soloist.ErrInUse):
		return "Soloist is already running, left over from another aria.fm. Close that one, or restart your computer."
	}
	return "Soloist keeps stopping. Try again, or check that your key is still the one on Spotify's page."
}

func (s *Shell) soloistOverlay() {
	c := ui.Current()
	f := soloistSetup(s)
	k := &s.k
	fill := style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	ui.Show(s.when(func() bool { return f.open }), func() {
		ui.Overlay(func() {
			s.opened(underToasts)
			modal := ui.Box().Key("soloist-modal").Style(fill).Modal()
			s.modalKeys(modal)
			modal.Children(func() {
				scrim := ui.ButtonBase().Key("soloist-scrim").Style(fill).Label("Close Soloist setup").TabStop(false)
				backdropBlur(scrim, 8, s.modalScrim(0.75), 0)
				scrim.OnClick(s.act(s.closeSoloist))
				scrim.OverlayShortcut(0, ui.KeyEscape, s.act(s.closeSoloist))
				s.body(ui.Row()).Key("soloist-center").Style(fill, style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
					keepsPresses(ui.Column().Key("soloist")).Label("Set up Soloist").Style(
						style.Width(bind(s, func() float32 { return min(480, s.winW*0.9) })),
						style.MaxHeight(func() float32 { return c.Size().Get().Height * 0.9 }),
						style.Radius(rounded), style.Background(s.color(func() style.Color { return k.Card })),
						style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
						style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}),
						style.Overflow(style.Clip)).Children(func() {
						ui.DynamicOn(bind(s, f.step), func(at app.SoloistStage) { s.soloistStep(f, at) })
					})
				})
			})
		})
	})
}

func (s *Shell) soloistStep(f *soloistForm, at app.SoloistStage) {
	k := &s.k
	quiet := s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })
	say := func(words string) {
		textSM.on(ui.Text(words)).Style(style.LineHeight(1.5), style.TextColor(quiet))
	}
	title := map[app.SoloistStage]string{
		app.SoloistOff:      "Play music with Soloist",
		app.SoloistGetting:  "Downloading Soloist",
		app.SoloistStarting: "Starting Soloist",
		app.SoloistPairing:  "Choose Soloist in Spotify, once",
		app.SoloistReady:    "Soloist is ready",
		app.SoloistFailed:   "Soloist didn't start",
	}[at]
	ui.Row().Key("soloist-head").Style(style.NoShrink(true), style.Padding(14, 20, 14, 20), style.Gap(12), style.Align(style.Center), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text(title)).Style(style.Grow(1), style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
		s.glyphPad("soloist-close", "x", "Close Soloist setup", 16, 4, s.tokenAlpha(&k.MutedForeground, 0.8)).OnClick(s.act(s.closeSoloist))
	})
	ui.ScrollView().Key("soloist-body").Style(style.MinHeight(0), style.Padding(16, 20, 16, 20)).Children(func() {
		ui.Column().Style(style.Gap(16)).Children(func() {
			switch at {
			case app.SoloistOff:
				s.soloistKey(f, say)
			case app.SoloistGetting:
				say("Straight from Spotify, to this computer.")
				s.soloistBar(f)
			case app.SoloistStarting:
				say("This takes a few seconds.")
			case app.SoloistPairing:
				s.soloistPairing(f, say)
			case app.SoloistReady:
				say("Press play in aria.fm and Soloist plays it on this computer. You can close the Spotify app.")
				s.soloistWallUndo(f)
			case app.SoloistFailed:
				textSM.on(ui.Text(s.text(func() string { return soloistProblem(f.st.Err) }))).Style(style.LineHeight(1.5), style.TextColor(quiet))
			}
		})
	})
	ui.Row().Key("soloist-foot").Style(style.NoShrink(true), style.Padding(12, 20, 12, 20), style.Gap(8), style.Justify(style.End), style.Align(style.Center), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		no := func() bool { return false }
		plain := func(key, label string, fn func()) {
			b := ui.ButtonBase().Key(key).Style(style.Padding(6, 12, 6, 12)).Label(label)
			b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			b.OnClick(s.act(fn)).Children(func() { textXS.on(ui.Text(label)) })
		}
		switch at {
		case app.SoloistOff:
			plain("soloist-later", "Not now", s.closeSoloist)
			s.primaryButton("soloist-go", "Set up", textXS, roundFull, func() bool { return f.key == "" }).OnClick(s.act(s.submitSoloistKey))
		case app.SoloistReady:
			s.primaryButton("soloist-done", "Done", textXS, roundFull, no).AutoFocus().OnClick(s.act(s.closeSoloist))
		case app.SoloistFailed:
			plain("soloist-rekey", "Use a different key", func() {
				f.again = true
				s.watchSoloistKey()
			})
			s.primaryButton("soloist-retry", "Try again", textXS, roundFull, no).OnClick(s.act(func() { background(s.b.RetrySoloist) }))
		default:
			// It goes on without the dialog, and Preferences shows it.
			plain("soloist-hide", "Continue in the background", s.closeSoloist)
		}
	})
}

// soloistSay is one numbered step, with what belongs under it.
func (s *Shell) soloistSay(n int, words string, under func()) {
	k := &s.k
	ui.Row().Key(fmt.Sprint("step-", n)).Style(style.Gap(10), style.Align(style.Start)).Children(func() {
		textSM.on(ui.Text(fmt.Sprint(n, "."))).Style(style.NoShrink(true), style.Width(12), style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return k.Primary })))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
			textSM.on(ui.Text(words)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			if under != nil {
				under()
			}
		})
	})
}

func (s *Shell) soloistNote(words string) {
	k := &s.k
	textXS.on(ui.Text(words)).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
}

func (s *Shell) soloistKey(f *soloistForm, say func(string)) {
	k := &s.k
	say("Spotify doesn't let this account play music in aria.fm itself. Soloist, Spotify's own player, can play it instead, and you control it from aria.fm as usual.")
	s.soloistSay(1, "Get your Soloist key from Spotify. It's free with Premium.", func() {
		textSM.on(ui.Link("developer.spotify.com/dashboard/soloist", soloistKeyURL)).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
	})
	s.soloistSay(2, "Paste it here.", func() {
		in := ui.TextInputBase(fieldSignal(s, &f.key)).Placeholder("Soloist key").Password(true).OnSubmit(s.act(s.submitSoloistKey))
		s.dialogInput(textSM.on(in.Key("soloist-key-in").Label("Soloist key"))).AutoFocus()
		ui.Show(s.when(func() bool { return f.refused() && !f.wrong && !f.pickedKey() }), func() {
			textXS.on(ui.Text("Soloist couldn't sign in with that key. Make sure you copied all of it, then try again.")).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return k.Destructive })))
		})
		ui.Show(s.when(f.pickedKey), func() {
			textXS.on(ui.Text("Got it from your clipboard. Press Set up to go on.")).Style(style.TextColor(s.color(func() style.Color { return k.Success })))
		})
		ui.Show(s.when(func() bool { return f.wrong }), func() {
			textXS.on(ui.Text("That doesn't look like a Soloist key. Copy it again from Spotify's page.")).Style(style.TextColor(s.color(func() style.Color { return k.Destructive })))
		})
	})
	next := "Next, aria.fm downloads Soloist from Spotify, and you choose it once in the Spotify app."
	if !soloistSetup(s).st.Shaped {
		next += " The equalizer and mono audio don't work with Soloist on this computer."
	}
	s.soloistNote(next)
}

// soloistBar is the download, by its bytes.
func (s *Shell) soloistBar(f *soloistForm) {
	k := &s.k
	ui.Box().Key("soloist-bar").Style(style.Height(4), style.Radius(roundFull), style.Overflow(style.Clip), style.Background(s.color(func() style.Color { return k.Secondary }))).Children(func() {
		ui.Box().Style(style.Height(4), style.Radius(roundFull), style.Background(s.color(func() style.Color { return k.Primary })),
			style.Width(bind(s, func() float32 {
				if f.st.Total <= 0 {
					return 0
				}
				return (min(480, s.winW*0.9) - 42) * float32(f.st.Done) / float32(f.st.Total)
			})))
	})
	textXS.on(ui.Text(s.text(func() string {
		if f.st.Total <= 0 {
			return "Starting the download…"
		}
		return fmt.Sprintf("%.1f of %.1f MB", float64(f.st.Done)/1e6, float64(f.st.Total)/1e6)
	}))).Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
}

func (s *Shell) soloistPairing(f *soloistForm, say func(string)) {
	k := &s.k
	say("This signs Soloist in to your account. You only do it once.")
	// Only another device can choose it here, so the firewall comes first.
	phone := f.st.PhoneOnly
	where := "desktop app on this computer, signed in to the same account."
	if phone {
		where = "app on your phone or another computer. It has to be on the same network and signed in to the same account."
		s.soloistWallNotice(f)
	}
	s.soloistSay(1, "Open the Spotify "+where, nil)
	s.soloistSay(2, "Play any song there.", nil)
	s.soloistSay(3, "Open its list of devices and choose:", func() {
		textSM.on(ui.Text(s.text(func() string { return f.st.Device }))).Style(style.AlignSelf(style.Start), style.Padding(6, 10, 6, 10), style.Radius(roundSM),
			style.FontWeight(500), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.6) })), style.TextColor(s.color(func() style.Color { return k.Foreground })))
	})
	s.soloistNote("Music may start playing here when you do.")
	if !phone {
		s.soloistWallNotice(f)
	}
	s.soloistNote("Is everything in the list Unavailable? Turn off your VPN if you use one, then quit that app completely and open it again.")
	s.soloistNote("Still not there, or stuck connecting? Try a phone on the same Wi-Fi. A firewall or guest Wi-Fi can get in the way. If it's Unavailable there too, it may not be anything on your side: try again later.")
	textXS.on(ui.Text("Waiting for you to choose it…")).Style(style.TextColor(s.color(func() style.Color { return k.Primary })))
}

// soloistRow is Soloist in Preferences, for an account that needs it: how it
// stands, and setting it up or removing it.
func (s *Shell) soloistRow() {
	f := soloistSetup(s)
	s.loadSoloist()
	shown := s.when(func() bool { return f.st.Refused || f.st.Stage != "" && f.st.Stage != app.SoloistOff })
	ui.Show(shown, func() {
		// The row is made again as what it says changes: its label is
		// measured once.
		type row struct {
			stage     app.SoloistStage
			supported bool
			refused   bool
		}
		ui.DynamicOn(bind(s, func() row { return row{f.st.Stage, f.st.Supported, f.refused()} }), func(r row) {
			desc := map[app.SoloistStage]string{
				app.SoloistReady:    "Plays your music on this computer, as Spotify doesn't let this account play in aria.fm itself.",
				app.SoloistFailed:   "It didn't start.",
				app.SoloistGetting:  "Downloading from Spotify.",
				app.SoloistStarting: "Starting.",
				app.SoloistPairing:  "Waiting for you to choose it once in the Spotify app.",
			}[r.stage]
			if desc == "" {
				desc = "Spotify doesn't let this account play music in aria.fm. Its own player, Soloist, can."
			}
			if r.refused {
				desc = "It couldn't sign in with your key."
			}
			if !r.supported {
				desc = "Spotify doesn't let this account play music in aria.fm, and has no Soloist for this kind of computer."
			}
			s.prefsRow("soloist-row", "Soloist", desc, func() {
				no := func() bool { return false }
				ui.Row().Style(style.Gap(8)).Children(func() {
					if !r.supported {
						return
					}
					switch r.stage {
					case "", app.SoloistOff:
						s.prefsButton("soloist-setup", "plus", "Set up", no).OnClick(s.act(s.openSoloist))
						return
					case app.SoloistReady:
					default:
						s.prefsButton("soloist-continue", "chevron-right", "Continue", no).OnClick(s.act(s.openSoloist))
					}
					s.prefsButton("soloist-remove", "trash-2", "Remove", no).OnClick(s.act(func() { f.removing = true }))
				})
			})
		})
		s.prefsRule("soloist-rule")
	})
}

// soloistRemoveConfirm asks before Soloist goes, over Preferences: the music
// stops with it, and there is no way back but the whole setup
// (aria.fm-hlxw.10).
func (s *Shell) soloistRemoveConfirm() {
	k := &s.k
	f := soloistSetup(s)
	s.dialog(fieldSignal(s, &f.removing), "Remove Soloist", 400, func() {
		s.dialogTitle("Remove Soloist?")
		without := "Your account may not be able to play music on this computer without it."
		if f.st.Refused {
			without = "Your account can't play music on this computer without it."
		}
		textSM.on(ui.Text(without + " Your key and Soloist's sign-in are removed too, so you'd have to set it up again to get it back.")).
			Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		s.dialogButtons(&playlistOps{}, "Remove Soloist", "", func() bool { return false }, false,
			func() { f.removing = false },
			func() {
				f.removing = false
				background(s.b.RemoveSoloist)
			})
	})
}
