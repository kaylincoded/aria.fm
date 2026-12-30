package window

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Signing out ends the session (aria.fm-i24e.19.5): nothing the shell held
// for the account that was signed in is shown to the next one. App.tsx
// renders the SignInStage alone when signed out, so the signed-in tree and
// its pager unmount, and handleSignOut calls clearAccountProfile().

// twoAccounts is the fixture's listener until second is set, and then
// someone else: another profile, another id, another Liked Songs.
type twoAccounts struct {
	*flaky
	second atomic.Bool
	// hold, when set, keeps the first account's Liked Songs fetches out
	// until it is closed.
	hold atomic.Pointer[chan struct{}]
}

func (b *twoAccounts) GetAccountProfile() (*webapi.CurrentUser, error) {
	if err := b.hit("GetAccountProfile"); err != nil {
		return nil, err
	}
	if b.second.Load() {
		return &webapi.CurrentUser{ID: "second", DisplayName: "Second Listener", Email: "second@example.com", Product: "free", Country: "DE"}, nil
	}
	return b.fixture.GetAccountProfile()
}

func (b *twoAccounts) GetCurrentUserID() (string, error) {
	if err := b.hit("GetCurrentUserID"); err != nil {
		return "", err
	}
	if b.second.Load() {
		return "second", nil
	}
	return b.fixture.GetCurrentUserID()
}

func (b *twoAccounts) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	if err := b.hit("GetSavedTracks"); err != nil {
		return nil, err
	}
	if b.second.Load() {
		page := &types.SavedTracksPage{Total: 1}
		if offset == 0 {
			t := fixtureTrack("Second Account Song", "Other Album", 100_000, 2)
			page.Items = []types.SavedTrack{{Track: t}}
		}
		return page, nil
	}
	page, err := b.fixture.GetSavedTracks(limit, offset)
	if gate := b.hold.Load(); gate != nil {
		holdOn(*gate)
	}
	return page, err
}

func newTwoAccountShell(t *testing.T, w, h int) (*Shell, *ui.Tester, *twoAccounts) {
	t.Helper()
	RegisterFonts()
	discardUpdates()
	b := &twoAccounts{flaky: &flaky{fixture: newFixture(), down: map[string]bool{}, n: map[string]int{}}}
	b.calls = make(chan string, 64)
	b.conn.clientID = testClientID
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, w, h)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, b
}

// signedOutBy are the ways an account goes from signed in to signed out.
var signedOutBy = []struct {
	name string
	do   func(s *Shell)
}{
	{"signOut", func(s *Shell) { s.signOut() }},
	// session:state, as the emitter lands it: the lifecycle, then
	// IsSignedIn. It is also what follows Preferences' own Sign out.
	{"session:state", func(s *Shell) { s.acct.signedIn = false }},
	{"connect:revoked", func(s *Shell) {
		(&emitter{update: func(fn func()) { testUpdates <- fn }, s: s}).Emit(app.WireEvent("connect:revoked", ""))
	}},
}

// Sign out, sign in as someone else: the Library, the hearts, the profile
// and the user id are the second account's, by every way of signing out.
func TestSignOutEndsTheSession(t *testing.T) {
	for _, way := range signedOutBy {
		t.Run(way.name, func(t *testing.T) {
			s, tt, b := newTwoAccountShell(t, 1280, 800)
			// A session in use: a page open over the Library, a filter, a
			// tab, the queue and lyrics open, a play pending, radio on,
			// the user id and the profile in hand.
			s.update(func() { _, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() }) })
			typeFilter(t, tt, "sleep")
			s.update(func() {
				s.selectTab("albums")
				s.navigate(route{kind: "album", id: "al-0"})
				s.navigate(route{kind: "artist", id: "ar-dayseeker"})
			})
			settle(tt)
			s.update(func() {
				s.queueOpen, s.queued = true, 3
				s.radioOn, s.radioSeed = true, "seed"
				s.autoplayOn, s.autoplayName = true, "An Album"
				s.pendingPlayURI = "uri:pending"
				s.paletteOpen = true
			})
			settle(tt)
			first := fixtureSongs[0]
			if saved, known := s.isSaved(libTrack, first.ID); !saved || !known {
				t.Fatalf("the first account's liked song isn't known saved: %v %v", saved, known)
			}
			if uid, _ := peek[string](s, "user:id"); uid != "listener" {
				t.Fatalf("user id %q", uid)
			}
			if _, ok := peek[*webapi.CurrentUser](s, "account-profile"); !ok {
				t.Fatal("no profile in hand")
			}
			pages := b.count("GetSavedTracks")

			s.update(func() { way.do(s) })
			settle(tt)
			if s.acct.signedIn || !tt.HasText(signInHeadline) {
				t.Fatalf("not on the sign-in stage: %q", tt.Texts())
			}
			if way.name == "connect:revoked" && !tt.HasText("Session expired — please sign in again.") {
				t.Errorf("the reset took the toast that says why: %q", tt.Texts())
			}
			if len(s.cache) != 0 {
				t.Errorf("%d fetched values outlive the session", len(s.cache))
			}
			if len(s.songs.tracks) != 0 || s.songs.loaded || s.songs.filter != "" || s.tab != "songs" {
				t.Errorf("Liked Songs outlives the session: %d tracks, loaded=%v, filter=%q, tab=%q",
					len(s.songs.tracks), s.songs.loaded, s.songs.filter, s.tab)
			}
			if _, known := s.isSaved(libTrack, first.ID); known {
				t.Error("the saved set outlives the session")
			}
			if len(s.nav.stack) != 1 || s.nav.stack[0].kind != "library" {
				t.Errorf("the nav stack outlives the session: %+v", s.nav.stack)
			}
			for slot := range s.pageStates {
				if !sessionKeeps[slot] {
					t.Errorf("page state %q outlives the session", slot)
				}
			}
			if s.autoplayOn || s.autoplayName != "" {
				t.Errorf("autoplay %v %q outlives the session", s.autoplayOn, s.autoplayName)
			}
			if s.queueOpen || s.queued != 0 || s.radioOn || s.radioSeed != "" || s.pendingPlayURI != "" || s.paletteOpen || s.st.track != nil {
				t.Errorf("queue open=%v count=%d, radio=%v %q, pending=%q, palette=%v, playing=%v outlive the session",
					s.queueOpen, s.queued, s.radioOn, s.radioSeed, s.pendingPlayURI, s.paletteOpen, s.st.track != nil)
			}

			b.second.Store(true)
			s.update(func() { s.signIn() })
			settle(tt)
			if !s.acct.signedIn {
				t.Fatal("not signed in")
			}
			if tt.HasText(first.Name) || !tt.HasText("Second Account Song") {
				t.Errorf("the second account's Library: first account's %q shown=%v, its own song shown=%v",
					first.Name, tt.HasText(first.Name), tt.HasText("Second Account Song"))
			}
			shot(t, tt, "session-second-account-"+strings.ReplaceAll(way.name, ":", "-"))
			if n := b.count("GetSavedTracks") - pages; n != 1 {
				t.Errorf("signing in again made %d GetSavedTracks calls, want 1", n)
			}
			if !tt.HasText("Liked Songs · 1 track") {
				t.Errorf("the caption isn't the second account's: %q", tt.Texts())
			}
			s.update(func() {
				_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
				s.preferencesOpen = true
				s.prefs().tab = "account"
			})
			settle(tt)
			if uid, _ := peek[string](s, "user:id"); uid != "second" {
				t.Errorf("the user id, which decides whose playlists can be edited, is %q", uid)
			}
			if tt.HasText("Kaylin") || !tt.HasText("Second Listener") {
				t.Errorf("Preferences ▸ Account shows the previous account: %q", tt.Texts())
			}
		})
	}
}

