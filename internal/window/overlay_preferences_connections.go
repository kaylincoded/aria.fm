package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
)

// Preferences ▸ Connections (aria.fm-becq, aria.fm-o7x6): the services
// aria.fm tells about what it plays. Last.fm and ListenBrainz keep a public
// record of the listener's plays ("scrobbling"); Discord shows what is
// playing on their profile. The tab is new: the 0.8.x app had nothing like
// it, so it is built from the parts the other tabs use (prefsRow,
// toggleSwitch, prefsButton, dialogInput) and says each state plainly.

// listenBrainzSettingsURL is where a listener finds their user token.
const listenBrainzSettingsURL = "https://listenbrainz.org/settings/"

// connectionsForm is what the ListenBrainz form holds while the tab is
// open: kept outside the view so a status change that remakes the row does
// not lose what was typed.
type connectionsForm struct {
	token, server string
	ownServer     bool
	checking      bool
	err           string
	// lastfmBusy is a Last.fm sign-in being started; lastfmErr why one
	// could not be.
	lastfmBusy bool
	lastfmErr  string
	// backfill: a backlog being sent, or how many were.
	backfilling map[string]bool
}

func (s *Shell) connectionsForm() *connectionsForm {
	return featureState(s, "connections", func() *connectionsForm {
		return &connectionsForm{backfilling: map[string]bool{}}
	})
}

func fetchIntegrations(b Backend) (app.IntegrationsStatus, error) { return b.IntegrationsStatus(), nil }

// refreshIntegrations reads the status again behind the one in hand, so
// the tab does not blink while it is read.
func (s *Shell) refreshIntegrations() { renew(s, "integrations", fetchIntegrations) }

// integrations is the status as last read, and whether it has been.
func (s *Shell) integrations() (app.IntegrationsStatus, bool) {
	st, done, _ := load(s, "integrations", fetchIntegrations)
	return st, done
}

func (s *Shell) connectionsTab(p *prefs) {
	f := s.connectionsForm()
	f.err, f.lastfmErr = "", ""
	ui.Column().Style(style.Gap(16)).Children(func() {
		ui.DynamicOn(bind(s, func() bool { st, done := s.integrations(); return done && !st.Recording }), func(off bool) {
			if off {
				s.connectionsNote("history-off", "Keeping your listening history is off, so there are no plays to send. Turn it on in History.")
			}
		})
		ui.DynamicOn(bind(s, func() scrobbleView { return s.scrobbleViewOf(app.ServiceLastFM) }), func(v scrobbleView) {
			s.scrobbleSection(p, v)
		})
		s.prefsRule("conn-rule-1")
		ui.DynamicOn(bind(s, func() scrobbleView { return s.scrobbleViewOf(app.ServiceListenBrainz) }), func(v scrobbleView) {
			s.scrobbleSection(p, v)
		})
		s.connectionsNote("scrobble-rule", "A play is sent once you've heard half of it or four minutes, whichever comes first. Songs of 30 seconds or less aren't sent.")
		s.prefsRule("conn-rule-2")
		ui.DynamicOn(bind(s, func() presenceView { return s.presenceViewOf() }), func(v presenceView) {
			s.presenceSection(p, v)
		})
	})
}

