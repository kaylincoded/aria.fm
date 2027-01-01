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

// themeFade is a cross-fade in flight: from and to the tokens, since at,
// over dur on ease. A theme picked in Preferences fades on the view
// transition's clock; a song's colors on the cover's (covercolor.go). One
// fade moves every token, so whatever moves at once moves on one clock and
// one curve, and a fade started over another starts from where the first
// had got to.
type themeFade struct {
	from, to theme.Tokens
	at       time.Time
	dur      time.Duration
	ease     func(float32) float32
	// last is the frame before, frames how many the fade has had and gap the
	// longest wait between two: what the log says of a fade that stuttered.
	last   time.Time
	frames int
	gap    time.Duration
}

// fadeStutter is a wait between two frames of a fade long enough to see:
// three frames at 60 Hz.
const fadeStutter = 50 * time.Millisecond

// fadeTheme applies ref as applyTheme does, then fades the tokens to it
// from where they were, frame by frame while the fade runs.
func (s *Shell) fadeTheme(ref string) {
	from := s.k
	s.fadeTokens(from, s.themeTarget(ref), themeFadeDur, themeFadeEase)
}

// fadeTokens fades the window's tokens from from to to, over dur on ease,
// frame by frame. Reduced motion is instant.
func (s *Shell) fadeTokens(from, to theme.Tokens, dur time.Duration, ease func(float32) float32) {
	t := s.theme()
	// The fade starts on the first frame it steps, which draws the old
	// theme, as a view transition's first frame is the old page's
	// snapshot. Not from s.now: the revert of a failed save fades back
	// from an update, which moves no s.now, and a stale start would cut
	// the fade short (aria.fm-gt8g).
	t.fade = &themeFade{from: from, to: to, dur: dur, ease: ease}
	s.k = from
	// The fade moves on the window's frame clock, which runs only while a
	// fade does (aria.fm-gt8g): the loop stops when stepThemeFade says the
	// fade has ended, and the next fade starts it again.
	if t.fadeLoop == nil {
		t.fadeLoop = ui.OnFrame(func(f ui.Frame) bool { return s.stepThemeFade(f.Now) })
	} else {
		t.fadeLoop.Start()
	}
}

// stepThemeFade sets the tokens for the frame at now of a cross-fade, and
// says whether the fade goes on into the next frame. Each step is a write:
// the revision after it shows the tokens.
func (s *Shell) stepThemeFade(now time.Time) bool {
	t := s.theme()
	f := t.fade
	if f == nil {
		return false
	}
	if f.at.IsZero() {
		f.at = now
	} else {
		f.frames, f.gap = f.frames+1, max(f.gap, now.Sub(f.last))
	}
	f.last = now
	p := float32(now.Sub(f.at)) / float32(f.dur)
	if p >= 1 || reduceMotion() {
		s.k, t.fade = f.to, nil
		if f.gap >= fadeStutter {
			uiLog.Info("a color fade dropped frames", "frames", f.frames, "over_ms", f.dur.Milliseconds(), "longest_wait_ms", f.gap.Milliseconds())
		}
		s.touch()
		return false
	}
	s.k = lerpTokens(f.from, f.to, f.ease(max(p, 0)))
	s.touch()
	return true
}

func lerpColor(a, b style.Color, t float32) style.Color {
	if a == b {
		return a
	}
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	// style.RGBA, not a literal: a literal leaves the color unset, and a
	// style ignores it.
	return style.RGBA(l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), float32(l(a.A, b.A))/255)
}

// lerpTokens blends every token, field for field.
func lerpTokens(a, b theme.Tokens, t float32) theme.Tokens {
	return theme.Tokens{
		Background:      lerpColor(a.Background, b.Background, t),
		Foreground:      lerpColor(a.Foreground, b.Foreground, t),
		Card:            lerpColor(a.Card, b.Card, t),
		Chrome:          lerpColor(a.Chrome, b.Chrome, t),
		Bar:             lerpColor(a.Bar, b.Bar, t),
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
		Playing:         lerpColor(a.Playing, b.Playing, t),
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
		Wash:            lerpColor(a.Wash, b.Wash, t),
		Glow:            lerpColor(a.Glow, b.Glow, t),
	}
}
