package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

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
	a.shapeSoloist()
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

// --- Curves saved by name (aria.fm-0hrx.19) ---
//
// A listener who has moved the faders to a curve of their own can keep it
// under a name and come back to it from the preset list. The curves are a
// local setting, like the EQ itself.

const (
	// eqCurveNameMax is the longest name a curve takes, in characters: what
	// the preset list shows on one line.
	eqCurveNameMax = 32
	// eqCurvesMax is how many curves are kept.
	eqCurvesMax = 24
)

// eqCurveName is name as a curve is stored under it: trimmed, runs of
// space made one. It is refused when empty or too long, and when it reads
// as "Custom" or one of the presets does, since the list could not tell
// the two apart.
func eqCurveName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errors.New("a curve needs a name")
	}
	if utf8.RuneCountInString(name) > eqCurveNameMax {
		return "", fmt.Errorf("a curve's name is %d characters at most", eqCurveNameMax)
	}
	reads := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", " ")) }
	taken := []string{"custom"}
	for _, p := range eq.Presets() {
		taken = append(taken, p.Name)
	}
	for _, t := range taken {
		if reads(name) == reads(t) {
			return "", fmt.Errorf("%q is a preset's name", name)
		}
	}
	return name, nil
}

// SaveEQCurve keeps gains under name and makes it the curve playing: the
// preset list shows the name. A curve of that name already kept, in any
// letter case, is replaced. Gains are clamped to ±eq.MaxGainDB and to the
// bands there are. Saved before it is applied, as SetEQ is.
func (a *App) SaveEQCurve(name string, gains []float64) error {
	name, err := eqCurveName(name)
	if err != nil {
		return err
	}
	kept := make([]float64, eq.BandCount)
	for i := range kept {
		if i < len(gains) {
			kept[i] = min(max(gains[i], -eq.MaxGainDB), eq.MaxGainDB)
		}
	}
	var next settings.EQSettings
	full := false
	if err := a.updateSettings(func(s *settings.Settings) {
		// A new slice: a reader may hold the old one.
		curves := slices.Clone(s.Audio.EQCurves)
		at := slices.IndexFunc(curves, func(c settings.EQCurve) bool { return strings.EqualFold(c.Name, name) })
		switch {
		case at >= 0:
			curves[at] = settings.EQCurve{Name: name, Gains: kept}
		case len(curves) >= eqCurvesMax:
			full = true
			next = s.Audio.EQ
			return
		default:
			curves = append(curves, settings.EQCurve{Name: name, Gains: kept})
		}
		s.Audio.EQCurves = curves
		s.Audio.EQ.Preset = name
		s.Audio.EQ.Gains = slices.Clone(kept)
		next = s.Audio.EQ
	}); err != nil {
		return err
	}
	if full {
		return fmt.Errorf("%d curves are kept at most; delete one first", eqCurvesMax)
	}
	a.applyEQ(next)
	return nil
}

// DeleteEQCurve forgets the curve kept under name. Deleting the one playing
// leaves its sound as it is and calls it custom; a name nothing is kept
// under is no error.
func (a *App) DeleteEQCurve(name string) error {
	return a.updateSettings(func(s *settings.Settings) {
		s.Audio.EQCurves = slices.DeleteFunc(slices.Clone(s.Audio.EQCurves), func(c settings.EQCurve) bool {
			return strings.EqualFold(c.Name, name)
		})
		if len(s.Audio.EQCurves) == 0 {
			s.Audio.EQCurves = nil
		}
		if strings.EqualFold(s.Audio.EQ.Preset, name) {
			s.Audio.EQ.Preset = "custom"
		}
	})
}
