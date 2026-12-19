package window

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
// Which one, if either, follows the choice: the control is made anew when
// it changes.
func (s *Shell) curveControl(p *prefs) {
	k := &s.k
	link := func(key, label string, press func()) {
		b := ui.ButtonBase().Key(key).Style(style.Padding(4, 6, 4, 6), style.Radius(rounded)).Label(label)
		b.Style(s.inkHover(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
		b.OnClick(s.act(func() {
			if p.loaded {
				press()
			}
		}))
		b.Children(func() {
			textXS.on(ui.Text(label)).Style(style.NoWrap(true))
		})
	}
	ui.DynamicOn(bind(s, func() string {
		value := p.settings.Audio.EQ.Preset
		if kept, ok := eqCurve(p.settings.Audio.EQCurves, value); ok {
			return "delete:" + kept.Name
		}
		if _, preset := eqPresetNamed(value); preset || p.curveNaming {
			return ""
		}
		return "save"
	}), func(mode string) {
		switch {
		case mode == "save":
			link("curve-save-as", "Save as…", func() {
				p.curveNaming, p.curveName = true, ""
			})
		case strings.HasPrefix(mode, "delete:"):
			name := strings.TrimPrefix(mode, "delete:")
			link("curve-delete", "Delete", func() {
				s.deleteCurve(p, name)
			})
		}
	})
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
// line of their own under the preset list, shown while it is asked for.
// Enter saves.
func (s *Shell) curveNameRow(p *prefs) {
	k := &s.k
	ui.Show(s.when(func() bool { return p.curveNaming }), func() {
		name := s.text(func() string { return curveName(p.curveName) })
		save := s.act(func() {
			if n := curveName(p.curveName); n != "" && p.loaded {
				s.saveCurve(p, n)
			}
		})
		typed := fieldSignal(s, &p.curveName)
		ui.Row().Key("curve-name-row").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			s.dialogInput(textSM.on(ui.TextInputBase(typed).
				Placeholder("Name this curve").OnSubmit(save).Key("curve-name").
				Label("Curve name"))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).AutoFocus()
			cancel := ui.ButtonBase().Key("curve-cancel").Style(style.Padding(6, 12, 6, 12)).Label("Cancel")
			cancel.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			cancel.OnClick(s.act(func() {
				p.curveNaming, p.curveName = false, ""
			}))
			cancel.Children(func() {
				textXS.on(ui.Text("Cancel"))
			})
			// Not the brand pill: rose is playback's, and this keeps a name.
			empty := func() bool { return name() == "" }
			keep := ui.ButtonBase().Key("curve-save").Style(style.Padding(6, 14, 6, 14), style.Radius(roundFull), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).
				Label("Save").Disabled(empty).DimDisabled(false)
			keep.Style(s.restyle(func() style.Attr {
				return style.Of(style.Background(k.Secondary), style.TextColor(k.Foreground),
					style.Hover(style.Background(theme.WithAlpha(k.Foreground, 0.12))),
					style.Disabled(style.Background(k.Secondary)))
			}))
			keep.OnClick(save)
			keep.Style(ui.LiveOpacity(func() float32 { return dim(empty(), 0.4) })).Children(func() {
				textXS.on(ui.Text("Save"))
			})
		})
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
