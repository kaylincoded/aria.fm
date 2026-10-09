package app

import (
	"aria.fm/internal/mpris"
	"aria.fm/pkg/types"
)

// mprisStateFor translates a playback snapshot into the state MPRIS
// publishes. Kept separate from pushMPRISState so it is testable without a
// D-Bus connection (aria.fm-eav8).
//
// localVolume is the persisted local playback volume in [0,100].
func mprisStateFor(ps *types.PlaybackState, localVolume int) mpris.State {
	st := mpris.State{
		PlaybackStatus: "Stopped",
		LoopStatus:     "None",
		// NOT ps.Device.VolumePercent: librespot pins the cloud-side volume
		// to maximum, so it would reset every MPRIS volume write to 1.0
		// (aria.fm-sfgf).
		Volume:        volumeToUnit(localVolume),
		CanPlay:       true,
		CanPause:      true,
		CanGoNext:     true,
		CanGoPrevious: true,
		CanSeek:       true,
	}
	if ps == nil {
		return st
	}

	if ps.IsPlaying {
		st.PlaybackStatus = "Playing"
	} else {
		st.PlaybackStatus = "Paused"
	}
	st.LoopStatus = repeatToLoopStatus(ps.RepeatState)
	st.Shuffle = ps.ShuffleState
	st.PositionMicros = int64(ps.ProgressMs) * 1000

	if ps.Item != nil {
		artists := make([]string, 0, len(ps.Item.Artists))
		for _, ar := range ps.Item.Artists {
			artists = append(artists, ar.Name)
		}
		var artURL string
		if imgs := ps.Item.Album.Images; len(imgs) > 0 {
			artURL = imgs[0].URL
		}
		st.Metadata = mpris.BuildMetadata(
			ps.Item.ID,
			ps.Item.Name,
			ps.Item.Album.Name,
			artists,
			nil,
			int64(ps.Item.DurationMs)*1000,
			artURL,
		)
	}
	return st
}

// volumeToUnit converts a [0,100] percentage to the [0.0,1.0] MPRIS expects,
// clamping rather than publishing a value the spec does not allow.
func volumeToUnit(pct int) float64 {
	switch {
	case pct < 0:
		return 0
	case pct > 100:
		return 1
	default:
		return float64(pct) / 100.0
	}
}
