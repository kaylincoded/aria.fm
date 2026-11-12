package main

import (
	"errors"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// App.tsx's play helpers are all runQuiet (handlePlayTrack,
// handlePlayFromLibrary, handlePlayInContext, handlePlayTrackList,
// handlePlayUris): `toast.push(formatError(e))` with no prefix, and nothing
// at all for a 403 "Restriction violated", a reconnecting or disconnected
// session, or a dead backend, which the banner already covers
// (aria.fm-i24e.19.47).

// pbFailingPlay fails every Play with err.
type pbFailingPlay struct {
	Backend
	err error
}

func (b *pbFailingPlay) Play(types.PlayRequest) error { return b.err }

func toastMessages(s *shell) []string {
	var out []string
	for _, it := range s.toasts.items {
		out = append(out, it.msg)
	}
	return out
}

func TestPlayFailureCopy(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	err := errors.New("spotify 502: bad gateway")
	s.b = &pbFailingPlay{Backend: s.b, err: err}
	s.playInContext("spotify:album:al-2", "")
	settle(tt)
	got := toastMessages(s)
	if len(got) != 1 || got[0] != formatError(err, "") {
		t.Errorf("a failed play toasts %q; the TSX says %q", got, formatError(err, ""))
	}
	for _, m := range got {
		if strings.HasPrefix(m, "Could not play") {
			t.Errorf("the toast has a prefix the TSX doesn't: %q", m)
		}
	}
	// The spinner goes with the failure (a proposed deviation: the web's
	// waits out its 3s timer).
	if s.pendingPlayURI != "" {
		t.Errorf("after the failure the Play button still spins: %q", s.pendingPlayURI)
	}
}

func TestPlayFailureIsQuietWhenTheBannerCoversIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(s *shell)
		err  error
	}{
		{"reconnecting", func(s *shell) { s.acct.session = "reconnecting" }, errors.New("spotify 502: bad gateway")},
		{"disconnected", func(s *shell) { s.acct.session = "disconnected" }, errors.New("spotify 502: bad gateway")},
		{"backend down", func(s *shell) { s.conn.backendDown = true }, errors.New("connection refused")},
		{"restriction", func(s *shell) {}, errors.New("spotify 403: Player command failed: Restriction violated")},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.b = &pbFailingPlay{Backend: s.b, err: tc.err}
		tc.set(s)
		settle(tt)
		s.toasts.items = nil
		s.playTrackList([]string{fixtureSongs[0].URI, fixtureSongs[1].URI}, "")
		settle(tt)
		if got := toastMessages(s); len(got) != 0 {
			t.Errorf("%s: a failed play toasts %q; runQuiet says nothing", tc.name, got)
		}
	}
}
