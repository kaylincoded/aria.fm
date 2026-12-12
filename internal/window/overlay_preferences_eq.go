package window

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/audio/eq"
	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
)

// Curves saved by name (aria.fm-0hrx.19). The faders moved off a preset
// are "Custom"; beside the preset list, "Save as…" asks for a name and
// keeps the curve under it, and the list shows it after the presets from
// then on. With a kept curve chosen the same place offers Delete.

// eqChoices is what the preset list offers, in order: "custom" while the
// faders are nobody's curve, the presets, then the listener's own. known
// reports whether value is one of the last two.
func eqChoices(value string, presets []eq.Preset, curves []settings.EQCurve) (options []string, known bool) {
	for _, preset := range presets {
		known = known || preset.Name == value
	}
	_, kept := eqCurve(curves, value)
	known = known || kept
	if value == "custom" || !known {
		options = append(options, "custom")
	}
	for _, preset := range presets {
		options = append(options, preset.Name)
	}
	for _, c := range curves {
		options = append(options, c.Name)
	}
	return options, known
}

// eqCurve is the kept curve named name, in any letter case.
func eqCurve(curves []settings.EQCurve, name string) (settings.EQCurve, bool) {
	for _, c := range curves {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return settings.EQCurve{}, false
}

// eqChoiceLabel is how the list reads a choice: a kept curve by the name
// it was given, a preset by presetLabel.
func eqChoiceLabel(curves []settings.EQCurve, name string) string {
	if c, ok := eqCurve(curves, name); ok {
		return c.Name
	}
	return presetLabel(name)
}

// curveName is a typed name as App keeps it: trimmed, runs of space one.
func curveName(typed string) string { return strings.Join(strings.Fields(typed), " ") }

// curveControl stands before the preset list: "Save as…" while the faders
// are a curve nobody kept, Delete while they are one of the listener's.
func (s *Shell) curveControl(c *ui.Context, p *prefs) {
	k := &s.k
	value := p.settings.Audio.EQ.Preset
	link := func(key, label string) bool {
		b := ui.ButtonBase(c.Key(key)).PaddingX(6).PaddingY(4).Radius(rounded).Label(label)
		ink := k.MutedForeground
		if b.Hovered() {
			ink = k.Foreground
		}
		b.Children(func() { textXS.on(ui.Text(c, label)).TextColor(ink).NoWrap() })
		return b.Clicked() && p.loaded
	}
	if kept, ok := eqCurve(p.settings.Audio.EQCurves, value); ok {
		if link("curve-delete", "Delete") {
			s.deleteCurve(p, kept.Name)
		}
		return
	}
	if _, preset := eqPresetNamed(value); preset || p.curveNaming {
		return
	}
	if link("curve-save-as", "Save as…") {
		p.curveNaming, p.curveName = true, ""
	}
}

// eqPresetNamed reports whether name is one of the presets.
func eqPresetNamed(name string) (eq.Preset, bool) {
	for _, preset := range eq.Presets() {
		if preset.Name == name {
			return preset, true
		}
	}
	return eq.Preset{}, false
}

// curveNameRow is the name being asked for: a field, Save and Cancel, on a
// line of their own under the preset list. Enter saves.
func (s *Shell) curveNameRow(c *ui.Context, p *prefs) {
	if !p.curveNaming {
		return
	}
	k := &s.k
	name := curveName(p.curveName)
	ui.Row(c).Key("curve-name-row").Gap(8).AlignItems(ui.Center).Children(func() {
		in := s.dialogInput(textSM.on(ui.TextInputBase(c.Key("curve-name"), &p.curveName).
			Label("Curve name").Placeholder("Name this curve"))).Grow(1).Basis(0).MinWidth(0).AutoFocus()
		save := in.Submitted()
		cancel := ui.ButtonBase(c.Key("curve-cancel")).PaddingX(12).PaddingY(6).Label("Cancel")
		ink := theme.WithAlpha(k.MutedForeground, 0.8)
		if cancel.Hovered() {
			ink = k.Foreground
		}
		if cancel.Clicked() {
			p.curveNaming, p.curveName = false, ""
		}
		cancel.Children(func() { textXS.on(ui.Text(c, "Cancel")).TextColor(ink) })
		// Not the brand pill: rose is playback's, and this keeps a name.
		keep := ui.ButtonBase(c.Key("curve-save")).PaddingX(14).PaddingY(6).Radius(roundFull).
			Label("Save").Disabled(name == "").BorderWidth(1).BorderColor(k.Border)
		bg := k.Secondary
		if keep.Hovered() && name != "" {
			bg = theme.WithAlpha(k.Foreground, 0.12)
		}
		if keep.Clicked() {
			save = true
		}
		keep.Background(bg).Opacity(dim(name == "", 0.4)).Children(func() {
			textXS.on(ui.Text(c, "Save")).TextColor(k.Foreground)
		})
		if save && name != "" && p.loaded {
			s.saveCurve(p, name)
		}
	})
}

// saveCurve keeps the faders as they stand under name and chooses it. The
// change shows at once; a save that fails puts the list and the choice
// back and says why (a preset's name, or too many kept).
func (s *Shell) saveCurve(p *prefs, name string) {
	// App stores the gains and the choice with the curve, so a fader move
	// still inside its debounce has nothing left to write.
	p.eqDue = time.Time{}
	p.eqSaves++
	gains := append([]float64(nil), p.gains...)
	before, chosen := p.settings.Audio.EQCurves, p.settings.Audio.EQ.Preset
	curves := slices.Clone(before)
	kept := settings.EQCurve{Name: name, Gains: gains}
	if at := slices.IndexFunc(curves, func(c settings.EQCurve) bool { return strings.EqualFold(c.Name, name) }); at >= 0 {
		curves[at] = kept
	} else {
		curves = append(curves, kept)
	}
	p.settings.Audio.EQCurves = curves
	p.settings.Audio.EQ.Preset = name
	p.settings.Audio.EQ.Gains = append([]float64(nil), gains...)
	p.curveNaming, p.curveName = false, ""
	s.prefsSave("SaveEQCurve", "Couldn't save curve",
		func() { p.settings.Audio.EQCurves, p.settings.Audio.EQ.Preset = before, chosen },
		func() error { return s.b.SaveEQCurve(name, gains) })
}

// deleteCurve forgets a kept curve. The one playing keeps its sound and
// is called Custom, so it can be saved again.
func (s *Shell) deleteCurve(p *prefs, name string) {
	before, chosen := p.settings.Audio.EQCurves, p.settings.Audio.EQ.Preset
	p.settings.Audio.EQCurves = slices.DeleteFunc(slices.Clone(before), func(c settings.EQCurve) bool {
		return strings.EqualFold(c.Name, name)
	})
	if strings.EqualFold(chosen, name) {
		p.settings.Audio.EQ.Preset = "custom"
	}
	s.prefsSave("DeleteEQCurve", "Couldn't delete curve",
		func() { p.settings.Audio.EQCurves, p.settings.Audio.EQ.Preset = before, chosen },
		func() error { return s.b.DeleteEQCurve(name) })
}