// connectionsNote is a sentence under a section, in the tab's quiet ink.
func (s *Shell) connectionsNote(key, words string) {
	k := &s.k
	textXS.on(ui.Text(words).Key(key)).Style(style.LineHeight(1.625), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
}

// scrobbleView is one service's row as the status stands: everything it
// shows, so the row is made again only when what it shows changes.
type scrobbleView struct {
	service, name string
	loaded        bool
	available     bool
	linked        bool
	paused        bool
	connecting    bool
	authURL       string
	user, server  string
	waiting       int
	refused       int
	lastRefusal   string
	reconnect     bool
	retrying      bool
	lastError     string
	problem       string
	backfill      bool
	backfilling   bool
	formError     string
	checking      bool
	ownServer     bool
	starting      bool
}

func (s *Shell) scrobbleViewOf(service string) scrobbleView {
	f := s.connectionsForm()
	st, done := s.integrations()
	v := scrobbleView{service: service, loaded: done}
	src := st.LastFM
	v.name = "Last.fm"
	if service == app.ServiceListenBrainz {
		src, v.name = st.ListenBrainz, "ListenBrainz"
		v.formError, v.checking, v.ownServer = f.err, f.checking, f.ownServer
	} else {
		v.formError, v.starting = f.lastfmErr, f.lastfmBusy
	}
	v.available, v.linked, v.paused = src.Available, src.Linked, src.Paused
	v.connecting, v.authURL, v.user, v.server = src.Connecting, src.AuthURL, src.User, src.Server
	v.waiting, v.refused, v.lastRefusal = src.Waiting, src.Refused, src.LastRefusal
	v.reconnect, v.retrying, v.lastError, v.problem = src.NeedsReconnect, src.Retrying, src.LastError, src.Problem
	v.backfill, v.backfilling = src.BackfillOffered, f.backfilling[service]
	return v
}

// scrobbleSummary is the sentence under the service's name.
func scrobbleSummary(v scrobbleView) string {
	switch {
	case !v.loaded:
		return " "
	case !v.available:
		return "This build of aria.fm has no Last.fm key, so it can't connect to Last.fm."
	case v.connecting:
		return "Approve aria.fm on the Last.fm page in your browser. This updates by itself once you do."
	case !v.linked && v.service == app.ServiceLastFM:
		return "Send what you play to your Last.fm profile."
	case !v.linked:
		return "Send what you play to ListenBrainz, the open record of listening."
	case v.reconnect:
		return v.name + " stopped accepting aria.fm's sign-in. Connect again to keep sending your plays."
	}
	who := "Connected as " + v.user
	if v.user == "" {
		who = "Connected"
	}
	if v.server != "" {
		who += " on " + strings.TrimPrefix(strings.TrimPrefix(v.server, "https://"), "http://")
	}
	if v.paused {
		return who + ". Sending is off, and plays made meanwhile aren't sent later."
	}
	return who + "."
}

// scrobbleLines are the status lines under a linked service: what waits,
// what failed and why. Nothing to report is nothing.
func scrobbleLines(v scrobbleView) (lines []string, warn []bool) {
	add := func(s string, w bool) { lines, warn = append(lines, s), append(warn, w) }
	if v.problem != "" {
		add(v.problem, true)
	}
	if !v.linked {
		return lines, warn
	}
	if v.waiting > 0 {
		line := plural(v.waiting, "play") + " waiting to send."
		switch {
		case v.reconnect:
			line = plural(v.waiting, "play") + " will be sent once you connect again."
		case v.paused:
			line = plural(v.waiting, "play") + " will be sent when sending is back on."
		case v.retrying:
			line += " " + v.lastError
		}
		// Offline is a state, not a fault: only what needs the
		// listener is in the warning ink.
		add(line, v.reconnect)
	}
	if v.refused > 0 {
		line := plural(v.refused, "play") + " weren't accepted."
		if v.refused == 1 {
			line = "1 play wasn't accepted."
		}
		if v.lastRefusal != "" {
			line += " " + v.lastRefusal
		}
		add(line, true)
	}
	return lines, warn
}

func (s *Shell) scrobbleSection(p *prefs, v scrobbleView) {
	k := &s.k
	ui.Column().Key("conn-" + v.service).Style(style.Gap(10)).Children(func() {
		s.prefsRow(v.service, v.name, scrobbleSummary(v), func() { s.scrobbleControl(p, v) })
		lines, warn := scrobbleLines(v)
		for i, line := range lines {
			ink := &k.MutedForeground
			alpha := float32(0.8)
			if warn[i] {
				ink, alpha = &k.Destructive, 0.9
			}
			textXS.on(ui.Text(line).Key(v.service+"-line-"+itoa(i))).Style(style.LineHeight(1.5), style.TextColor(s.tokenAlpha(ink, alpha)))
		}
		if v.formError != "" {
			textXS.on(ui.Text(v.formError).Key(v.service+"-error")).Style(style.LineHeight(1.5), style.TextColor(s.tokenAlpha(&k.Destructive, 0.9)))
		}
		switch {
		case v.loaded && v.service == app.ServiceListenBrainz && !v.linked:
			s.listenBrainzForm(v)
		case v.connecting:
			ui.Row().Key(v.service+"-waiting").Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				s.prefsButton(v.service+"-reopen", "external-link", "Open the page again", func() bool { return false }).
					OnClick(s.act(func() { openLink(v.authURL) }))
				s.prefsButton(v.service+"-cancel", "x", "Cancel", func() bool { return false }).
					OnClick(s.act(func() { s.run("CancelLastFM", func() error { s.b.CancelLastFM(); return nil }) }))
			})
		case v.linked:
			if v.backfill && !v.reconnect {
				s.backfillOffer(v)
			}
			ui.Row().Key(v.service+"-actions").Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				if v.reconnect {
					s.reconnectButton(v)
				}
				s.prefsButton(v.service+"-disconnect", "log-out", "Disconnect", func() bool { return false }).
					OnClick(s.act(func() {
						name := v.service
						s.do("DisconnectScrobble", "Couldn't disconnect", func() error { return s.b.DisconnectScrobble(name) })
					}))
			})
		}
	})
}

