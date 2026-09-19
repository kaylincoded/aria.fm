package app

import (
	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
)

// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// --- Parametric EQ (aria.fm-q47y) ---
//
// The EQ is a 10-band RBJ peaking-biquad cascade on the local s16le
// write path (internal/audio/eq). LOCAL ONLY, like SetVolume: it shapes
// PCM heading to oto and has no Spotify-side meaning.

// GetEQPresets returns the canonical preset list (Go owns the data; the
// frontend renders whatever this returns).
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
func (a *App) SetEQ(enabled bool, preset string, gains []float64) error {
	if preset == "" {
		preset = "custom"
	}
	next := settings.EQSettings{Enabled: enabled, Preset: preset, Gains: gains}
	a.applyEQ(next)
	if a.settings == nil {
		return nil
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.Audio.EQ = next
	})
}

// applyEQ pushes a settings EQ config into the live audio path. Disabled
// pushes flat gains (full bypass) so stale curves never linger.
func (a *App) applyEQ(cfg settings.EQSettings) {
	if a.audio == nil {
		return
	}
	if !cfg.Enabled {
		a.audio.SetEQ(nil)
		return
	}
	a.audio.SetEQ(cfg.Gains)
}
