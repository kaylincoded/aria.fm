package window

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// aria.fm-becq, aria.fm-o7x6: Preferences ▸ Connections.

// connectionsPrefs opens Preferences on Connections with the fixture's
// integrations set by setup first.
func connectionsPrefs(t *testing.T, w int, setup func(f *fixture)) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, 800, false)
	f := s.b.(*fixture)
	if setup != nil {
		setup(f)
	}
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	tap(t, tt, "Connections")
	settle(tt)
	return s, tt, calls
}

// refreshed is the app's IntegrationsChanged arriving: the tab reads again.
func refreshed(s *Shell, tt *ui.Tester) {
	poke(s, s.refreshIntegrations)
	settle(tt)
}

func linkedBoth(f *fixture) {
	f.setIntegrations(func(st *app.IntegrationsStatus) {
		st.LastFM = app.ScrobbleStatus{Available: true, Linked: true, User: "fmlistener"}
		st.ListenBrainz = app.ScrobbleStatus{Available: true, Linked: true, User: "lbuser"}
		st.Discord = app.PresenceStatus{Available: true, On: true, State: "showing", User: "Listener"}
	})
}

// Every state, for the eye, at both widths.
func TestConnectionsShots(t *testing.T) {
	states := []struct {
		name  string
		setup func(f *fixture)
	}{
		{"not-connected", func(f *fixture) {
			f.setIntegrations(func(st *app.IntegrationsStatus) {
				st.Discord = app.PresenceStatus{Available: true, State: "off"}
			})
		}},
		{"no-keys", func(f *fixture) {
			f.setIntegrations(func(st *app.IntegrationsStatus) { st.LastFM.Available = false })
		}},
		{"connecting", func(f *fixture) {
			f.setIntegrations(func(st *app.IntegrationsStatus) {
				st.LastFM.Connecting, st.LastFM.AuthURL = true, "https://www.last.fm/api/auth/?token=t"
				st.Discord = app.PresenceStatus{Available: true, On: true, State: "waiting"}
			})
		}},
		{"connected", func(f *fixture) {
			linkedBoth(f)
			f.integ().backlog[app.ServiceLastFM] = 37
			f.setIntegrations(func(st *app.IntegrationsStatus) {
				st.LastFM.BackfillOffered = true
				st.ListenBrainz.Server = "https://lb.example.org"
			})
		}},
		{"offline-queue", func(f *fixture) {
			linkedBoth(f)
			f.setIntegrations(func(st *app.IntegrationsStatus) {
				st.LastFM.Waiting, st.LastFM.Retrying = 12, true
				st.LastFM.LastError = "Can't reach it right now. Trying again shortly."
				st.ListenBrainz.Waiting, st.ListenBrainz.Paused = 3, true
			})
		}},
		{"error", func(f *fixture) {
			linkedBoth(f)
			f.setIntegrations(func(st *app.IntegrationsStatus) {
				st.LastFM.NeedsReconnect, st.LastFM.Waiting = true, 4
				st.LastFM.LastError = "Connect again to keep sending your plays."
				st.ListenBrainz.Refused, st.ListenBrainz.LastRefusal = 2, "ListenBrainz turned it down: invalid listen."
				st.Discord.State = "refused"
				st.Recording = false
			})
		}},
	}
	for _, w := range []int{1280, 420} {
		for _, st := range states {
			_, tt, _ := connectionsPrefs(t, w, st.setup)
			shot(t, tt, "prefs-connections-"+st.name+"-"+strconv.Itoa(w))
		}
	}
}

func TestConnectionsNotConnectedOffersEachWayIn(t *testing.T) {
	_, tt, _ := connectionsPrefs(t, 1280, func(f *fixture) {
		f.setIntegrations(func(st *app.IntegrationsStatus) { st.Discord = app.PresenceStatus{Available: true, State: "off"} })
	})
	for _, want := range []string{"Last.fm", "Send what you play to your Last.fm profile.", "ListenBrainz",
		"Your token is on", "Show on Discord", "A play is sent once you've heard half of it or four minutes, whichever comes first. Songs of 30 seconds or less aren't sent."} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	if tt.HasText("Disconnect") {
		t.Error("nothing linked, yet a Disconnect shows")
	}
	if tt.HasText("Showing on Discord") || tt.HasText("Waiting for Discord") {
		t.Error("the presence is off, yet it reports a state")
	}
}

