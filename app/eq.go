package app

import (
	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
)

// --- Parametric EQ (aria.fm-q47y) ---
//
// The EQ is a 10-band RBJ peaking-biquad cascade on the local s16le
// write path (internal/audio/eq). LOCAL ONLY, like SetVolume: it shapes
// PCM heading to oto and has no Spotify-side meaning.

// GetEQPresets returns the canonical preset list (Go owns the data; the
// UI renders whatever this returns).
func (a *App) GetEQPresets() []eq.Preset {
	return eq.Presets()
}

// GetEQBands returns the band center frequencies (Hz) for slider labels.
func (a *App) GetEQBands() []float64 {
	return eq.BandFrequencies[:]
}

// SetEQ persists and immediately applies an EQ configuration. preset is
// display metadata ("flat"/"rock"/…/"custom") — the DSP runs off gains
// only. Gains are clamped to ±eq.MaxGainDB by the filter itself; a short
// gains slice leaves trailing bands flat. enabled=false bypasses the
// cascade entirely (bit-identical passthrough).
//
// Saved first, as every other setter is: a save that fails returns its
// error with the sound, the store and the file all as they were. Applied
// first, a failed save left the new curve playing over a store that held
// the old one (aria.fm-i24e.21).
func (a *App) SetEQ(enabled bool, preset string, gains []float64) error {
	if preset == "" {
		preset = "custom"
	}
	next := settings.EQSettings{Enabled: enabled, Preset: preset, Gains: gains}
	if a.settings != nil {
		if err := a.settings.Update(func(s *settings.Settings) {
			s.Audio.EQ = next
		}); err != nil {
			return err
		}
	}
	a.applyEQ(next)
	return nil
}

// applyEQ pushes a settings EQ config into the live audio path. Disabled
// pushes flat gains (full bypass) so stale curves never linger.
func (a *App) applyEQ(cfg settings.EQSettings) {
	set := a.liveEQ
	if set == nil {
		if a.audio == nil {
			return
		}
		set = a.audio.SetEQ
	}
	if !cfg.Enabled {
		set(nil)
		return
	}
	set(cfg.Gains)
}
