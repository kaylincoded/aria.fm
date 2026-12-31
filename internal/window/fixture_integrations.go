package window

import (
	"errors"
	"strings"
	"sync"

	"aria.fm/app"
)

// The fixture's scrobbling services and Discord presence (aria.fm-becq,
// aria.fm-o7x6): a status the tests set and the calls move, as the live
// app's would. A fixture made with no state starts with both services
// reachable and nothing linked, and no Discord application.

type fixtureIntegrations struct {
	mu      sync.Mutex
	st      app.IntegrationsStatus
	backlog map[string]int
}

func (f *fixture) integ() *fixtureIntegrations {
	f.integOnce.Do(func() {
		fi := &fixtureIntegrations{backlog: map[string]int{}}
		fi.st.Recording = true
		fi.st.LastFM.Available = true
		fi.st.ListenBrainz.Available = true
		f.integState = fi
	})
	return f.integState
}

// setIntegrations replaces the fixture's status (tests).
func (f *fixture) setIntegrations(fn func(st *app.IntegrationsStatus)) {
	fi := f.integ()
	fi.mu.Lock()
	fn(&fi.st)
	fi.mu.Unlock()
}

func (f *fixture) IntegrationsStatus() app.IntegrationsStatus {
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	return fi.st
}

func (f *fixture) ConnectLastFM() (string, error) {
	f.record("ConnectLastFM")
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	if !fi.st.LastFM.Available {
		return "", errors.New("this build of aria.fm has no Last.fm key")
	}
	fi.st.LastFM.Connecting = true
	fi.st.LastFM.AuthURL = "https://www.last.fm/api/auth/?api_key=k&token=t"
	return fi.st.LastFM.AuthURL, nil
}

func (f *fixture) CancelLastFM() {
	f.record("CancelLastFM")
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	fi.st.LastFM.Connecting, fi.st.LastFM.AuthURL = false, ""
}

func (f *fixture) ConnectListenBrainz(token, server string) (string, error) {
	f.record("ConnectListenBrainz:" + token + ":" + server)
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	if strings.TrimSpace(token) != "good-token" {
		return "", errors.New("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings")
	}
	fi.st.ListenBrainz = app.ScrobbleStatus{Available: true, Linked: true, User: "lbuser", Server: server, BackfillOffered: fi.backlog[app.ServiceListenBrainz] > 0}
	return "lbuser", nil
}

func (f *fixture) DisconnectScrobble(service string) error {
	f.record("DisconnectScrobble:" + service)
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	if service == app.ServiceLastFM {
		fi.st.LastFM = app.ScrobbleStatus{Available: fi.st.LastFM.Available}
	} else {
		fi.st.ListenBrainz = app.ScrobbleStatus{Available: true}
	}
	return nil
}

func (f *fixture) SetScrobblePaused(service string, paused bool) error {
	f.record("SetScrobblePaused:" + service)
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	if service == app.ServiceLastFM {
		fi.st.LastFM.Paused = paused
	} else {
		fi.st.ListenBrainz.Paused = paused
	}
	return nil
}

func (f *fixture) ScrobbleBacklog(service string) (int, error) {
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	return fi.backlog[service], nil
}

func (f *fixture) SendScrobbleBacklog(service string) (int, error) {
	f.record("SendScrobbleBacklog:" + service)
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	n := fi.backlog[service]
	fi.backlog[service] = 0
	f.dismissLocked(fi, service)
	return n, nil
}

func (f *fixture) DismissScrobbleBacklog(service string) error {
	f.record("DismissScrobbleBacklog:" + service)
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	f.dismissLocked(fi, service)
	return nil
}

func (f *fixture) dismissLocked(fi *fixtureIntegrations, service string) {
	if service == app.ServiceLastFM {
		fi.st.LastFM.BackfillOffered = false
	} else {
		fi.st.ListenBrainz.BackfillOffered = false
	}
}

func (f *fixture) SetDiscordPresence(on bool) error {
	f.record("SetDiscordPresence")
	fi := f.integ()
	fi.mu.Lock()
	defer fi.mu.Unlock()
	fi.st.Discord.On = on
	if on {
		fi.st.Discord.State = "waiting"
	} else {
		fi.st.Discord.State = "off"
	}
	return nil
}
