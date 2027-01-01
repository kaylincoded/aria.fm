package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"aria.fm/internal/discord"
	"aria.fm/internal/history"
	"aria.fm/internal/scrobble"
	"aria.fm/internal/scrobble/lastfm"
	"aria.fm/internal/scrobble/listenbrainz"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The integrations tell services outside aria.fm what the listener plays:
// Last.fm and ListenBrainz scrobbling (aria.fm-becq) and Discord Rich
// Presence (aria.fm-o7x6). Scrobbling reads the play log's tracker, so it
// keeps no record of its own; what it holds is only what is still owed.

// The services, by the names the window and the settings use.
const (
	ServiceLastFM       = "lastfm"
	ServiceListenBrainz = "listenbrainz"
)

// Keyring names of the services' credentials (secretstore's core secrets).
const (
	secretLastFM       = "lastfm-session"
	secretListenBrainz = "listenbrainz-token"
)

// lastfmPoll is how often the sign-in asks whether the listener approved
// the token in the browser, and lastfmPatience how long it waits. Last.fm's
// tokens last an hour.
var (
	lastfmPoll     = 3 * time.Second
	lastfmPatience = 15 * time.Minute
)

// secretKeeper is where the credentials live: the system keyring, or a map
// in tests.
type secretKeeper interface {
	Get(name string) (string, bool, error)
	Set(name, value string) error
	Delete(name string) error
}

type keyringSecrets struct{}

func (keyringSecrets) Get(n string) (string, bool, error) { return secretstore.GetCore(n) }
func (keyringSecrets) Set(n, v string) error              { return secretstore.SetCore(n, v) }
func (keyringSecrets) Delete(n string) error              { return secretstore.DeleteCore(n) }

// integrationsState is App's part for the integrations. intMu guards it.
type integrationsState struct {
	intMu    sync.Mutex
	intReady bool
	// scrobbling is false where plays must not leave the machine: a rig or
	// a development run with its own play log.
	scrobbling bool
	secrets    secretKeeper
	lastfm     *scrobbleLink
	lb         *scrobbleLink
	watcher    scrobble.Watcher
	presence   *discord.Presence
	// acts runs the integrations' work in order, beside the playback poll.
	acts      chan func()
	intCancel context.CancelFunc

	// The Last.fm sign-in waiting on the browser: its approval page and
	// a generation that a cancel or a new attempt moves on.
	lastfmAuthURL string
	lastfmGen     int
	lastfmProblem string

	// newLastFM and newListenBrainz make the clients; tests point them at
	// fake servers.
	newLastFM       func(key, secret string) *lastfm.Client
	newListenBrainz func(server, token string) *listenbrainz.Client
}

// scrobbleLink is one scrobbling service: its client, outbox and sender.
type scrobbleLink struct {
	name    string
	sender  *scrobble.Sender
	box     *scrobble.Outbox
	lf      *lastfm.Client
	lbc     *listenbrainz.Client
	problem string // the outbox could not be opened as it was
}

// ConnectIntegrations sets the integrations up: outboxes in dir, the
// credentials from the keyring, a sender per service and the Discord
// presence. scrobble is false where plays must not be sent anywhere. A
// function, not a method: it is the host's wiring, done once by
// internal/boot.
func ConnectIntegrations(a *App, dir string, scrobbling bool) {
	connectIntegrations(a, dir, scrobbling, keyringSecrets{})
}

