package main

import (
	"time"

	"github.com/egoist/mygo/ui"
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
	from, to tokens
	at       time.Time
}

// fadeTheme applies ref as applyTheme does, then fades the tokens to it
// from where they were.
func (s *shell) fadeTheme(ref string) {
	from := s.k
	s.applyTheme(ref)
	s.theme().fade = &themeFade{from: from, to: s.k, at: s.now}
	s.k = from
}

// stepThemeFade sets the tokens for this frame of a cross-fade, and asks
// for the next one until it ends.
func (s *shell) stepThemeFade(c *ui.Context) {
	t := s.theme()
	f := t.fade
	if f == nil {
		return
	}
	p := float32(c.Now().Sub(f.at)) / float32(themeFadeDur)
	if p >= 1 || reduceMotion(c) {
		s.k, t.fade = f.to, nil
		return
	}
	s.k = lerpTokens(f.from, f.to, themeFadeEase(max(p, 0)))
	c.After(16 * time.Millisecond)
}

func lerpColor(a, b ui.Color, t float32) ui.Color {
	if a == b {
		return a
	}
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return ui.Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

// lerpTokens blends every token, field for field.
func lerpTokens(a, b tokens, t float32) tokens {
	return tokens{
		background:      lerpColor(a.background, b.background, t),
		foreground:      lerpColor(a.foreground, b.foreground, t),
		card:            lerpColor(a.card, b.card, t),
		cardFg:          lerpColor(a.cardFg, b.cardFg, t),
		popover:         lerpColor(a.popover, b.popover, t),
		popoverFg:       lerpColor(a.popoverFg, b.popoverFg, t),
		muted:           lerpColor(a.muted, b.muted, t),
		mutedForeground: lerpColor(a.mutedForeground, b.mutedForeground, t),
		secondary:       lerpColor(a.secondary, b.secondary, t),
		secondaryFg:     lerpColor(a.secondaryFg, b.secondaryFg, t),
		secondaryPress:  lerpColor(a.secondaryPress, b.secondaryPress, t),
		accent:          lerpColor(a.accent, b.accent, t),
		accentFg:        lerpColor(a.accentFg, b.accentFg, t),
		border:          lerpColor(a.border, b.border, t),
		borderHover:     lerpColor(a.borderHover, b.borderHover, t),
		input:           lerpColor(a.input, b.input, t),
		primary:         lerpColor(a.primary, b.primary, t),
		primaryFg:       lerpColor(a.primaryFg, b.primaryFg, t),
		primaryHover:    lerpColor(a.primaryHover, b.primaryHover, t),
		ring:            lerpColor(a.ring, b.ring, t),
		warning:         lerpColor(a.warning, b.warning, t),
		destructive:     lerpColor(a.destructive, b.destructive, t),
		destructiveFg:   lerpColor(a.destructiveFg, b.destructiveFg, t),
		scrim:           lerpColor(a.scrim, b.scrim, t),
		scrimArtwork:    lerpColor(a.scrimArtwork, b.scrimArtwork, t),
		mark:            lerpColor(a.mark, b.mark, t),
		markDot:         lerpColor(a.markDot, b.markDot, t),
		onArtwork:       lerpColor(a.onArtwork, b.onArtwork, t),
		success:         lerpColor(a.success, b.success, t),
	}
}
