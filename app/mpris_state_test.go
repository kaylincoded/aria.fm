package app

import (
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-sfgf: an MPRIS volume write took effect and then reverted to 1.0
// within about two seconds. The write path was never the problem — it has
// been wired to SetVolume since the original MPRIS commit. The publish path
// was: it republished ps.Device.VolumePercent, the Spotify-cloud-side volume,
// which librespot pins to maximum for the whole session. So every poll
// stamped the user's setting back to full.
//
// The 2s figure in the report is the poll period.

func TestMPRISVolumeComesFromLocalNotCloud(t *testing.T) {
	// The cloud says 100 — it always does, because the session pins it.
	ps := &types.PlaybackState{IsPlaying: true}
	ps.Device.VolumePercent = 100

	st := mprisStateFor(ps, 40) // the user set 40%

	if st.Volume != 0.4 {
		t.Fatalf("Volume = %v, want 0.4 — the cloud volume is pinned to 100 and "+
			"publishing it is what reverted the user's setting", st.Volume)
	}
}

// The nil-state fallback had the same bug in constant form: a hardcoded 1.0.
func TestMPRISVolumeFallbackAlsoUsesLocal(t *testing.T) {
	st := mprisStateFor(nil, 25)
	if st.Volume != 0.25 {
		t.Fatalf("Volume = %v with no playback state, want 0.25", st.Volume)
	}
	if st.PlaybackStatus != "Stopped" {
		t.Fatalf("PlaybackStatus = %q, want Stopped", st.PlaybackStatus)
	}
}

// A write of 0 must publish as 0, not be mistaken for "unset" and replaced.
func TestMPRISVolumeZeroSurvives(t *testing.T) {
	if got := mprisStateFor(nil, 0); got.Volume != 0 {
		t.Fatalf("Volume = %v, want 0 — muted is a setting, not a missing value", got.Volume)
	}
}

func TestVolumeToUnitClamps(t *testing.T) {
	for _, tc := range []struct {
		pct  int
		want float64
	}{
		{-10, 0}, {0, 0}, {50, 0.5}, {100, 1}, {150, 1},
	} {
		if got := volumeToUnit(tc.pct); got != tc.want {
			t.Errorf("volumeToUnit(%d) = %v, want %v — MPRIS defines Volume as [0,1]", tc.pct, got, tc.want)
		}
	}
}

func TestMPRISStateMapsPlaybackFields(t *testing.T) {
	ps := &types.PlaybackState{
		IsPlaying:    true,
		ShuffleState: true,
		RepeatState:  "track",
		ProgressMs:   12_345,
		Item: &types.Track{
			ID:         "abc",
			Name:       "A Song",
			DurationMs: 210_000,
			Artists:    []types.Artist{{Name: "First"}, {Name: "Second"}},
		},
	}
	ps.Item.Album.Name = "An Album"
	ps.Item.Album.Images = []types.Image{{URL: "https://i.scdn.co/image/x"}}

	st := mprisStateFor(ps, 80)

	if st.PlaybackStatus != "Playing" {
		t.Errorf("PlaybackStatus = %q, want Playing", st.PlaybackStatus)
	}
	if !st.Shuffle {
		t.Error("Shuffle did not carry through")
	}
	if st.LoopStatus != "Track" {
		t.Errorf("LoopStatus = %q, want Track", st.LoopStatus)
	}
	// MPRIS positions are microseconds; milliseconds would be 1000x wrong.
	if st.PositionMicros != 12_345_000 {
		t.Errorf("PositionMicros = %d, want 12345000", st.PositionMicros)
	}
	if st.Metadata == nil {
		t.Fatal("Metadata is nil for a state with a track")
	}
}

// Paused is not Stopped: a client that sees Stopped may hide its controls.
func TestMPRISPausedIsNotStopped(t *testing.T) {
	st := mprisStateFor(&types.PlaybackState{IsPlaying: false}, 50)
	if st.PlaybackStatus != "Paused" {
		t.Fatalf("PlaybackStatus = %q, want Paused", st.PlaybackStatus)
	}
}