func connectIntegrations(a *App, dir string, scrobbling bool, secrets secretKeeper) {
	ctx, cancel := context.WithCancel(context.Background())
	a.intMu.Lock()
	defer a.intMu.Unlock()
	a.intReady, a.scrobbling, a.secrets, a.intCancel = true, scrobbling, secrets, cancel
	acts := make(chan func(), 64)
	a.acts = acts
	if a.newLastFM == nil {
		a.newLastFM = lastfm.New
	}
	if a.newListenBrainz == nil {
		a.newListenBrainz = func(server, token string) *listenbrainz.Client {
			return listenbrainz.New(server, token, version)
		}
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case f := <-acts:
				f()
			}
		}
	}()
	cfg := a.integrationSettings()

	key, secret, _ := lastfm.Credentials()
	lf := a.newLastFM(key, secret)
	lf.UserAgent = "aria.fm/" + version
	a.lastfm = a.openLink(ctx, ServiceLastFM, outboxPath(dir, ServiceLastFM), lf, cfg.LastFM)
	a.lastfm.lf = lf

	lbc := a.newListenBrainz(cfg.ListenBrainz.Server, "")
	a.lb = a.openLink(ctx, ServiceListenBrainz, outboxPath(dir, ServiceListenBrainz), lbc, cfg.ListenBrainz)
	a.lb.lbc = lbc

	// The keyring may wait on the desktop's secret service: read it beside
	// startup, and start sending once the credentials are in.
	go a.loadScrobbleSecrets()

	if id, ok := discord.ClientID(); ok {
		p := discord.NewPresence(id)
		p.OnChange = a.integrationsChanged
		p.Log = func(msg string, args ...any) { discordLog.Info(msg, args...) }
		p.SetEnabled(cfg.DiscordPresence)
		p.Start()
		a.presence = p
	}
}

// outboxPath is where a service's outbox file lives, "" (memory only) when
// there is no data directory.
func outboxPath(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "scrobble-"+name+".json")
}

func (a *App) openLink(ctx context.Context, name, path string, svc scrobble.Service, cfg settings.ScrobbleSettings) *scrobbleLink {
	box, err := scrobble.OpenOutbox(path)
	l := &scrobbleLink{name: name, box: box}
	if err != nil {
		scrobbleLog.Error("the outbox could not be read", "service", name, "err", err)
		if box == nil {
			// Unreadable directory: keep listens in memory this run, and say so.
			box, _ = scrobble.OpenOutbox("")
			l.box = box
			l.problem = "Plays waiting to send can't be saved on this computer, so they'll be lost if aria.fm quits before they go."
		} else {
			l.problem = "The list of plays waiting to send couldn't be read and was set aside."
		}
	}
	if path == "" {
		l.problem = "Plays waiting to send can't be saved on this computer, so they'll be lost if aria.fm quits before they go."
	}
	s := scrobble.NewSender(svc, l.box)
	s.OnChange = a.integrationsChanged
	s.Log = func(msg string, args ...any) { scrobbleLog.Info(msg, args...) }
	// Held until the credentials are read: a sender with none would only
	// fail and back off.
	s.SetPaused(true)
	l.sender = s
	go s.Run(ctx)
	return l
}

// loadScrobbleSecrets reads both services' credentials and starts sending.
func (a *App) loadScrobbleSecrets() {
	a.intMu.Lock()
	secrets, lf, lb := a.secrets, a.lastfm, a.lb
	a.intMu.Unlock()
	cfg := a.integrationSettings()
	if sk, ok, err := secrets.Get(secretLastFM); err != nil {
		scrobbleLog.Warn("the Last.fm sign-in could not be read from the keyring", "err", err)
	} else if ok {
		a.intMu.Lock()
		lf.lf.SessionKey = sk
		a.intMu.Unlock()
	}
	if tok, ok, err := secrets.Get(secretListenBrainz); err != nil {
		scrobbleLog.Warn("the ListenBrainz token could not be read from the keyring", "err", err)
	} else if ok {
		a.intMu.Lock()
		lb.lbc.Token = tok
		a.intMu.Unlock()
	}
	lf.sender.SetPaused(!a.linkLive(ServiceLastFM, cfg.LastFM))
	lb.sender.SetPaused(!a.linkLive(ServiceListenBrainz, cfg.ListenBrainz))
	a.integrationsChanged()
}

// linkLive reports whether the service is linked, has its credentials and
// is turned on.
func (a *App) linkLive(name string, cfg settings.ScrobbleSettings) bool {
	a.intMu.Lock()
	defer a.intMu.Unlock()
	return a.linkedLocked(name) && !cfg.Paused
}

