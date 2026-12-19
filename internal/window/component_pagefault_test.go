package window

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/webapi"
)

// Which of the three pages a failed load gets, and the line under its
// title: only an answer's own status says missing or withheld, and the
// line of a failed load says no more than is known of it.
func TestWhatAPageThatCannotBeShownSays(t *testing.T) {
	sent := &url.Error{Op: "Get", URL: "https://example.invalid/x", Err: errors.New("dial tcp: no route to host")}
	for _, c := range []struct {
		what  string
		err   error
		fault pageFault
		title string
		hint  string
	}{
		{"a 404", &webapi.APIError{Status: 404, Message: "Not found"}, faultMissing,
			"Nothing here.", "The link may be wrong, or what it led to was removed."},
		{"a 404 wrapped on its way up", fmt.Errorf("album: %w", &webapi.APIError{Status: 404}), faultMissing,
			"Nothing here.", "The link may be wrong, or what it led to was removed."},
		{"a 451", &webapi.APIError{Status: 451}, faultRegion,
			"Not available in your country.", "The music service does not offer this where your account is registered."},
		{"a 500", &webapi.APIError{Status: 500}, faultLoad,
			"This page could not be loaded.", "The music service answered with an error."},
		{"a 429", &webapi.APIError{Status: 429}, faultLoad,
			"This page could not be loaded.", "The music service answered with an error."},
		{"a 403", &webapi.APIError{Status: 403}, faultLoad,
			"This page could not be loaded.", "The music service answered with an error."},
		{"a request that got no answer", fmt.Errorf("webapi: GET /x: %w", sent), faultLoad,
			"This page could not be loaded.", "The music service did not answer."},
		{"an error that says neither", errors.New("no station for that seed"), faultLoad,
			"This page could not be loaded.", ""},
		{"an error whose text has a status in it", errors.New("404: gone"), faultLoad,
			"This page could not be loaded.", ""},
	} {
		title, hint := faultCopy(c.err)
		if got := faultOf(c.err); got != c.fault || title != c.title || hint != c.hint {
			t.Errorf("%s: fault %d, %q, %q; want %d, %q, %q", c.what, got, title, hint, c.fault, c.title, c.hint)
		}
	}
}

// faultPills are the centers of the pills under a fault page's words,
// left to right: one for a row of one, two for a row of two. The strip's
// Back and the sidebar's Library have the same names, so the page's are
// found by where they stand, centered under the line over them.
func faultPills(t *testing.T, tt *ui.Tester, over string, n int) [][2]float32 {
	t.Helper()
	line := place(t, tt, over)
	// EmptyState's gap of 12, the action's margin of 4, half a pill of 36.
	x, y := line.X+line.W/2, line.Y+line.H+12+4+18
	if n == 1 {
		return [][2]float32{{x, y}}
	}
	return [][2]float32{{x - 40, y}, {x + 30, y}}
}

// A missing page says so in place of the error's text, and offers the way
// back and the top of the Library; nothing on it tries again.
func TestAMissingPageOffersBackAndTheLibrary(t *testing.T) {
	for _, r := range []route{{kind: "album", id: "al-nope"}, {kind: "artist", id: "ar-nope"}, {kind: "playlist", id: "pl-nope"}} {
		t.Run(r.kind, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
			settleMotion(tt)
			onShell(s, tt, func() { s.navigate(r) })
			settleMotion(tt)
			for _, want := range []string{"Nothing here.", "The link may be wrong, or what it led to was removed."} {
				if !tt.HasText(want) {
					t.Fatalf("no %q among %q", want, tt.Texts())
				}
			}
			if tt.HasText("Try again") {
				t.Error("a missing page offers to try again")
			}
			for _, text := range tt.Texts() {
				if strings.Contains(text, "404") || strings.Contains(text, "nope") {
					t.Errorf("the page shows the error's own text: %q", text)
				}
			}
			// One surface: the page says it, and no toast says it again.
			if n := len(s.toasts.items); n != 0 {
				t.Errorf("%d toasts beside the page, the first %q", n, s.toasts.items[0].msg)
			}
			pills := faultPills(t, tt, "The link may be wrong, or what it led to was removed.", 2)
			tt.ClickAt(ui.Point{X: pills[0][0], Y: pills[0][1]})
			settleMotion(tt)
			if got := s.nav.current(); got.kind != "album" || got.id != "al-1" {
				t.Fatalf("the page's Back went to %+v", got)
			}
			tt.Key(ui.Alt, ui.KeyRight)
			settleMotion(tt)
			pills = faultPills(t, tt, "The link may be wrong, or what it led to was removed.", 2)
			tt.ClickAt(ui.Point{X: pills[1][0], Y: pills[1][1]})
			settleMotion(tt)
			if got := s.nav.current(); got.kind != "library" {
				t.Errorf("the page's Library went to %+v", got)
			}
			// Back returns to the page before the missing one, never to
			// it (aria.fm-hjy1: a section switch is a step Back undoes;
			// it used to leave no way back at all).
			onShell(s, tt, func() { s.nav.back() })
			settleMotion(tt)
			if got := s.nav.current(); got.kind != "album" || got.id != "al-1" {
				t.Errorf("Back from the Library went to %+v, not the page before the missing one", got)
			}
		})
	}
}

