package window

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// launch is a run of the app on the library.json at path, one frame in: as
// OpenLive builds it, with nothing asked of the backend answered yet.
func launch(t *testing.T, b Backend, path string) (*Shell, *ui.Tester) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := liveShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	s.openLibraryLast(path)
	tt, _ := newTesterNow(t, s.view, 1280, 800)
	tt.Frame()
	return s, tt
}

func libraryJSON(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func stored(t *testing.T, path string) bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(raw), `"podcasts":true`)
}

// A launch shows the Podcasts tab as the last run left it, from the first
// frame and for as long as the followed podcasts take to come
// (aria.fm-f0mj).
func TestPodcastsTabIsThereAtLaunch(t *testing.T) {
	path := libraryJSON(t, `{}`)

	// The run that finds out.
	s, tt := launch(t, newFixture(), path)
	settle(tt)
	if !tt.HasText("PODCASTS") || !stored(t, path) {
		t.Fatalf("a run with podcasts followed: tabs %v, stored %v", s.libTabs(), stored(t, path))
	}

	// The next one, whose read has not answered.
	f := newFixture()
	f.holdShows = make(chan struct{})
	s, tt = launch(t, f, path)
	shot(t, tt, "podcasts-tab-first-frame")
	if !tt.HasText("PODCASTS") {
		t.Errorf("the first frame has the tabs %v", s.libTabs())
	}
	settle(tt)
	if !tt.HasText("PODCASTS") || !stored(t, path) {
		t.Errorf("while the podcasts load: tabs %v, stored %v", s.libTabs(), stored(t, path))
	}
	openGate(f.holdShows)
	settle(tt)
	if !tt.HasText("PODCASTS") {
		t.Errorf("with the podcasts in: tabs %v", s.libTabs())
	}
}

// A read that fails says nothing of what is followed.
func TestPodcastsTabOutlastsAFailedRead(t *testing.T) {
	path := libraryJSON(t, `{"podcasts":true}`)
	f := newFixture()
	f.showsErr = errUpstream
	s, tt := launch(t, f, path)
	settle(tt)
	if !tt.HasText("PODCASTS") || !stored(t, path) {
		t.Errorf("tabs %v, stored %v", s.libTabs(), stored(t, path))
	}
}

// The last podcast unfollowed elsewhere takes the tab with it, for the next
// launch too.
func TestPodcastsTabGoesWithTheLastPodcast(t *testing.T) {
	path := libraryJSON(t, `{"podcasts":true}`)
	f := newFixture()
	f.noPodcasts = true
	s, tt := launch(t, f, path)
	settle(tt)
	if tt.HasText("PODCASTS") || stored(t, path) {
		t.Errorf("tabs %v, stored %v", s.libTabs(), stored(t, path))
	}
	if s, tt = launch(t, f, path); tt.HasText("PODCASTS") {
		t.Errorf("the next first frame has the tabs %v", s.libTabs())
	}
}

// What one account followed is not the next one's.
func TestSigningOutForgetsThePodcastsTab(t *testing.T) {
	path := libraryJSON(t, `{}`)
	s, tt := launch(t, newFixture(), path)
	settle(tt)
	if !stored(t, path) {
		t.Fatal("nothing stored to forget")
	}
	edit(s, tt, func() { s.acct.signedIn = false })
	settle(tt)
	if stored(t, path) {
		t.Error("still stored after the sign-out")
	}
}

// A tab switched off in Preferences does not show for the first frames.
func TestHiddenLibraryTabsAreHiddenAtLaunch(t *testing.T) {
	f := newFixture()
	if err := f.SetLibraryTabHidden("albums", true); err != nil {
		t.Fatal(err)
	}
	s, tt := launch(t, f, libraryJSON(t, `{"podcasts":true}`))
	if tt.HasText("ALBUMS") || slices.Contains(s.libTabs(), "albums") {
		t.Errorf("the first frame has the tabs %v", s.libTabs())
	}
}
