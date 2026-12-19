package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// v0.8.2's lib/theme/apply.ts swapped a theme picked in Preferences inside a
// view transition: the browser's default cross-fade, 250ms ease, the old
// page's bitmap over the new. Here every color token goes from the old theme's to
// the new one's on the same curve, which for flat colors is the same blend.
// The boot-time apply (animate: false) and reduced motion are instant.

const themeFadeDur = 250 * time.Millisecond

// themeFadeEase is CSS's ease, the view transition's default.
var themeFadeEase = ui.CubicBezier(0.25, 0.1, 0.25, 1)

// themeFade is a cross-fade in flight: from and to the tokens, since at.
type themeFade struct {
	from, to theme.Tokens
	at       time.Time
}

// fadeTheme applies ref as applyTheme does, then fades the tokens to it
// from where they were.
func (s *Shell) fadeTheme(ref string) {
	from := s.k
	s.applyTheme(ref)
	s.theme().fade = &themeFade{from: from, to: s.k, at: s.now}
	s.k = from
}

// stepThemeFade sets the tokens for this frame of a cross-fade, and asks
// for the next one until it ends.
func (s *Shell) stepThemeFade() {
	c := ui.Current()
	t := s.theme()
	f := t.fade
	if f == nil {
		return
	}
	p := float32(c.Now().Sub(f.at)) / float32(themeFadeDur)
	if p >= 1 || reduceMotion() {
		s.k, t.fade = f.to, nil
		return
	}
	s.k = lerpTokens(f.from, f.to, themeFadeEase(max(p, 0)))
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(16 * time.Millisecond)
}

func lerpColor(a, b style.Color, t float32) style.Color {
	if a == b {
		return a
	}
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return style.Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

// lerpTokens blends every token, field for field.
func lerpTokens(a, b theme.Tokens, t float32) theme.Tokens {
	return theme.Tokens{
		Background:      lerpColor(a.Background, b.Background, t),
		Foreground:      lerpColor(a.Foreground, b.Foreground, t),
		Card:            lerpColor(a.Card, b.Card, t),
		CardFg:          lerpColor(a.CardFg, b.CardFg, t),
		Popover:         lerpColor(a.Popover, b.Popover, t),
		PopoverFg:       lerpColor(a.PopoverFg, b.PopoverFg, t),
		Muted:           lerpColor(a.Muted, b.Muted, t),
		MutedForeground: lerpColor(a.MutedForeground, b.MutedForeground, t),
		Secondary:       lerpColor(a.Secondary, b.Secondary, t),
		SecondaryFg:     lerpColor(a.SecondaryFg, b.SecondaryFg, t),
		SecondaryPress:  lerpColor(a.SecondaryPress, b.SecondaryPress, t),
		Accent:          lerpColor(a.Accent, b.Accent, t),
		AccentFg:        lerpColor(a.AccentFg, b.AccentFg, t),
		Border:          lerpColor(a.Border, b.Border, t),
		BorderHover:     lerpColor(a.BorderHover, b.BorderHover, t),
		Input:           lerpColor(a.Input, b.Input, t),
		Primary:         lerpColor(a.Primary, b.Primary, t),
		PrimaryFg:       lerpColor(a.PrimaryFg, b.PrimaryFg, t),
		PrimaryHover:    lerpColor(a.PrimaryHover, b.PrimaryHover, t),
		Ring:            lerpColor(a.Ring, b.Ring, t),
		Warning:         lerpColor(a.Warning, b.Warning, t),
		Destructive:     lerpColor(a.Destructive, b.Destructive, t),
		DestructiveFg:   lerpColor(a.DestructiveFg, b.DestructiveFg, t),
		Scrim:           lerpColor(a.Scrim, b.Scrim, t),
		ScrimArtwork:    lerpColor(a.ScrimArtwork, b.ScrimArtwork, t),
		Mark:            lerpColor(a.Mark, b.Mark, t),
		MarkDot:         lerpColor(a.MarkDot, b.MarkDot, t),
		OnArtwork:       lerpColor(a.OnArtwork, b.OnArtwork, t),
		Success:         lerpColor(a.Success, b.Success, t),
		Positive:        lerpColor(a.Positive, b.Positive, t),
		PositiveTint:    lerpColor(a.PositiveTint, b.PositiveTint, t),
		Negative:        lerpColor(a.Negative, b.Negative, t),
		NegativeTint:    lerpColor(a.NegativeTint, b.NegativeTint, t),
		StatStrip:       lerpColor(a.StatStrip, b.StatStrip, t),
		PrimaryInk:      lerpColor(a.PrimaryInk, b.PrimaryInk, t),
	}
}