// scrobbleControl is the row's right side: Connect before, the switch
// after. A build that cannot connect shows nothing to press.
func (s *Shell) scrobbleControl(p *prefs, v scrobbleView) {
	switch {
	case !v.loaded || !v.available || v.connecting:
	case v.linked && !v.reconnect:
		s.toggleSwitch(v.service+"-toggle", func() bool { return !v.paused }, "Send plays to "+v.name, func() {
			name, paused := v.service, !v.paused
			s.run("SetScrobblePaused", func() error {
				err := s.b.SetScrobblePaused(name, paused)
				s.update(s.refreshIntegrations)
				return err
			})
		})
	case v.service == app.ServiceLastFM && !v.linked:
		s.lastFMConnectButton(v, "Connect")
	}
}

func (s *Shell) reconnectButton(v scrobbleView) {
	if v.service == app.ServiceLastFM {
		s.lastFMConnectButton(v, "Connect again")
		return
	}
	// ListenBrainz: the token is pasted again, so the form comes back.
	s.prefsButton(v.service+"-reconnect", "log-in", "Connect again", func() bool { return false }).
		OnClick(s.act(func() {
			s.do("DisconnectScrobble", "Couldn't reset the connection", func() error { return s.b.DisconnectScrobble(app.ServiceListenBrainz) })
		}))
}

func (s *Shell) lastFMConnectButton(v scrobbleView, label string) {
	f := s.connectionsForm()
	s.prefsButtonOf(v.service+"-connect", "log-in", func() string {
		if v.starting {
			return "Opening Last.fm…"
		}
		return label
	}, func() bool { return v.starting }).OnClick(s.act(func() {
		if f.lastfmBusy {
			return
		}
		f.lastfmBusy, f.lastfmErr = true, ""
		background(func() {
			u, err := s.b.ConnectLastFM()
			s.update(func() {
				f.lastfmBusy = false
				s.refreshIntegrations()
				if err != nil {
					f.lastfmErr = formatError(err, "Couldn't connect to Last.fm")
					return
				}
				openLink(u)
			})
		})
	}))
}

// listenBrainzForm is the token field, its Connect, where to find the
// token and, asked for, a server of the listener's own.
func (s *Shell) listenBrainzForm(v scrobbleView) {
	f := s.connectionsForm()
	k := &s.k
	submit := func() {
		if f.checking || strings.TrimSpace(f.token) == "" {
			return
		}
		f.checking, f.err = true, ""
		token, server := strings.TrimSpace(f.token), ""
		if f.ownServer {
			server = strings.TrimSpace(f.server)
		}
		background(func() {
			_, err := s.b.ConnectListenBrainz(token, server)
			s.update(func() {
				f.checking = false
				if err != nil {
					f.err = formatError(err, "Couldn't connect to ListenBrainz")
					return
				}
				f.token = ""
				s.refreshIntegrations()
			})
		})
	}
	ui.Column().Key("lb-form").Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			text := ui.NewSignal(f.token)
			in := ui.TextInputBase(text).Placeholder("Paste your user token").Password(true)
			in.OnChange(s.act(func() { f.token = text.Peek() }))
			in.OnSubmit(s.act(submit))
			s.dialogInput(textSM.on(in.Key("lb-token").Label("ListenBrainz user token"))).
				Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(0))
			s.primaryButton("lb-connect", connectLabel(v.checking), textSM, rounded, func() bool {
				return f.checking || strings.TrimSpace(f.token) == ""
			}).Style(style.NoShrink(true)).OnClick(s.act(submit))
		})
		ui.Row().Style(style.Gap(4), style.Align(style.Baseline), style.Wrap(true)).Children(func() {
			textXS.on(ui.Text("Your token is on")).Style(style.TextColor(s.tokenAlpha(&k.MutedForeground, 0.7)))
			textXS.on(ui.Link("listenbrainz.org/settings", listenBrainzSettingsURL)).Style(style.TextColor(s.tokenOf(&k.Primary)))
			textXS.on(ui.Text("·")).Style(style.TextColor(s.tokenAlpha(&k.MutedForeground, 0.5)))
			own := ui.ButtonBase().Key("lb-own-server").Label("Use my own server")
			own.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.7), s.tokenOf(&k.Foreground)))
			own.OnClick(s.act(func() { f.ownServer = !f.ownServer }))
			own.Children(func() {
				textXS.on(ui.Text(map[bool]string{false: "Use my own server", true: "Use ListenBrainz's server"}[v.ownServer]))
			})
		})
		if v.ownServer {
			text := ui.NewSignal(f.server)
			in := ui.TextInputBase(text).Placeholder("https://listenbrainz.example.org")
			in.OnChange(s.act(func() { f.server = text.Peek() }))
			in.OnSubmit(s.act(submit))
			s.dialogInput(textSM.on(in.Key("lb-server").Label("ListenBrainz server address"))).Style(style.MinHeight(0))
		}
	})
}

