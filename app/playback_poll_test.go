package app

import (
	"errors"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// decidePoll is pollPlayback's whole policy. Four of its eight branches exist
// because of a specific filed bug, and until now the only thing protecting
// them was the comment next to each one (aria.fm-3a7s).

func pollOnDevice(id string) *types.PlaybackState {
	ps := &types.PlaybackState{IsPlaying: true, Item: &types.Track{URI: "spotify:track:a", Name: "A"}}
	ps.Device.ID = id
	return ps
}

// connected is the baseline: signed in, connected, playing on aria.fm's own
// device. Every case below is this with one thing changed, so the table reads
// as "what makes this poll different".
func connected() pollInputs {
	return pollInputs{
		signedIn:       true,
		sessionState:   SessionConnected,
		ps:             pollOnDevice("aria-device"),
		hasLocalPlayer: true,
		ariaDeviceID:   "aria-device",
	}
}

func TestDecidePoll(t *testing.T) {
	cases := []struct {
		name string
		in   func() pollInputs
		want pollDecision
		why  string
	}{
		{
			name: "the ordinary case", want: pollPublish,
			in: connected,
		},
		{
			name: "signed out", want: pollSkip,
			in:  func() pollInputs { in := connected(); in.signedIn = false; return in },
			why: "polling while signed out would spend a request to be told so",
		},
		{
			name: "reconnecting", want: pollSkip,
			in:  func() pollInputs { in := connected(); in.sessionState = SessionReconnecting; return in },
			why: "the device is gone from Spotify's view mid-reconnect; emitting blanks the bar and snaps back",
		},
		{
			name: "disconnected", want: pollSkip,
			in: func() pollInputs { in := connected(); in.sessionState = SessionDisconnected; return in },
		},
		{
			name: "idle", want: pollSkip,
			in: func() pollInputs { in := connected(); in.sessionState = SessionIdle; return in },
		},
		{
			name: "the request failed", want: pollSkip,
			in:  func() pollInputs { in := connected(); in.fetchErr = errors.New("boom"); return in },
			why: "a failed read says nothing about playback; acting on it invents state",
		},
		{
			name: "nothing playing, with metadata held", want: pollFreeze,
			in:  func() pollInputs { in := connected(); in.ps = nil; return in },
			why: "the silent-stop shape (aria.fm-2ve) — pin the snapshot as paused rather than blank",
		},
		{
			name: "playing on another device", want: pollBlankRemote,
			in:  func() pollInputs { in := connected(); in.ps = pollOnDevice("someone-elses-phone"); return in },
			why: "the progress bar would run here while the sound comes out elsewhere",
		},
		{
			name: "aria.fm's device id not resolved yet", want: pollBlankRemote,
			in:  func() pollInputs { in := connected(); in.ariaDeviceID = ""; return in },
			why: "an unresolved id cannot be matched, so this is not known to be local",
		},
		{
			name: "controller-only build mirrors remote playback", want: pollPublish,
			in: func() pollInputs {
				in := connected()
				in.hasLocalPlayer = false
				in.ariaDeviceID = ""
				in.ps = pollOnDevice("someone-elses-phone")
				return in
			},
			why: "with no local player, mirroring remote state is all the app can do",
		},
		{
			name: "the list ended", want: pollBlankEnded,
			in:  func() pollInputs { in := connected(); in.listEnded = true; return in },
			why: "the cloud keeps reporting the finished track, so its account is ignored outright (aria.fm-bq4w)",
		},
		{
			name: "the queue just ran out", want: pollBlankExhausted,
			in: func() pollInputs {
				in := connected()
				// The local player stopped on the list's last track while the
				// cloud has already reset its cursor to something else.
				in.playerStopped = true
				in.stoppedURI = "spotify:track:the-last-one"
				return in
			},
			why: "the cursor reset is not something to show or resume",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decidePoll(tc.in())
			if got != tc.want {
				t.Fatalf("decidePoll = %v, want %v\n%s", got, tc.want, tc.why)
			}
		})
	}
}

// Order is load-bearing: a finished list playing on someone else's device must
// blank for the remote reason, not the ended one, or the log misattributes it.
func TestDecidePollChecksTheDeviceBeforeTheList(t *testing.T) {
	in := connected()
	in.ps = pollOnDevice("someone-elses-phone")
	in.listEnded = true

	if got := decidePoll(in); got != pollBlankRemote {
		t.Fatalf("decidePoll = %v, want %v", got, pollBlankRemote)
	}
}

// The local player stopped on the SAME track the cloud reports is not an
// exhausted queue — it is an ordinary pause, and blanking it would throw the
// bar away mid-track.
func TestDecidePollStoppedOnTheSameTrackIsNotExhaustion(t *testing.T) {
	in := connected()
	in.playerStopped = true
	in.stoppedURI = in.ps.Item.URI

	if got := decidePoll(in); got != pollPublish {
		t.Fatalf("decidePoll = %v, want publish — stopped on the track the cloud names is a pause", got)
	}
}

// Being signed out beats everything, including a failed request: no branch
// should be able to act on state gathered while signed out.
func TestDecidePollSignedOutWinsOverEverything(t *testing.T) {
	in := connected()
	in.signedIn = false
	in.ps = nil
	in.listEnded = true
	in.fetchErr = errors.New("boom")

	if got := decidePoll(in); got != pollSkip {
		t.Fatalf("decidePoll = %v, want skip", got)
	}
}

// The two expected failures must not log on every 2s tick, forever.
func TestShouldLogFetchError(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"no error", nil, false},
		{"no active device", webapi.ErrNoActiveDevice, false},
		{"not signed in", auth.ErrNotSignedIn, false},
		{"wrapped no-active-device", errWrap{webapi.ErrNoActiveDevice}, false},
		{"something real", errors.New("connection reset"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldLogFetchError(tc.err); got != tc.want {
				t.Fatalf("shouldLogFetchError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

type errWrap struct{ inner error }

func (e errWrap) Error() string { return "wrapped: " + e.inner.Error() }
func (e errWrap) Unwrap() error { return e.inner }

// A decision with no String case prints as a number in every failure message
// here, which makes a new branch hard to debug exactly when it is newest.
func TestPollDecisionsAreNamed(t *testing.T) {
	for d := pollSkip; d <= pollPublish; d++ {
		if d.String() == "unknown" {
			t.Errorf("decision %d has no name", int(d))
		}
	}
}