func (a *App) linkedLocked(name string) bool {
	switch name {
	case ServiceLastFM:
		return a.lastfm != nil && a.lastfm.lf.SessionKey != ""
	case ServiceListenBrainz:
		return a.lb != nil && a.lb.lbc.Token != ""
	}
	return false
}

func (a *App) integrationSettings() settings.IntegrationsSettings {
	if a.settings == nil {
		return settings.IntegrationsSettings{}
	}
	return a.settings.Get().Integrations
}

func (a *App) integrationsChanged() { a.emitEvent(IntegrationsChanged{}) }

// closeIntegrations clears Discord and stops the senders, as aria.fm quits.
// The outboxes are already on disk.
func (a *App) closeIntegrations() {
	// What the play log's last play queued is written before the
	// integrations stop: a barrier through the same goroutine.
	done := make(chan struct{})
	a.act(func() { close(done) })
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	a.intMu.Lock()
	p, cancel := a.presence, a.intCancel
	a.lastfmGen++
	a.intMu.Unlock()
	if p != nil {
		p.Stop()
	}
	if cancel != nil {
		cancel()
	}
}

// act runs f on the integrations' own goroutine, in order.
func (a *App) act(f func()) {
	a.intMu.Lock()
	acts := a.acts
	a.intMu.Unlock()
	if acts == nil {
		return
	}
	select {
	case acts <- f:
	default:
		scrobbleLog.Warn("the integrations are behind; an update was dropped")
	}
}

// listenOf is a play as the scrobbling services take it.
func listenOf(p history.Play) scrobble.Listen {
	l := scrobble.Listen{
		Key:         scrobble.KeyOf(p.TrackRef, p.PlayedAtMs),
		Track:       p.TrackName,
		Album:       p.AlbumName,
		DurationMs:  p.DurationMs,
		StartedAtMs: p.PlayedAtMs,
		TrackRef:    p.TrackRef,
		ShareURL:    webapi.ShareURL(p.TrackRef),
		ISRC:        p.ISRC,
	}
	for _, ar := range p.Artists {
		l.Artists = append(l.Artists, ar.Name)
	}
	return l
}

// scrobbleObserve follows the play in progress after each observation. It
// runs with historyMu held, so the sending is handed to act.
func (a *App) scrobbleObserve() {
	if a.playTracker == nil {
		return
	}
	p, playing, ok := a.playTracker.Current()
	if !ok || p.TrackName == "" {
		return
	}
	a.intMu.Lock()
	if !a.intReady || !a.scrobbling {
		a.intMu.Unlock()
		return
	}
	l := listenOf(p)
	announce, counts := a.watcher.Observe(l, p.MsPlayed, playing)
	a.intMu.Unlock()
	if announce {
		a.act(func() { a.eachLive(func(lk *scrobbleLink) { lk.sender.Announce(l) }) })
	}
	if counts {
		a.act(func() { a.queueListen(l) })
	}
}

// scrobbleFinished takes a play as it ends, which may meet the rule only
// with its last seconds. It runs with historyMu held.
func (a *App) scrobbleFinished(p history.Play) {
	a.intMu.Lock()
	if !a.intReady || !a.scrobbling || p.TrackName == "" {
		a.intMu.Unlock()
		return
	}
	l := listenOf(p)
	counts := a.watcher.Finished(l, p.MsPlayed)
	a.intMu.Unlock()
	if counts {
		a.act(func() { a.queueListen(l) })
	}
}

func (a *App) queueListen(l scrobble.Listen) {
	a.eachLive(func(lk *scrobbleLink) {
		if err := lk.sender.Queue(l); err != nil {
			scrobbleLog.Error("a play could not be queued", "service", lk.name, "track", l.Track, "err", err)
		}
	})
}

// eachLive runs f for every service linked and turned on.
func (a *App) eachLive(f func(*scrobbleLink)) {
	cfg := a.integrationSettings()
	a.intMu.Lock()
	var live []*scrobbleLink
	if a.linkedLocked(ServiceLastFM) && !cfg.LastFM.Paused {
		live = append(live, a.lastfm)
	}
	if a.linkedLocked(ServiceListenBrainz) && !cfg.ListenBrainz.Paused {
		live = append(live, a.lb)
	}
	a.intMu.Unlock()
	for _, l := range live {
		f(l)
	}
}