// A page the account's country may not have says so and offers the way
// back alone.
func TestAWithheldPageOffersBack(t *testing.T) {
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.with = map[string]error{"GetPlaylist": &webapi.APIError{Status: 451, Message: "Unavailable For Legal Reasons"}}
		b.fail(true, "GetPlaylist")
	})
	onShell(s, tt, func() { s.navigate(route{kind: "playlist", id: "pl-1"}) })
	settleMotion(tt)
	hint := "The music service does not offer this where your account is registered."
	for _, want := range []string{"Not available in your country.", hint} {
		if !tt.HasText(want) {
			t.Fatalf("no %q among %q", want, tt.Texts())
		}
	}
	if tt.HasText("Try again") {
		t.Error("a withheld page offers to try again")
	}
	pill := faultPills(t, tt, hint, 1)[0]
	tt.ClickAt(ui.Point{X: pill[0], Y: pill[1]})
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "library" {
		t.Errorf("the page's Back went to %+v", got)
	}
}

// A load that failed offers Try again, which asks once more for what
// failed and shows the page when it comes.
func TestAFailedPageTriesAgain(t *testing.T) {
	for _, tc := range []struct {
		kind, id, call, shows string
	}{
		{"album", "al-1", "GetAlbum", "Creature In The Black Night"},
		{"artist", fixtureArtistID, "GetArtist", "Popular"},
		{"playlist", "pl-1", "GetPlaylist", "Play"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
			b.fail(true, tc.call)
			onShell(s, tt, func() { s.navigate(route{kind: tc.kind, id: tc.id}) })
			settleMotion(tt)
			if !tt.HasText("This page could not be loaded.") {
				t.Fatalf("no failure state: %q", tt.Texts())
			}
			// The fixture's failure says neither that the request got no
			// answer nor that the answer was an error, and the page says
			// neither.
			for _, line := range []string{"The music service did not answer.", "The music service answered with an error."} {
				if tt.HasText(line) {
					t.Errorf("the page says %q of an error that does not", line)
				}
			}
			if n := len(s.toasts.items); n != 0 {
				t.Errorf("%d toasts beside the page, the first %q", n, s.toasts.items[0].msg)
			}
			// Still failing: one more request, and the page again.
			if err := tt.Click("Try again"); err != nil {
				t.Fatal(err)
			}
			settleMotion(tt)
			if n := b.count(tc.call); n != 2 || !tt.HasText("This page could not be loaded.") {
				t.Fatalf("Try again while it still fails: %s called %d times, page %q", tc.call, n, tt.Texts())
			}
			b.fail(false, tc.call)
			if err := tt.Click("Try again"); err != nil {
				t.Fatal(err)
			}
			settleMotion(tt)
			if tt.HasText("This page could not be loaded.") || !tt.HasText(tc.shows) {
				t.Errorf("after the backend came back Try again shows %q", tt.Texts())
			}
			if n := b.count(tc.call); n != 3 {
				t.Errorf("%s called %d times over three tries, want 3", tc.call, n)
			}
		})
	}
}
