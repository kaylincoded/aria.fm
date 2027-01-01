package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/scrobble"
	"aria.fm/internal/scrobble/lastfm"
	"aria.fm/internal/scrobble/listenbrainz"
	"aria.fm/internal/settings"
)

// aria.fm-becq. These drive the playback poll, as the play log's tests do:
// what can go missing is the wiring from a play to a service.

type mapSecrets struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *mapSecrets) Get(n string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[n]
	return v, ok, nil
}
func (s *mapSecrets) Set(n, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[n] = v
	return nil
}
func (s *mapSecrets) Delete(n string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, n)
	return nil
}

// fakeListenBrainz records submissions; status, when set, answers them.
type fakeListenBrainz struct {
	mu     sync.Mutex
	subs   []map[string]any
	status int
}

func (f *fakeListenBrainz) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/1/validate-token" {
		ok := r.Header.Get("Authorization") == "Token tok"
		_ = json.NewEncoder(w).Encode(map[string]any{"valid": ok, "user_name": "lbuser"})
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = fmt.Fprint(w, `{"code":401,"error":"Invalid authorization token."}`)
		return
	}
	var m map[string]any
	_ = json.NewDecoder(r.Body).Decode(&m)
	f.subs = append(f.subs, m)
	_, _ = fmt.Fprint(w, `{"status":"ok"}`)
}

func (f *fakeListenBrainz) types() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.subs {
		out = append(out, fmt.Sprint(s["listen_type"]))
	}
	return out
}

type scrobbleRig struct {
	*historyRig
	lb      *fakeListenBrainz
	lbURL   string
	secrets *mapSecrets
	dir     string
}

func newScrobbleRig(t *testing.T) *scrobbleRig {
	t.Helper()
	r := &scrobbleRig{historyRig: newHistoryRig(t), lb: &fakeListenBrainz{}, secrets: &mapSecrets{m: map[string]string{}}, dir: t.TempDir()}
	r.a.settings = settings.Open(t.TempDir())
	srv := httptest.NewServer(r.lb)
	t.Cleanup(srv.Close)
	r.lbURL = srv.URL
	r.start(t)
	return r
}

// start connects the integrations, as boot does at launch.
func (r *scrobbleRig) start(t *testing.T) {
	t.Helper()
	connectIntegrations(r.a, r.dir, true, r.secrets)
	t.Cleanup(r.a.closeIntegrations)
}

func (r *scrobbleRig) linkListenBrainz(t *testing.T) {
	t.Helper()
	user, err := r.a.ConnectListenBrainz("tok", r.lbURL)
	if err != nil || user != "lbuser" {
		t.Fatalf("ConnectListenBrainz = %q, %v", user, err)
	}
}