// ScrobbleStatus is one scrobbling service as Preferences shows it.
type ScrobbleStatus struct {
	// Available is that this build can reach the service at all (Last.fm
	// needs an API key linked into the build).
	Available bool
	// Linked is that the listener connected an account, User.
	Linked bool
	User   string
	Paused bool
	// Connecting is the Last.fm sign-in waiting for approval at AuthURL.
	Connecting bool
	AuthURL    string
	// Waiting plays are queued; Refused were turned down, LastRefusal why.
	Waiting     int
	Refused     int
	LastRefusal string
	// NeedsReconnect: the service stopped accepting the sign-in.
	NeedsReconnect bool
	// Retrying: the last try failed (LastError says why) and another is due.
	Retrying     bool
	LastError    string
	LastSentAtMs int64
	// Server is ListenBrainz's address when it is not ListenBrainz's own.
	Server string
	// Problem is anything else the listener should know.
	Problem string
	// Backlog is how many earlier plays a backfill would send; zero when
	// there are none or it was already offered.
	BackfillOffered bool
}

// PresenceStatus is the Discord presence as Preferences shows it.
type PresenceStatus struct {
	// Available is that this build has a Discord application.
	Available bool
	On        bool
	// State: "off", "waiting" (Discord isn't open), "showing", "refused".
	State string
	User  string
}

// IntegrationsStatus is every integration at once.
type IntegrationsStatus struct {
	LastFM       ScrobbleStatus
	ListenBrainz ScrobbleStatus
	Discord      PresenceStatus
	// Recording is that plays are being recorded, which scrobbling reads.
	Recording bool
}

// IntegrationsStatus answers Preferences.
func (a *App) IntegrationsStatus() IntegrationsStatus {
	cfg := a.integrationSettings()
	out := IntegrationsStatus{Recording: a.HistoryEnabled() && a.scrobblingOn()}
	_, _, haveKey := lastfm.Credentials()
	out.LastFM = a.scrobbleStatus(ServiceLastFM)
	out.LastFM.Available = haveKey
	out.ListenBrainz = a.scrobbleStatus(ServiceListenBrainz)
	out.ListenBrainz.Available = true
	if cfg.ListenBrainz.Server != "" && listenbrainz.NormalizeServer(cfg.ListenBrainz.Server) != listenbrainz.DefaultServer {
		out.ListenBrainz.Server = listenbrainz.NormalizeServer(cfg.ListenBrainz.Server)
	}
	_, haveApp := discord.ClientID()
	out.Discord = PresenceStatus{Available: haveApp, On: cfg.DiscordPresence, State: "off"}
	a.intMu.Lock()
	p := a.presence
	a.intMu.Unlock()
	if p != nil && cfg.DiscordPresence {
		st := p.Status()
		out.Discord.User = st.User
		switch st.State {
		case discord.Waiting, discord.Off:
			out.Discord.State = "waiting"
		case discord.Showing:
			out.Discord.State = "showing"
		case discord.Refused:
			out.Discord.State = "refused"
		}
	}
	return out
}

func (a *App) scrobblingOn() bool {
	a.intMu.Lock()
	defer a.intMu.Unlock()
	return a.scrobbling
}

// scrobbleStatus reads a service's sign-in and its settings under one hold of
// intMu, as linking and unlinking write them: a status is from before the
// change or after it, never linked with no name.
func (a *App) scrobbleStatus(name string) ScrobbleStatus {
	a.intMu.Lock()
	lk, cfg := a.lastfm, a.integrationSettings().LastFM
	if name == ServiceListenBrainz {
		lk, cfg = a.lb, a.integrationSettings().ListenBrainz
	}
	if lk == nil {
		a.intMu.Unlock()
		return ScrobbleStatus{}
	}
	st := ScrobbleStatus{Linked: a.linkedLocked(name), User: cfg.User, Paused: cfg.Paused, Problem: lk.problem}
	if name == ServiceLastFM {
		st.Connecting = a.lastfmAuthURL != ""
		st.AuthURL = a.lastfmAuthURL
		if a.lastfmProblem != "" {
			st.Problem = a.lastfmProblem
		}
	}
	a.intMu.Unlock()
	ss := lk.sender.Status()
	st.Waiting, st.Refused, st.LastRefusal = ss.Waiting, ss.Refused, ss.LastRefusal
	st.NeedsReconnect, st.Retrying, st.LastError = ss.NeedsAuth, ss.Retrying, ss.LastError
	if !ss.LastSentAt.IsZero() {
		st.LastSentAtMs = ss.LastSentAt.UnixMilli()
	}
	st.BackfillOffered = st.Linked && !cfg.BackfillDone && cfg.LinkedAtMs > 0
	return st
}

