package window

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/webapi"
)

// quiet fails when the UI asked anything of the backend: what a parked or
// disabled control must do.
func quiet(t *testing.T, calls chan string, msg string) {
	t.Helper()
	deadline := time.After(150 * time.Millisecond)
	for {
		select {
		case c := <-calls:
			t.Fatalf("%s: called %q", msg, c)
		case fn := <-testUpdates:
			fn()
		case <-deadline:
			return
		}
	}
}

// signedOut hands back a shell showing the signed-out stage, which the
// fixture's loadFixture otherwise signs in, to a listener with a Client ID
// of their own: without one the button starts at the setup (newcomer).
func signedOut(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, true)
	s.b.(*fixture).conn.clientID = testClientID
	s.acct.signedIn = false
	settle(tt)
	return s, tt, calls
}

func TestSignInStage(t *testing.T) {
	s, tt, calls := signedOut(t, 1280, 800)
	for _, want := range []string{"aria", ".fm", signInHeadline, signInSub, signInPrimary, signInFine, "0.5.0"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// None of the shell's chrome is on the stage.
	for _, gone := range []string{"Library", "sign out", "Nothing playing"} {
		if tt.HasText(gone) {
			t.Errorf("stage shows the shell's %q", gone)
		}
	}
	if err := tt.Click(signInPrimary); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "sign-in" {
		t.Errorf("Continue with Spotify called %q", got)
	}
	settle(tt)
	if !s.acct.signedIn {
		t.Error("still signed out after a sign-in that worked")
	}
	if !tt.HasText("Library") {
		t.Errorf("the shell didn't take over: %q", tt.Texts())
	}
}

// Busy, the one button is disabled rather than offering a second round trip.
func TestSignInStageBusy(t *testing.T) {
	s, tt, calls := signedOut(t, 1280, 800)
	s.conn.busy = true
	settle(tt)
	if err := tt.Click(signInPrimary); err != nil {
		t.Fatal(err)
	}
	quiet(t, calls, "the sign-in button acted while busy")
}

// A connected session with Spotify answering draws no strip at all.
func TestBannerSilentWhenHealthy(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	for _, gone := range []string{"Connecting to Spotify…", "Reconnecting to Spotify", "Can't reach Spotify"} {
		if tt.HasText(gone) {
			t.Errorf("healthy, the banner shows %q", gone)
		}
	}
}

// Connecting is revealed only once it lingers past the fast-path budget, so
// a clean cold start never flashes the spinner.
func TestBannerConnectingWaits(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.acct.session, s.conn.stateSince = string(app.SessionConnecting), testNow(tt)
	settle(tt)
	if tt.HasText("Connecting to Spotify…") {
		t.Error("the connecting strip flashed inside the reveal floor")
	}
	tt.Advance(revealConnecting)
	settle(tt)
	if !tt.HasText("Connecting to Spotify…") {
		t.Errorf("no connecting strip after the floor: %q", tt.Texts())
	}
}

// Reconnecting counts the attempt and the wait, and offers a retry that
// skips the backoff.
func TestBannerReconnecting(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.applySession(app.SessionStatePayload{
		State: app.SessionReconnecting, Attempt: 2, MaxAttempts: 6, NextRetryInMs: 8000,
	}, testNow(tt))
	settle(tt)
	if tt.HasText("Reconnecting to Spotify") {
		t.Error("the reconnecting strip flashed inside the reveal floor")
	}
	tt.Advance(revealReconnecting)
	settle(tt)
	for _, want := range []string{"Reconnecting to Spotify", "attempt 2/6", "next try in 4s", "retry now"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText("next try in 2s") {
		t.Errorf("the countdown stood still: %q", tt.Texts())
	}
	if err := tt.Click("retry now"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "retry-connect" {
		t.Errorf("retry now called %q", got)
	}
}

// Backoff exhausted: the error strip, and a manual retry is the only way on.
func TestBannerDisconnected(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.applySession(app.SessionStatePayload{State: app.SessionDisconnected}, testNow(tt))
	settle(tt)
	if !tt.HasText("Disconnected from Spotify. Check your network and retry.") {
		t.Errorf("no disconnected strip: %q", tt.Texts())
	}
	if err := tt.Click("Retry now"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "retry-connect" {
		t.Errorf("Retry now called %q", got)
	}
}

// The backend is alive and Spotify does not answer it: the strip is not
// delayed, it ages its last answer against the view's own clock, and the
// session underneath still reads connected.
func TestBannerUnreachable(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.conn.reach = app.ReachStatePayload{
		State: app.ReachLost, LastOKUnixMs: testNow(tt).UnixMilli() - 12_000, Failures: 6,
	}
	settle(tt)
	if !tt.HasText("Can't reach Spotify — retrying. Last response 12s ago.") {
		t.Errorf("no unreachable strip: %q", tt.Texts())
	}
	tt.Advance(70 * time.Second)
	settle(tt)
	if !tt.HasText("Can't reach Spotify — retrying. Last response 1m 22s ago.") {
		t.Errorf("the age stood still: %q", tt.Texts())
	}
	if s.acct.session != "connected" {
		t.Errorf("the outage moved the session to %q", s.acct.session)
	}
}

// Stale withholds the position rather than echoing the last one it heard,
// and parks every control that needs the player.
func TestTransportParksWhenStale(t *testing.T) {
	s, tt, calls := newTestShell(t, 1600, 900, false)
	if barTime(tt) != "2:30 / 3:40" {
		t.Fatalf("live, texts %q", tt.Texts())
	}
	s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: testNow(tt).UnixMilli() - 20_000}
	settle(tt)
	if s.transportMode() != transportStale {
		t.Fatalf("transport is %q", s.transportMode())
	}
	if !tt.HasText(unvouchedTime+" / 3:40") || barTime(tt) != "" {
		t.Errorf("stale, texts %q", tt.Texts())
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	quiet(t, calls, "Next acted while parked")
	// Play is not parked: the backend serves it without Spotify's word.
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "pause" {
		t.Errorf("a Spotify outage parked play: %q", got)
	}
}

func TestSignOutConfirm(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Sign out"); err != nil { // the sidebar's footer
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Sign out of aria.fm?", "This disconnects aria.fm from Spotify and stops playback.", "Cancel"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.confirmSignOut || tt.HasText("Sign out of aria.fm?") {
		t.Errorf("Cancel left the dialog up: %q", tt.Texts())
	}
	// Escape closes it without popping the page out from under it.
	s.navAlbum("al-1")
	s.confirmSignOut = true
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.confirmSignOut {
		t.Error("Escape left the dialog up")
	}
	if r := s.nav.current(); r.kind != "album" {
		t.Errorf("Escape reached the nav stack: now %+v", r)
	}
}

// Confirming from the keyboard, which also pins the dialog's focus order:
// Cancel takes it as the dialog opens, and Tab reaches the confirm.
func TestSignOutConfirmed(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.confirmSignOut = true
	settle(tt)
	if !tt.Focused("Cancel") {
		t.Error("the dialog opened without the focus on Cancel")
	}
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if !tt.Focused("Sign out") {
		t.Error("Tab didn't reach the confirm")
	}
	tt.Key(0, ui.KeyEnter)
	if got := next(t, calls); got != "sign-out" {
		t.Errorf("confirming called %q", got)
	}
	settle(tt)
	if s.acct.signedIn || !tt.HasText(signInHeadline) {
		t.Errorf("after signing out: signedIn %v, texts %q", s.acct.signedIn, tt.Texts())
	}
}

func TestWhatsNew(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.b.(*fixture).conn.notes = fixtureNotes
	s.pendingWhatsNew()
	settle(tt)
	for _, want := range []string{
		"What's new in v0.5.0",
		"Ten-band equalizer",
		"presets for the usual rooms, and the gains stay where you leave them.",
		"Lyrics scroll with the song.",
		"Full changelog",
	} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// The emoji is split off its headline, not left in it.
	if tt.HasText("🎚️ Ten-band equalizer") {
		t.Error("the leading emoji stayed in the headline")
	}
	if err := tt.Click("Full changelog"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != fixtureNotes.ChangelogURL {
		t.Errorf("Full changelog opened %q", urls)
	}
	if err := tt.Click("Close what's new"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := next(t, calls); got != "dismiss-whats-new" {
		t.Errorf("closing recorded %q", got)
	}
	if tt.HasText("What's new in v0.5.0") {
		t.Errorf("the modal stayed up: %q", tt.Texts())
	}
}

// A version with no authored notes stays silent.
func TestWhatsNewSilentWithoutNotes(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.pendingWhatsNew()
	settle(tt)
	if tt.HasText("What's new in") {
		t.Errorf("the modal opened on nothing: %q", tt.Texts())
	}
}

func TestCreditsModal(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The pointer rests on the row's title link, which warms its album.
	drain(calls)
	if err := tt.Click("View credits"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := next(t, calls); got != "credits" {
		t.Errorf("View credits called %q", got)
	}
	for _, want := range []string{"Credits", "Pale Moonlight", "PERFORMERS", "Rory Rodriguez", "PRODUCERS", "producer, vocal producer", "Spinefarm Records · 2022"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Close credits"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.creditsFor != nil || tt.HasText("PERFORMERS") {
		t.Errorf("the modal stayed up: %q", tt.Texts())
	}
}

// An uncredited track and a broken endpoint must not read alike.
func TestCreditsEmptyAndError(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*fixtureConn)
		want string
	}{
		{"none", func(f *fixtureConn) { f.creditsNone = true }, "Spotify has no credits for this track."},
		{"error", func(f *fixtureConn) { f.creditsFail = true }, "Couldn't load credits: credits unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			tc.set(&s.b.(*fixture).conn)
			s.requestCredits(&fixtureSongs[3])
			settle(tt)
			if !tt.HasText(tc.want) {
				t.Errorf("no %q among %q", tc.want, tt.Texts())
			}
		})
	}
}

// A terminal account state covers the pane without unmounting the library
// under it, and sign out is the only way forward.
func TestAccountBlocked(t *testing.T) {
	for _, tc := range []struct{ state, want string }{
		{sessionPremiumRequired, "aria.fm needs Spotify Premium"},
		{sessionOwnerNotPremium, "Spotify is turning aria.fm away, because the account that made your Client ID doesn't have Premium. If you just upgraded, it can take Spotify a few hours to notice."},
	} {
		t.Run(tc.state, func(t *testing.T) {
			// Below xs the sidebar is gone, so the only "Sign out" on
			// screen is the prompt's own.
			s, tt, calls := newTestShell(t, 420, 760, false)
			s.acct.session = tc.state
			settle(tt)
			if !tt.HasText(tc.want) {
				t.Errorf("no %q among %q", tc.want, tt.Texts())
			}
			shot(t, tt, "blocked-"+tc.state)
			// For who has upgraded since (aria.fm-gwa7).
			drain(calls)
			clickOn(t, tt, "Try again")
			eventually(t, tt, "another try", func() bool { return slices.Contains(called(calls), "retry-connect") })
			settle(tt)
			if len(s.songs.tracks) == 0 {
				t.Error("the library unmounted under the prompt")
			}
			if err := tt.Click("Sign out"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !tt.HasText("Sign out of aria.fm?") {
				t.Errorf("the prompt's Sign out didn't confirm: %q", tt.Texts())
			}
		})
	}
	// The prompt stays over a detail page too: App.tsx gives the cover
	// z-30 and PageStack's root z-index 1, siblings in one container.
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.acct.session = sessionPremiumRequired
	s.navAlbum("al-1")
	settle(tt)
	if !tt.HasText("aria.fm needs Spotify Premium") {
		t.Errorf("a detail page slid over the prompt: %q", tt.Texts())
	}
}

// The setup of a player that needs Premium too doesn't stay over the news that
// the account has none (aria.fm-gwa7).
func TestTheSoloistSetupShutsForAnAccountWithoutPremium(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.openSoloist() })
	settle(tt)
	s.update(func() { s.applySession(app.SessionStatePayload{State: app.SessionPremiumRequired}, time.Now()) })
	settle(tt)
	if soloistSetup(s).open || !tt.HasText("aria.fm needs Spotify Premium") {
		t.Errorf("open %v: %q", soloistSetup(s).open, tt.Texts())
	}
}

// === the pure parts of lib/reachability.ts ===

func TestStripKind(t *testing.T) {
	for _, tc := range []struct {
		session              string
		reach                app.ReachState
		connecting, reconnec bool
		want                 string
	}{
		{"connected", app.ReachOK, false, false, ""},
		{"idle", app.ReachUnknown, false, false, ""},
		{"connecting", app.ReachOK, false, false, ""},
		{"connecting", app.ReachOK, true, false, stripConnecting},
		{"reconnecting", app.ReachOK, false, false, ""},
		{"reconnecting", app.ReachOK, false, true, stripReconnecting},
		{"disconnected", app.ReachOK, false, false, stripDisconnected},
		{"connected", app.ReachLost, false, false, stripUnreachable},
		// Severity: a link that is actually down outranks an outage report.
		{"disconnected", app.ReachLost, false, false, stripDisconnected},
		{"reconnecting", app.ReachLost, false, true, stripReconnecting},
	} {
		if got := stripKind(tc.session, tc.reach, tc.connecting, tc.reconnec); got != tc.want {
			t.Errorf("stripKind(%q, %q, %v, %v) = %q, want %q",
				tc.session, tc.reach, tc.connecting, tc.reconnec, got, tc.want)
		}
	}
}

// The backend only polls while the session is connected, so a lost reading
// beside any other state would mean both axes describe one event.
func TestStripIsUnambiguous(t *testing.T) {
	for _, tc := range []struct {
		session string
		reach   app.ReachState
		want    bool
	}{
		{"connected", app.ReachLost, true},
		{"connected", app.ReachOK, true},
		{"reconnecting", app.ReachOK, true},
		{"reconnecting", app.ReachLost, false},
		{"idle", app.ReachLost, false},
	} {
		if got := stripIsUnambiguous(tc.session, tc.reach); got != tc.want {
			t.Errorf("stripIsUnambiguous(%q, %q) = %v", tc.session, tc.reach, got)
		}
	}
}

func TestTransportFor(t *testing.T) {
	for _, tc := range []struct {
		lost bool
		want transportMode
	}{
		{false, transportLive},
		{true, transportStale},
	} {
		if got := transportFor(tc.lost); got != tc.want {
			t.Errorf("transportFor(%v) = %q", tc.lost, got)
		}
	}
}

func TestFmtAgeAndBannerLabel(t *testing.T) {
	for _, tc := range []struct {
		ms   int64
		want string
	}{{0, "0s"}, {999, "0s"}, {12_000, "12s"}, {59_999, "59s"}, {60_000, "1m"}, {82_000, "1m 22s"}, {3_600_000, "60m"}} {
		if got := fmtAge(tc.ms); got != tc.want {
			t.Errorf("fmtAge(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
	if got := reachBannerLabel(0, false); got != "Can't reach Spotify — retrying." {
		t.Errorf("never answered: %q", got)
	}
	if got := reachBannerLabel(12_000, true); got != "Can't reach Spotify — retrying. Last response 12s ago." {
		t.Errorf("with an age: %q", got)
	}
}

func TestProgressReading(t *testing.T) {
	if ms, last, vouched := progressReading(150_000, transportLive); !vouched || ms != 150_000 || last != 150_000 {
		t.Errorf("live: %d %d %v", ms, last, vouched)
	}
	ms, last, vouched := progressReading(150_000, transportStale)
	if vouched || ms != 0 || last != 150_000 {
		t.Errorf("stale: %d %d %v", ms, last, vouched)
	}
	if got := progressTitle(150_000, 0, false, fmtTime); got != "Position unconfirmed — last known 2:30" {
		t.Errorf("without an age: %q", got)
	}
	if got := progressTitle(150_000, 82_000, true, fmtTime); got != "Position unconfirmed for 1m 22s — last known 2:30" {
		t.Errorf("with an age: %q", got)
	}
}

func TestSplitBullet(t *testing.T) {
	for _, tc := range []struct{ in, emoji, headline, body string }{
		{"🎚️ Gains — they stay put.", "🎚️", "Gains", "they stay put."},
		{"📻 Radio from anything", "📻", "Radio from anything", ""},
		{"Lyrics scroll with the song.", "", "Lyrics scroll with the song.", ""},
		{"No dash — but a body", "", "No dash", "but a body"},
		{"👩‍🎤 Joined emoji — holds together", "👩‍🎤", "Joined emoji", "holds together"},
	} {
		emoji, headline, body := splitBullet(tc.in)
		if emoji != tc.emoji || headline != tc.headline || body != tc.body {
			t.Errorf("splitBullet(%q) = %q %q %q", tc.in, emoji, headline, body)
		}
	}
}

// TestStateScreenshots writes each surface at the widths the layout changes
// at into $ARIA_SHOTS, for looking at.
func TestStateScreenshots(t *testing.T) {
	widths := []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}}
	for _, sz := range widths {
		for _, surface := range []struct {
			name string
			set  func(s *Shell, tt *ui.Tester)
		}{
			{"signin", func(s *Shell, tt *ui.Tester) { s.acct.signedIn = false }},
			{"banner-reconnecting", func(s *Shell, tt *ui.Tester) {
				s.applySession(app.SessionStatePayload{
					State: app.SessionReconnecting, Attempt: 3, MaxAttempts: 6, NextRetryInMs: 8000,
				}, testNow(tt).Add(-revealReconnecting))
			}},
			{"banner-disconnected", func(s *Shell, tt *ui.Tester) {
				s.applySession(app.SessionStatePayload{State: app.SessionDisconnected}, testNow(tt))
			}},
			{"banner-connecting", func(s *Shell, tt *ui.Tester) {
				s.acct.session, s.conn.stateSince = string(app.SessionConnecting), testNow(tt).Add(-revealConnecting)
			}},
			{"banner-unreachable", func(s *Shell, tt *ui.Tester) {
				s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: testNow(tt).UnixMilli() - 82_000}
			}},
			{"sign-out", func(s *Shell, tt *ui.Tester) { s.confirmSignOut = true }},
			{"whats-new", func(s *Shell, tt *ui.Tester) {
				s.b.(*fixture).conn.notes = fixtureNotes
				s.pendingWhatsNew()
			}},
			{"credits", func(s *Shell, tt *ui.Tester) { s.requestCredits(&fixtureSongs[3]) }},
			{"blocked", func(s *Shell, tt *ui.Tester) { s.acct.session = sessionPremiumRequired }},
		} {
			s, tt, _ := newTestShell(t, sz.w, sz.h, false)
			surface.set(s, tt)
			settle(tt)
			tt.Advance(250 * time.Millisecond)
			settle(tt)
			shot(t, tt, fmt.Sprintf("%s-%dx%d", surface.name, sz.w, sz.h))
		}
	}
}

// aria.fm-bgo2: the service answers and refuses, which is no outage. The
// strip says until when, and the controls stay live.
func TestBannerQuotaUsedUp(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	now := testNow(tt)
	until := now.Add(12 * time.Hour)
	s.conn.reach = app.ReachStatePayload{State: app.ReachQuota, LastOKUnixMs: now.UnixMilli() - 60_000, QuotaUntilUnixMs: until.UnixMilli()}
	settle(tt)
	want := "Your Client ID has used up its Spotify requests until " + clockTime(until, now) + ". Music on this computer keeps playing."
	if !tt.HasText(want) {
		t.Errorf("no quota strip: %q", tt.Texts())
	}
	if s.parked() {
		t.Error("the controls are parked")
	}
	shot(t, tt, "banner-quota")
}

func TestClockTimeNamesTheDay(t *testing.T) {
	now := time.Date(2026, 12, 26, 17, 15, 0, 0, time.Local)
	if got := clockTime(now.Add(12*time.Hour), now); got != "5:15 AM tomorrow" {
		t.Errorf("got %q", got)
	}
	if got := clockTime(now.Add(time.Hour), now); got != "6:15 PM" {
		t.Errorf("got %q", got)
	}
	err := formatError(&webapi.APIError{Status: 429, RetryAt: time.Now().Add(time.Minute)}, "")
	if !strings.HasPrefix(err, "Your Client ID has used up its Spotify requests until ") {
		t.Errorf("a refused click says %q", err)
	}
}