func connectLabel(checking bool) string {
	if checking {
		return "Checking…"
	}
	return "Connect"
}

// backfillOffer asks, once, whether the plays from before the service was
// linked should go too, with the real count.
func (s *Shell) backfillOffer(v scrobbleView) {
	name := v.service
	count := bind(s, func() int {
		n, counted, err := load(s, "backlog:"+name, func(b Backend) (int, error) { return b.ScrobbleBacklog(name) })
		if !counted || err != nil {
			return 0
		}
		return n
	})
	f := s.connectionsForm()
	// Nothing earlier to send, or not counted yet: not worth a question.
	ui.DynamicOn(count, func(n int) {
		if n > 0 {
			s.backfillQuestion(v, f, n)
		}
	})
}

func (s *Shell) backfillQuestion(v scrobbleView, f *connectionsForm, n int) {
	k := &s.k
	name := v.service
	limit := ""
	if name == app.ServiceLastFM {
		limit = " Last.fm takes plays from the last 14 days."
	}
	ui.Row().Key(name+"-backfill").Style(style.Gap(12), style.Align(style.Center), style.Padding(10, 12, 10, 12), style.Radius(rounded),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.4) }))).Children(func() {
		textXS.on(ui.Text("Send "+plural(n, "earlier play")+" from before you connected?"+limit)).
			Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.LineHeight(1.5), style.TextColor(s.tokenAlpha(&k.Foreground, 0.85)))
		s.prefsButtonOf(name+"-backfill-send", "upload", func() string {
			if v.backfilling {
				return "Sending…"
			}
			return "Send"
		}, func() bool { return v.backfilling }).OnClick(s.act(func() {
			if f.backfilling[name] {
				return
			}
			f.backfilling[name] = true
			background(func() {
				sent, err := s.b.SendScrobbleBacklog(name)
				s.update(func() {
					f.backfilling[name] = false
					s.refreshIntegrations()
					s.forget("backlog:" + name)
					if err != nil {
						s.toast(formatError(err, "Couldn't queue the earlier plays"), toastError, "")
						return
					}
					s.toast(plural(sent, "earlier play")+" on the way to "+v.name+".", toastInfo, "")
				})
			})
		}))
		nb := ui.ButtonBase().Key(name + "-backfill-skip").Style(style.Padding(6, 8, 6, 8)).Label("Not now")
		nb.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.8), s.tokenOf(&k.Foreground)))
		nb.OnClick(s.act(func() {
			s.do("DismissScrobbleBacklog", "Couldn't save that", func() error { return s.b.DismissScrobbleBacklog(name) })
		}))
		nb.Children(func() { textXS.on(ui.Text("Not now")) })
	})
}

// presenceView is the Discord row as the status stands.
type presenceView struct {
	loaded, available, on bool
	state, user           string
}

func (s *Shell) presenceViewOf() presenceView {
	st, done := s.integrations()
	d := st.Discord
	return presenceView{loaded: done, available: d.Available, on: d.On, state: d.State, user: d.User}
}

func presenceSummary(v presenceView) string {
	if v.loaded && !v.available {
		return "This build of aria.fm has no Discord application, so it can't show on Discord."
	}
	if v.on {
		return "Your Discord profile shows the song, artist, cover and time left."
	}
	return "Your Discord profile shows the song, artist, cover and time left. Off at first: Discord may already show what you play through its own link to your music service."
}

func presenceLine(v presenceView) (string, bool) {
	if !v.on || !v.available {
		return "", false
	}
	switch v.state {
	case "showing":
		if v.user != "" {
			return "Showing on Discord as " + v.user + ".", false
		}
		return "Showing on Discord.", false
	case "refused":
		return "Discord didn't accept this build of aria.fm.", true
	}
	return "Waiting for Discord to open.", false
}

func (s *Shell) presenceSection(p *prefs, v presenceView) {
	k := &s.k
	ui.Column().Key("conn-discord").Style(style.Gap(10)).Children(func() {
		s.prefsRow("discord", "Show on Discord", presenceSummary(v), func() {
			if !v.loaded || !v.available {
				return
			}
			s.toggleSwitch("discord-toggle", func() bool { return v.on }, "Show on Discord", func() {
				on := !v.on
				s.run("SetDiscordPresence", func() error {
					err := s.b.SetDiscordPresence(on)
					s.update(s.refreshIntegrations)
					return err
				})
			})
		})
		if line, warn := presenceLine(v); line != "" {
			ink := &k.MutedForeground
			if warn {
				ink = &k.Destructive
			}
			textXS.on(ui.Text(line).Key("discord-line")).Style(style.LineHeight(1.5), style.TextColor(s.tokenAlpha(ink, 0.85)))
		}
	})
}