func (a *App) link(name string) (*scrobbleLink, error) {
	a.intMu.Lock()
	defer a.intMu.Unlock()
	if !a.intReady {
		return nil, errors.New("scrobbling isn't available in this run")
	}
	if name == ServiceListenBrainz {
		return a.lb, nil
	}
	if name == ServiceLastFM {
		return a.lastfm, nil
	}
	return nil, fmt.Errorf("no service %q", name)
}

// ConnectLastFM starts the Last.fm sign-in and returns the page where the
// listener approves it, which the window opens. aria.fm then asks Last.fm
// every few seconds until it is approved, and the status follows.
func (a *App) ConnectLastFM() (string, error) {
	lk, err := a.link(ServiceLastFM)
	if err != nil {
		return "", err
	}
	if _, _, ok := lastfm.Credentials(); !ok {
		return "", errors.New("this build of aria.fm has no Last.fm key")
	}
	tok, err := lk.lf.Token()
	if err != nil {
		return "", fmt.Errorf("couldn't reach Last.fm: %w", err)
	}
	url := lk.lf.AuthURL(tok)
	a.intMu.Lock()
	a.lastfmGen++
	gen := a.lastfmGen
	a.lastfmAuthURL, a.lastfmProblem = url, ""
	a.intMu.Unlock()
	a.integrationsChanged()
	go a.awaitLastFM(lk, tok, gen)
	return url, nil
}

// awaitLastFM asks for the session until the listener approves, gives up,
// or the attempt is cancelled.
func (a *App) awaitLastFM(lk *scrobbleLink, tok string, gen int) {
	current := func() bool {
		a.intMu.Lock()
		defer a.intMu.Unlock()
		return a.lastfmGen == gen
	}
	finish := func(problem string) {
		a.intMu.Lock()
		if a.lastfmGen == gen {
			a.lastfmAuthURL, a.lastfmProblem = "", problem
		}
		a.intMu.Unlock()
		a.integrationsChanged()
	}
	deadline := a.now().Add(lastfmPatience)
	for current() {
		time.Sleep(lastfmPoll)
		if !current() {
			return
		}
		key, user, err := lk.lf.Session(tok)
		switch {
		case err == nil:
			if err := a.secrets.Set(secretLastFM, key); err != nil {
				scrobbleLog.Error("the Last.fm sign-in could not be saved", "err", err)
				finish("Connected, but the system keyring wouldn't keep the sign-in, so it would be lost when aria.fm quits. Check that your keyring is unlocked and connect again.")
				return
			}
			a.intMu.Lock()
			if a.lastfmGen != gen {
				a.intMu.Unlock()
				return
			}
			lk.lf.SessionKey = key
			a.lastfmAuthURL, a.lastfmProblem = "", ""
			a.recordLinkedLocked(ServiceLastFM, user, "")
			a.intMu.Unlock()
			a.startSending(lk)
			scrobbleLog.Info("Last.fm connected", "user", user)
			return
		case errors.Is(err, lastfm.ErrNotApproved):
		case errors.Is(err, lastfm.ErrTokenExpired):
			finish("The approval page expired. Connect again to get a new one.")
			return
		default:
			scrobbleLog.Info("waiting for Last.fm approval", "err", err)
		}
		if a.now().After(deadline) {
			finish("Nothing was approved in time. Connect again when you're ready.")
			return
		}
	}
}