// Preferences ▸ Account ▸ Sign out: signed in again, Preferences is closed
// and its button offers Sign out, where it stayed open on a disabled
// "Signing out…".
func TestSignOutFromPreferencesClosesIt(t *testing.T) {
	// Under xs there is no sidebar, so the tab's Sign out is the only one.
	s, tt, b := newTwoAccountShell(t, 420, 760)
	calls := b.calls
	s.update(func() { s.preferencesOpen = true })
	settle(tt)
	if err := tt.Click("Account"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	held := s.prefs()
	if err := tt.Click("Sign out"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "sign-out" {
		t.Fatalf("Sign out called %q", got)
	}
	settle(tt)
	if !tt.HasText("Signing out…") {
		t.Fatalf("the button doesn't say it is signing out: %q", tt.Texts())
	}
	// The session:state that SignOut emits.
	s.update(func() { s.acct.signedIn = false })
	settle(tt)
	if err := tt.Click(signInPrimary); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "sign-in" {
		t.Fatalf("sign in called %q", got)
	}
	settle(tt)
	if s.preferencesOpen || tt.HasText("User ID") {
		t.Error("Preferences is open over the Library after signing back in")
	}
	if held.signingOut {
		t.Error("the Preferences state that was open still says signingOut")
	}
	s.update(func() {
		s.preferencesOpen = true
		s.prefs().tab = "account"
	})
	settle(tt)
	if tt.HasText("Signing out…") || !tt.HasText("Sign out") {
		t.Errorf("signed in again, the Account tab doesn't offer Sign out: %q", tt.Texts())
	}
}

// What was asked of the backend for one session and answered in the next
// lands on nobody: the first account's Liked Songs page, held on the wire
// across the switch, isn't merged into the second account's list.
func TestAnswersForAnEndedSessionAreDropped(t *testing.T) {
	s, tt, b := newTwoAccountShell(t, 1280, 800)
	gate := make(chan struct{})
	b.hold.Store(&gate)
	b.mu.Lock()
	b.checks = func(ids []string) ([]bool, error) {
		holdOn(gate)
		out := make([]bool, len(ids))
		for i := range out {
			out[i] = true
		}
		return out, nil
	}
	b.mu.Unlock()
	s.update(func() {
		s.refreshSavedTracksTop()
		s.invalidateSaved(libTrack, fixtureSongs[0].ID)
		s.ensureKnown(libTrack, fixtureSongs[0].ID)
		_, _, _ = load(s, "probe", func(b Backend) (*types.SavedTracksPage, error) { return b.GetSavedTracks(50, 0) })
	})
	settle(tt)

	s.update(func() { s.signOut() })
	settle(tt)
	b.second.Store(true)
	s.update(func() { s.signIn() })
	settle(tt)
	b.hold.Store(nil)
	openGate(gate)
	settle(tt)

	if len(s.songs.tracks) != 1 || s.songs.tracks[0].Name != "Second Account Song" || s.songs.total != 1 {
		t.Errorf("the first account's page landed in the second account's list: %d tracks, total %d", len(s.songs.tracks), s.songs.total)
	}
	if _, known := s.isSaved(libTrack, fixtureSongs[0].ID); known {
		t.Error("the first account's saved state landed in the second account's set")
	}
	if _, ok := s.cache["probe"]; ok {
		t.Error("a load answered after the session ended is in the new session's cache")
	}
}