// A build with no key shows no button to press: it says why instead.
func TestConnectionsWithoutKeysHaveNoDeadButtons(t *testing.T) {
	_, tt, _ := connectionsPrefs(t, 1280, func(f *fixture) {
		f.setIntegrations(func(st *app.IntegrationsStatus) { st.LastFM.Available = false })
	})
	if !tt.HasText("This build of aria.fm has no Last.fm key, so it can't connect to Last.fm.") {
		t.Fatalf("no word on the missing key: %q", tt.Texts())
	}
	if !tt.HasText("This build of aria.fm has no Discord application, so it can't show on Discord.") {
		t.Fatalf("no word on the missing application: %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("Connect"); ok && tt.HasExactText("Connect") {
		// ListenBrainz's own Connect is allowed; Last.fm's would sit in its row.
		r, _ := tt.Find("Last.fm")
		for _, a := range tt.AccessAll() {
			if a.Name == "Connect" && a.Bounds.Y < r.Y+40 && a.Bounds.Y > r.Y-10 {
				t.Fatal("Last.fm with no key still offers Connect")
			}
		}
	}
	if _, ok := tt.AccessNamed("Show on Discord"); ok {
		for _, a := range tt.AccessAll() {
			if a.Name == "Show on Discord" && a.Role == ui.RoleButton {
				t.Fatal("Discord with no application still offers its switch")
			}
		}
	}
}

func TestConnectingLastFMOpensTheBrowserAndWaits(t *testing.T) {
	var opened []string
	prev := openLink
	openLink = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openLink = prev })
	s, tt, calls := connectionsPrefs(t, 1280, nil)
	called(calls)
	r, ok := tt.Find("Send what you play to your Last.fm profile.")
	if !ok {
		t.Fatal("no Last.fm row")
	}
	clickRowButton(t, tt, r, "Connect")
	settle(tt)
	refreshed(s, tt)
	if !slices.Contains(called(calls), "ConnectLastFM") {
		t.Fatal("Connect did not start the sign-in")
	}
	if len(opened) != 1 || !strings.Contains(opened[0], "last.fm/api/auth") {
		t.Fatalf("opened %v", opened)
	}
	if !tt.HasText("Approve aria.fm on the Last.fm page in your browser. This updates by itself once you do.") {
		t.Fatalf("no waiting state: %q", tt.Texts())
	}
	tap(t, tt, "Open the page again")
	if len(opened) != 2 {
		t.Fatalf("Open the page again opened %v", opened)
	}
	tap(t, tt, "Cancel")
	settle(tt)
	refreshed(s, tt)
	if !tt.HasText("Send what you play to your Last.fm profile.") {
		t.Fatalf("Cancel did not go back: %q", tt.Texts())
	}
}

// clickRowButton presses the button labeled label whose box is level with
// the row r (several rows have a Connect).
func clickRowButton(t *testing.T, tt *ui.Tester, r ui.Rect, label string) {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Name == label && a.Bounds.Y < r.Y+r.H+8 && a.Bounds.Y+a.Bounds.H > r.Y-24 {
			tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			return
		}
	}
	t.Fatalf("no %q beside the row at %v", label, r)
}

func TestListenBrainzTokenIsCheckedAndAWrongOneSaidPlainly(t *testing.T) {
	s, tt, calls := connectionsPrefs(t, 1280, nil)
	called(calls)
	if err := tt.Focus("ListenBrainz user token"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wrong")
	settle(tt)
	tapLast(t, tt, "Connect")
	settle(tt)
	if !tt.HasText("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings") {
		t.Fatalf("a wrong token was not said: %q", tt.Texts())
	}
	// The field kept what was typed, to be corrected.
	if err := tt.Focus("ListenBrainz user token"); err != nil {
		t.Fatal(err)
	}
	for range len("wrong") {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("good-token")
	settle(tt)
	tapLast(t, tt, "Connect")
	settle(tt)
	refreshed(s, tt)
	if !tt.HasText("Connected as lbuser.") {
		t.Fatalf("not connected: %q", tt.Texts())
	}
	if tt.HasText("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings") {
		t.Fatal("the old error stayed after connecting")
	}
	got := called(calls)
	if !slices.Contains(got, "ConnectListenBrainz:good-token:") {
		t.Fatalf("calls %v", got)
	}
}

// tapLast clicks the last element labeled label: ListenBrainz's Connect
// sits below Last.fm's.
func tapLast(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var hit *ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Name == label {
			a := a
			hit = &a
		}
	}
	if hit == nil {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: hit.Bounds.X + hit.Bounds.W/2, Y: hit.Bounds.Y + hit.Bounds.H/2})
}