// CancelLastFM stops waiting for the browser.
func (a *App) CancelLastFM() {
	a.intMu.Lock()
	a.lastfmGen++
	a.lastfmAuthURL, a.lastfmProblem = "", ""
	a.intMu.Unlock()
	a.integrationsChanged()
}

// recordLinkedLocked records the account linked, under the hold of intMu that
// gives the service its credentials.
func (a *App) recordLinkedLocked(name, user, server string) {
	now := a.now().UnixMilli()
	_ = a.updateSettings(func(s *settings.Settings) {
		c := &s.Integrations.LastFM
		if name == ServiceListenBrainz {
			c = &s.Integrations.ListenBrainz
			c.Server = server
		}
		relink := c.User == user && c.LinkedAtMs > 0
		c.User, c.Paused = user, false
		if !relink {
			c.LinkedAtMs, c.BackfillDone = now, false
		}
	})
}

// startSending has a service just linked send what waits.
func (a *App) startSending(lk *scrobbleLink) {
	lk.sender.Authorized()
	lk.sender.SetPaused(false)
	a.integrationsChanged()
}

// ConnectListenBrainz checks token against server ("" for ListenBrainz's
// own), and links the account it belongs to, whose name it returns.
func (a *App) ConnectListenBrainz(token, server string) (string, error) {
	lk, err := a.link(ServiceListenBrainz)
	if err != nil {
		return "", err
	}
	if server != "" && !listenbrainz.ValidServer(server) {
		return "", errors.New("that server address doesn't look right")
	}
	a.intMu.Lock()
	probe := a.newListenBrainz(server, token)
	a.intMu.Unlock()
	user, err := probe.Validate()
	switch {
	case errors.Is(err, listenbrainz.ErrBadToken):
		return "", errors.New("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings")
	case err != nil:
		return "", fmt.Errorf("couldn't reach ListenBrainz: %w", err)
	}
	if err := a.secrets.Set(secretListenBrainz, probe.Token); err != nil {
		return "", fmt.Errorf("the system keyring wouldn't keep the token: %w", err)
	}
	keep := ""
	if probe.Server != listenbrainz.DefaultServer {
		keep = probe.Server
	}
	a.intMu.Lock()
	lk.lbc.Server, lk.lbc.Token = probe.Server, probe.Token
	a.recordLinkedLocked(ServiceListenBrainz, user, keep)
	a.intMu.Unlock()
	a.startSending(lk)
	scrobbleLog.Info("ListenBrainz connected", "user", user, "server", probe.Server)
	return user, nil
}

// DisconnectScrobble unlinks a service: its credentials leave the keyring
// and what was waiting to send is let go.
func (a *App) DisconnectScrobble(name string) error {
	lk, err := a.link(name)
	if err != nil {
		return err
	}
	secret := secretLastFM
	if name == ServiceListenBrainz {
		secret = secretListenBrainz
	}
	if err := a.secrets.Delete(secret); err != nil {
		return fmt.Errorf("the system keyring wouldn't remove the sign-in: %w", err)
	}
	a.intMu.Lock()
	if lk.lf != nil {
		lk.lf.SessionKey = ""
		a.lastfmGen++
		a.lastfmAuthURL, a.lastfmProblem = "", ""
	}
	if lk.lbc != nil {
		lk.lbc.Token = ""
	}
	err = a.updateSettings(func(s *settings.Settings) {
		if name == ServiceListenBrainz {
			s.Integrations.ListenBrainz = settings.ScrobbleSettings{}
		} else {
			s.Integrations.LastFM = settings.ScrobbleSettings{}
		}
	})
	a.intMu.Unlock()
	lk.sender.SetPaused(true)
	lk.sender.Authorized() // forget a refused sign-in with the sign-in
	_ = lk.box.Clear()
	a.integrationsChanged()
	return err
}