func awaitThat(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestAPlayPastHalfIsScrobbledOnce(t *testing.T) {
	r := newScrobbleRig(t)
	r.linkListenBrainz(t)
	tr := historyTrack("a")
	r.listen(tr, 120_000) // past half of 200 s
	awaitThat(t, "now playing and the listen", func() bool { return len(r.lb.types()) == 2 })
	if got := r.lb.types(); got[0] != "playing_now" || got[1] != "single" {
		t.Fatalf("submissions %v", got)
	}
	// The rest of the track, and the next one starting, send nothing more
	// for this play.
	for ms := 122_000; ms <= 200_000; ms += 2000 {
		r.poll(2*time.Second, tr, ms)
	}
	r.poll(2*time.Second, historyTrack("b"), 0)
	awaitThat(t, "the next track announced", func() bool { return len(r.lb.types()) == 3 })
	time.Sleep(50 * time.Millisecond)
	if got := r.lb.types(); len(got) != 3 || got[2] != "playing_now" {
		t.Fatalf("submissions %v", got)
	}
	r.lb.mu.Lock()
	payload := r.lb.subs[1]["payload"].([]any)[0].(map[string]any)
	r.lb.mu.Unlock()
	meta := payload["track_metadata"].(map[string]any)
	if meta["artist_name"] != "One, Two" || meta["track_name"] != "Track a" || meta["release_name"] != "X" {
		t.Fatalf("metadata %v", meta)
	}
}

func TestASkipIsNotScrobbled(t *testing.T) {
	r := newScrobbleRig(t)
	r.linkListenBrainz(t)
	r.listen(historyTrack("a"), 20_000)
	r.poll(2*time.Second, historyTrack("b"), 0)
	awaitThat(t, "both announced", func() bool { return len(r.lb.types()) >= 2 })
	time.Sleep(50 * time.Millisecond)
	for _, ty := range r.lb.types() {
		if ty != "playing_now" {
			t.Fatalf("a skip after 20 s was scrobbled: %v", r.lb.types())
		}
	}
	if len(r.plays(t)) != 1 {
		t.Fatal("the skip should still be in the play log")
	}
}

func TestARefusedTokenAsksToReconnectAndKeepsThePlay(t *testing.T) {
	r := newScrobbleRig(t)
	r.linkListenBrainz(t)
	r.lb.mu.Lock()
	r.lb.status = http.StatusUnauthorized
	r.lb.mu.Unlock()
	r.listen(historyTrack("a"), 120_000)
	awaitThat(t, "the reconnect", func() bool { return r.a.IntegrationsStatus().ListenBrainz.NeedsReconnect })
	st := r.a.IntegrationsStatus().ListenBrainz
	if st.Waiting != 1 || st.LastError == "" {
		t.Fatalf("status %+v", st)
	}
	// Connecting again sends what waited.
	r.lb.mu.Lock()
	r.lb.status = 0
	r.lb.mu.Unlock()
	r.linkListenBrainz(t)
	awaitThat(t, "the queue to drain", func() bool { return r.a.IntegrationsStatus().ListenBrainz.Waiting == 0 })
	if st := r.a.IntegrationsStatus().ListenBrainz; st.NeedsReconnect {
		t.Fatalf("after reconnecting: %+v", st)
	}
}

func TestQueuedPlaysSurviveARestart(t *testing.T) {
	r := newScrobbleRig(t)
	r.linkListenBrainz(t)
	r.lb.mu.Lock()
	r.lb.status = http.StatusServiceUnavailable
	r.lb.mu.Unlock()
	r.listen(historyTrack("a"), 120_000)
	awaitThat(t, "a retry", func() bool { return r.a.IntegrationsStatus().ListenBrainz.Retrying })
	r.a.closeIntegrations()

	// aria.fm starts again, online.
	r.lb.mu.Lock()
	r.lb.status = 0
	r.lb.mu.Unlock()
	r.start(t)
	awaitThat(t, "the play from before the restart", func() bool {
		for _, ty := range r.lb.types() {
			if ty == "single" {
				return true
			}
		}
		return false
	})
}

func TestNotLinkedSendsNothingAndPausedQueuesNothing(t *testing.T) {
	r := newScrobbleRig(t)
	r.listen(historyTrack("a"), 120_000)
	time.Sleep(50 * time.Millisecond)
	if n := len(r.lb.types()); n != 0 {
		t.Fatalf("not linked, %d submissions", n)
	}
	r.linkListenBrainz(t)
	if err := r.a.SetScrobblePaused(ServiceListenBrainz, true); err != nil {
		t.Fatal(err)
	}
	r.listen(historyTrack("b"), 120_000)
	time.Sleep(50 * time.Millisecond)
	if n := len(r.lb.types()); n != 0 {
		t.Fatalf("paused, %d submissions", n)
	}
	if st := r.a.IntegrationsStatus().ListenBrainz; !st.Paused || st.Waiting != 0 {
		t.Fatalf("paused status %+v", st)
	}
}

func TestBackfillOffersPlaysFromBeforeLinking(t *testing.T) {
	r := newScrobbleRig(t)
	// Two plays before linking: one counts, one was a skip.
	r.listen(historyTrack("a"), 150_000)
	r.listen(historyTrack("b"), 10_000)
	r.poll(2*time.Second, nil, 0)
	r.now = r.now.Add(time.Minute)
	r.linkListenBrainz(t)
	st := r.a.IntegrationsStatus().ListenBrainz
	if !st.BackfillOffered {
		t.Fatalf("no backfill offered: %+v", st)
	}
	n, err := r.a.ScrobbleBacklog(ServiceListenBrainz)
	if err != nil || n != 1 {
		t.Fatalf("ScrobbleBacklog = %d, %v; want the one play that counts", n, err)
	}
	sent, err := r.a.SendScrobbleBacklog(ServiceListenBrainz)
	if err != nil || sent != 1 {
		t.Fatalf("SendScrobbleBacklog = %d, %v", sent, err)
	}
	awaitThat(t, "the backfill", func() bool { return len(r.lb.types()) == 1 })
	if r.a.IntegrationsStatus().ListenBrainz.BackfillOffered {
		t.Fatal("the backfill is offered again after it was sent")
	}
}

func TestLastFMBacklogHoldsToFourteenDays(t *testing.T) {
	r := newScrobbleRig(t)
	r.listen(historyTrack("old"), 150_000)
	r.poll(2*time.Second, nil, 0)
	r.now = r.now.Add(15 * 24 * time.Hour)
	r.listen(historyTrack("new"), 150_000)
	r.poll(2*time.Second, nil, 0)
	r.now = r.now.Add(time.Minute)
	if err := r.a.updateSettings(func(s *settings.Settings) {
		s.Integrations.LastFM = settings.ScrobbleSettings{User: "u", LinkedAtMs: r.now.UnixMilli()}
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := r.a.ScrobbleBacklog(ServiceLastFM); err != nil || n != 1 {
		t.Fatalf("Last.fm backlog = %d, %v; want only the play inside 14 days", n, err)
	}
	if n, _ := r.a.ScrobbleBacklog(ServiceListenBrainz); n != 0 {
		t.Fatalf("ListenBrainz, not linked, has a backlog of %d", n)
	}
}

// fakeLastFMServer answers the sign-in: unapproved first, then approved.
func fakeLastFMServer(t *testing.T) *httptest.Server {
	var mu sync.Mutex
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		switch r.Form.Get("method") {
		case "auth.getToken":
			_, _ = fmt.Fprint(w, `{"token":"tok"}`)
		case "auth.getSession":
			asked++
			if asked == 1 {
				_, _ = fmt.Fprint(w, `{"error":14,"message":"This token has not been authorized"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"session":{"name":"fmuser","key":"sk"}}`)
		default:
			_, _ = fmt.Fprint(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Every status read while Last.fm is approved and let go is whole: it once
// said linked while it still waited for approval, with no name yet.
func TestLastFMIsLinkedInOneStep(t *testing.T) {
	t.Setenv("ARIA_LASTFM_API_KEY", "key")
	t.Setenv("ARIA_LASTFM_SECRET", "secret")
	old := lastfmPoll
	lastfmPoll = time.Millisecond
	t.Cleanup(func() { lastfmPoll = old })
	srv := fakeLastFMServer(t)
	r := newScrobbleRig(t)
	r.a.intMu.Lock()
	r.a.lastfm.lf.API = srv.URL + "/"
	r.a.intMu.Unlock()

	until := func(what string, linked bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			st := r.a.IntegrationsStatus().LastFM
			if st.Linked && (st.Connecting || st.User != "fmuser") || !st.Linked && st.User != "" {
				t.Fatalf("%s, half done: %+v", what, st)
			}
			if st.Linked == linked {
				return
			}
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	for range 10 {
		if _, err := r.a.ConnectLastFM(); err != nil {
			t.Fatal(err)
		}
		until("linking", true)
		gone := make(chan error, 1)
		go func() { gone <- r.a.DisconnectScrobble(ServiceLastFM) }()
		until("unlinking", false)
		if err := <-gone; err != nil {
			t.Fatal(err)
		}
	}
}

func TestLastFMSignInWaitsForApproval(t *testing.T) {
	t.Setenv("ARIA_LASTFM_API_KEY", "key")
	t.Setenv("ARIA_LASTFM_SECRET", "secret")
	old := lastfmPoll
	lastfmPoll = 10 * time.Millisecond
	t.Cleanup(func() { lastfmPoll = old })
	srv := fakeLastFMServer(t)

	r := newScrobbleRig(t)
	r.a.intMu.Lock()
	r.a.lastfm.lf.API = srv.URL + "/"
	r.a.intMu.Unlock()

	if !r.a.IntegrationsStatus().LastFM.Available {
		t.Fatal("with a key, Last.fm says it is unavailable")
	}
	authURL, err := r.a.ConnectLastFM()
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	if u.Query().Get("token") != "tok" || u.Query().Get("api_key") != "key" {
		t.Fatalf("approval page %s", authURL)
	}
	if st := r.a.IntegrationsStatus().LastFM; !st.Connecting || st.AuthURL != authURL {
		t.Fatalf("while waiting: %+v", st)
	}
	awaitThat(t, "the approval", func() bool { return r.a.IntegrationsStatus().LastFM.Linked })
	st := r.a.IntegrationsStatus().LastFM
	if st.Connecting || st.User != "fmuser" {
		t.Fatalf("after approval: %+v", st)
	}
	if v, _, _ := r.secrets.Get(secretLastFM); v != "sk" {
		t.Fatalf("the session key in the keyring is %q", v)
	}
	if err := r.a.DisconnectScrobble(ServiceLastFM); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.secrets.Get(secretLastFM); ok {
		t.Fatal("disconnecting left the session key in the keyring")
	}
	if st := r.a.IntegrationsStatus().LastFM; st.Linked || st.User != "" {
		t.Fatalf("after disconnecting: %+v", st)
	}
}

func TestLastFMWithoutAKeySaysSo(t *testing.T) {
	t.Setenv("ARIA_LASTFM_API_KEY", "")
	t.Setenv("ARIA_LASTFM_SECRET", "")
	r := newScrobbleRig(t)
	if r.a.IntegrationsStatus().LastFM.Available {
		t.Fatal("a build with no Last.fm key says Last.fm is available")
	}
	if _, err := r.a.ConnectLastFM(); err == nil || !strings.Contains(err.Error(), "no Last.fm key") {
		t.Fatalf("ConnectLastFM without a key: %v", err)
	}
}

func TestAWrongListenBrainzTokenIsSaidPlainly(t *testing.T) {
	r := newScrobbleRig(t)
	if _, err := r.a.ConnectListenBrainz("nope", r.lbURL); err == nil || !strings.Contains(err.Error(), "didn't accept that token") {
		t.Fatalf("a wrong token: %v", err)
	}
	if _, ok, _ := r.secrets.Get(secretListenBrainz); ok {
		t.Fatal("a token that was refused was kept")
	}
	if r.a.IntegrationsStatus().ListenBrainz.Linked {
		t.Fatal("a refused token linked the account")
	}
}

func TestRigRunsDoNotScrobble(t *testing.T) {
	r := newScrobbleRig(t)
	r.a.closeIntegrations()
	connectIntegrations(r.a, r.dir, false, r.secrets)
	t.Cleanup(r.a.closeIntegrations)
	r.linkListenBrainz(t)
	r.listen(historyTrack("a"), 120_000)
	time.Sleep(50 * time.Millisecond)
	if n := len(r.lb.types()); n != 0 {
		t.Fatalf("a run with its own play log sent %d submissions", n)
	}
}

// Keep the imports the helpers use honest when a test is trimmed.
var (
	_ = history.Play{}
	_ = scrobble.Listen{}
	_ = lastfm.DefaultAPI
	_ = listenbrainz.DefaultServer
)