func TestListenBrainzOwnServerIsSent(t *testing.T) {
	_, tt, calls := connectionsPrefs(t, 1280, nil)
	called(calls)
	tap(t, tt, "Use my own server")
	settle(tt)
	if err := tt.Focus("ListenBrainz server address"); err != nil {
		t.Fatalf("no server field: %v", err)
	}
	tt.Type("https://lb.example.org")
	if err := tt.Focus("ListenBrainz user token"); err != nil {
		t.Fatal(err)
	}
	tt.Type("good-token")
	settle(tt)
	tapLast(t, tt, "Connect")
	settle(tt)
	if got := called(calls); !slices.Contains(got, "ConnectListenBrainz:good-token:https://lb.example.org") {
		t.Fatalf("calls %v", got)
	}
}

func TestConnectedServiceShowsQueueAndTurnsOff(t *testing.T) {
	s, tt, calls := connectionsPrefs(t, 1280, func(f *fixture) {
		linkedBoth(f)
		f.setIntegrations(func(st *app.IntegrationsStatus) {
			st.LastFM.Waiting, st.LastFM.Retrying = 12, true
			st.LastFM.LastError = "Can't reach it right now. Trying again shortly."
		})
	})
	for _, want := range []string{"Connected as fmlistener.", "12 plays waiting to send. Can't reach it right now. Trying again shortly.",
		"Connected as lbuser.", "Showing on Discord as Listener."} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	called(calls)
	clickToggle(t, tt, 1280, "Last.fm")
	settle(tt)
	refreshed(s, tt)
	if got := called(calls); !slices.Contains(got, "SetScrobblePaused:lastfm") {
		t.Fatalf("calls %v", got)
	}
	if !tt.HasText("Connected as fmlistener. Sending is off, and plays made meanwhile aren't sent later.") {
		t.Fatalf("paused not said: %q", tt.Texts())
	}
}

func TestRefusedSignInAsksToConnectAgain(t *testing.T) {
	_, tt, _ := connectionsPrefs(t, 1280, func(f *fixture) {
		linkedBoth(f)
		f.setIntegrations(func(st *app.IntegrationsStatus) {
			st.LastFM.NeedsReconnect, st.LastFM.Waiting = true, 4
		})
	})
	for _, want := range []string{"Last.fm stopped accepting aria.fm's sign-in. Connect again to keep sending your plays.",
		"4 plays will be sent once you connect again.", "Connect again"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
}

func TestBackfillOfferSaysTheRealCountAndSends(t *testing.T) {
	s, tt, calls := connectionsPrefs(t, 1280, func(f *fixture) {
		linkedBoth(f)
		f.integ().backlog[app.ServiceLastFM] = 37
		f.setIntegrations(func(st *app.IntegrationsStatus) { st.LastFM.BackfillOffered = true })
	})
	settle(tt)
	want := "Send 37 earlier plays from before you connected? Last.fm takes plays from the last 14 days."
	if !tt.HasText(want) {
		t.Fatalf("missing %q in %q", want, tt.Texts())
	}
	called(calls)
	tap(t, tt, "Send")
	settle(tt)
	refreshed(s, tt)
	if got := called(calls); !slices.Contains(got, "SendScrobbleBacklog:lastfm") {
		t.Fatalf("calls %v", got)
	}
	if tt.HasText(want) {
		t.Fatal("the offer stayed after sending")
	}
}

func TestDiscordSwitchAndItsStates(t *testing.T) {
	s, tt, calls := connectionsPrefs(t, 1280, func(f *fixture) {
		f.setIntegrations(func(st *app.IntegrationsStatus) { st.Discord = app.PresenceStatus{Available: true, State: "off"} })
	})
	called(calls)
	clickToggle(t, tt, 1280, "Show on Discord")
	settle(tt)
	refreshed(s, tt)
	if got := called(calls); !slices.Contains(got, "SetDiscordPresence") {
		t.Fatalf("calls %v", got)
	}
	if !tt.HasText("Waiting for Discord to open.") {
		t.Fatalf("no waiting line: %q", tt.Texts())
	}
	s.b.(*fixture).setIntegrations(func(st *app.IntegrationsStatus) { st.Discord.State, st.Discord.User = "showing", "Listener" })
	refreshed(s, tt)
	if !tt.HasText("Showing on Discord as Listener.") {
		t.Fatalf("no showing line: %q", tt.Texts())
	}
}

// A play log switched off is said once, at the top.
func TestConnectionsSayWhenHistoryIsOff(t *testing.T) {
	_, tt, _ := connectionsPrefs(t, 1280, func(f *fixture) {
		f.setIntegrations(func(st *app.IntegrationsStatus) { st.Recording = false })
	})
	if !tt.HasText("Keeping your listening history is off, so there are no plays to send. Turn it on in History.") {
		t.Fatalf("missing the note: %q", tt.Texts())
	}
}