// SetScrobblePaused turns sending to a linked service off or on. Plays
// made while it is off are not sent later.
func (a *App) SetScrobblePaused(name string, paused bool) error {
	lk, err := a.link(name)
	if err != nil {
		return err
	}
	err = a.updateSettings(func(s *settings.Settings) {
		if name == ServiceListenBrainz {
			s.Integrations.ListenBrainz.Paused = paused
		} else {
			s.Integrations.LastFM.Paused = paused
		}
	})
	if err != nil {
		return err
	}
	a.intMu.Lock()
	linked := a.linkedLocked(name)
	a.intMu.Unlock()
	lk.sender.SetPaused(paused || !linked)
	return nil
}

// backlog is the plays from before the service was linked that it would
// take, oldest first.
func (a *App) backlog(name string) ([]scrobble.Listen, error) {
	cfg := a.integrationSettings().LastFM
	oldest := 14 * 24 * time.Hour
	if name == ServiceListenBrainz {
		cfg, oldest = a.integrationSettings().ListenBrainz, 0
	}
	if cfg.LinkedAtMs == 0 {
		return nil, nil
	}
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	q := history.Query{Filter: history.Filter{ToMs: cfg.LinkedAtMs, MinMsPlayed: scrobble.CapMs / 16}, Limit: 500}
	if oldest > 0 {
		// A margin inside the limit: a play right at its edge would be
		// refused by the time it is sent.
		q.FromMs = a.now().Add(-oldest + time.Hour).UnixMilli()
	}
	var out []scrobble.Listen
	for {
		plays, next, more, err := h.Find(q)
		if err != nil {
			return nil, err
		}
		for _, p := range plays {
			if scrobble.Counts(p.DurationMs, p.MsPlayed) {
				out = append(out, listenOf(p))
			}
		}
		if !more {
			break
		}
		q.After = next
	}
	slices.Reverse(out) // Find reads newest first
	return out, nil
}

// ScrobbleBacklog is how many earlier plays a backfill would send.
func (a *App) ScrobbleBacklog(name string) (int, error) {
	ls, err := a.backlog(name)
	return len(ls), err
}

// SendScrobbleBacklog queues the earlier plays, once, and returns how many.
func (a *App) SendScrobbleBacklog(name string) (int, error) {
	lk, err := a.link(name)
	if err != nil {
		return 0, err
	}
	ls, err := a.backlog(name)
	if err != nil {
		return 0, err
	}
	if err := lk.sender.Queue(ls...); err != nil {
		return 0, err
	}
	return len(ls), a.DismissScrobbleBacklog(name)
}

// DismissScrobbleBacklog stops offering the backfill.
func (a *App) DismissScrobbleBacklog(name string) error {
	err := a.updateSettings(func(s *settings.Settings) {
		if name == ServiceListenBrainz {
			s.Integrations.ListenBrainz.BackfillDone = true
		} else {
			s.Integrations.LastFM.BackfillDone = true
		}
	})
	a.integrationsChanged()
	return err
}

// SetDiscordPresence turns the Discord presence on or off.
func (a *App) SetDiscordPresence(on bool) error {
	if err := a.updateSettings(func(s *settings.Settings) { s.Integrations.DiscordPresence = on }); err != nil {
		return err
	}
	a.intMu.Lock()
	p := a.presence
	a.intMu.Unlock()
	if p != nil {
		p.SetEnabled(on)
	}
	a.integrationsChanged()
	return nil
}

// presenceObserve shows Discord a playback snapshot: the track while it
// plays, nothing while paused or between tracks.
func (a *App) presenceObserve(ps *types.PlaybackState) {
	a.intMu.Lock()
	p := a.presence
	a.intMu.Unlock()
	if p == nil {
		return
	}
	if ps == nil || !ps.IsPlaying || ps.Item == nil || ps.Item.IsEpisode() {
		p.Set(nil)
		return
	}
	it := ps.Item
	names := make([]string, 0, len(it.Artists))
	for _, ar := range it.Artists {
		names = append(names, ar.Name)
	}
	cover := ""
	if len(it.Album.Images) > 0 {
		cover = it.Album.Images[0].URL
	}
	p.Set(discord.Listening(it.Name, scrobble.Listen{Artists: names}.Artist(), it.Album.Name, cover,
		int64(it.DurationMs), int64(ps.ProgressMs), a.now()))
}
