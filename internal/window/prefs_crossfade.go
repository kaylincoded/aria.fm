package window

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// maxCrossfade is the longest crossfade, in seconds, as App takes it.
const maxCrossfade = 12

// crossfadeRows are Preferences ▸ Playback's Crossfade and Automix
// (aria.fm-0hrx.12). Crossfade is a stepper, Off then 1 to 12 seconds, in
// display scale's grammar; where it can't work it is dimmed, takes no
// press, and a line under it says why. Automix is shown as not available,
// with the reason, as the bead asks.
func (s *Shell) crossfadeRows(p *prefs) {
	k := &s.k
	note := func() string {
		v, _, _ := load(s, "crossfade-note", func(b Backend) (string, error) { return b.CrossfadeNote(), nil })
		return v
	}
	off := s.when(func() bool { return note() != "" })
	seconds := func() int { return p.settings.Playback.Crossfade }
	set := func(n int) {
		n = min(max(n, 0), maxCrossfade)
		previous := seconds()
		if !p.loaded || off() || n == previous {
			return
		}
		p.settings.Playback.Crossfade = n
		s.prefsSave("SetCrossfade", "Couldn't save setting",
			func() { p.settings.Playback.Crossfade = previous },
			func() error { return s.b.SetCrossfade(n) })
	}
	muted := s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })
	ui.Column().Key("crossfade-dim").Style(style.Opacity(func() float32 { return dim(off(), 0.5) })).Children(func() {
		s.prefsRow("crossfade", "Crossfade", "Fades each song into the next. The songs of one album still play straight through.", func() {
			ui.Row().Style(s.segmentTrack(), style.Align(style.Center)).Children(func() {
				s.stepButton("crossfade-less", "minus", "Shorter crossfade", func() bool { return off() || seconds() <= 0 }, func() { set(seconds() - 1) })
				// Tabular width so the buttons hold still from step to step.
				textXS.on(ui.Text(s.text(func() string { return crossfadeLabel(seconds()) })).Style(style.Width(44), style.TextAlign(style.Center))).
					Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
				s.stepButton("crossfade-more", "plus", "Longer crossfade", func() bool { return off() || seconds() >= maxCrossfade }, func() { set(seconds() + 1) })
			})
		})
	})
	ui.Show(off, func() {
		textXS.on(ui.Text(s.text(note))).Key("crossfade-note").Style(style.TextColor(muted))
	})
	ui.Column().Key("automix-dim").Style(style.Opacity(0.5)).Children(func() {
		s.prefsRow("automix", "Automix", "Not available. Automix blends songs on their beats, and aria.fm's player can't read a song's beats or tempo.", func() {})
	})
}

// crossfadeLabel is the stepper's value: Off, or the seconds.
func crossfadeLabel(n int) string {
	if n <= 0 {
		return "Off"
	}
	return strconv.Itoa(n) + " s"
}
