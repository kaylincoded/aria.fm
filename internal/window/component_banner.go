package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
)

// ConnectionBanner.tsx: a slim strip at the top of the main pane, above the
// BackBar. Four visible states across the two connectivity axes.
//
// From the librespot session:
//
//	reconnecting — backoff retry in flight, with a countdown
//	disconnected — backoff exhausted, manual retry only
//	connecting   — initial bring-up, shown only if it lingers past the
//	               fast-path budget, so a clean cold start never flashes
//	               the spinner
//
// From reachability, which is not a session state at all:
//
//	unreachable  — the backend is alive and Spotify does not answer it,
//	               which is what a cable pull produces while the session
//	               still reads connected (aria.fm-a8t)
//
//	quota        — the service answers and refuses: the listener's own Client
//	               ID has used up its requests (aria.fm-bgo2)
//
// idle and connected with Spotify answering draw nothing. Precedence is
// stripKind's, in reach.go.
const (
	// Cold-start connecting takes ~2s, so the reveal floor sits above it; a
	// fast reconnect (2-4s, resuming at the saved position) should be
	// invisible altogether.
	revealConnecting   = 3 * time.Second
	revealReconnecting = 4 * time.Second
)

// connectionBanner is the strip. The shell calls it once: which strip
// shows follows the session and reachability, and the clock wakes it for
// what time alone changes, a strip's reveal floor and the ages and
// countdowns it shows each second (aria.fm-gt8g).
func (s *Shell) connectionBanner() {
	c := ui.Current()
	k := &s.k
	// wake moves when the clock has something to show: now reads it, so
	// every binding that tells time runs again.
	wake := ui.NewSignal(0)
	now := func() time.Time {
		wake.Get()
		return c.Now()
	}
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	kindAt := func(n time.Time) string {
		if !s.acct.signedIn {
			return ""
		}
		return stripKind(s.acct.session, s.conn.reach.State,
			s.revealed(app.SessionConnecting, revealConnecting, n),
			s.revealed(app.SessionReconnecting, revealReconnecting, n))
	}
	kind := bind(s, func() string { return kindAt(now()) })
	// The next wake: a reveal floor's end, and a second on while a strip
	// shows an age or a countdown. The unreachable strip ticks once a
	// second only while it shows its age: the backend sends an instant, not
	// an age, so the view owns the clock (aria.fm-tebo).
	type alarm struct {
		in   time.Duration
		wake int
	}
	ui.Watch(bind(s, func() alarm {
		n := now()
		var in time.Duration
		soon := func(d time.Duration) {
			if d > 0 && (in == 0 || d < in) {
				in = d
			}
		}
		if s.acct.signedIn {
			soon(s.revealIn(app.SessionConnecting, revealConnecting, n))
			soon(s.revealIn(app.SessionReconnecting, revealReconnecting, n))
			if kd := kindAt(n); kd == stripUnreachable || kd == stripReconnecting {
				soon(time.Second)
			}
		}
		return alarm{in, wake.Peek()}
	}), func(a, _ alarm) {
		cancel()
		cancel = func() {}
		if a.in > 0 {
			cancel = c.After(a.in, func() { wake.Update(func(n int) int { return n + 1 }) })
		}
	})
	quiet := func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) }
	reconnecting := func(ink style.Color) []ui.Span {
		spans := []ui.Span{
			{Text: "Reconnecting to Spotify", Style: style.TextColor(ink)},
			{Text: " · attempt " + itoa(s.conn.attempt) + "/" + itoa(s.conn.maxAttempts), Style: style.TextColor(quiet())},
		}
		if secs, ok := s.retryCountdown(now()); ok {
			spans = append(spans, ui.Span{Text: " · next try in " + itoa(secs) + "s", Style: style.TextColor(quiet())})
		}
		return spans
	}
	unreachable := func() string {
		age, known := reachAgeMs(s.conn.reach, now())
		return reachBannerLabel(age, known)
	}
	quota := func() string { return quotaBannerLabel(s.conn.reach.QuotaUntilUnixMs, now()) }
	const disconnected = "Disconnected from Spotify. Check your network and retry."
	const connecting = "Connecting to Spotify…"
	// What the strip says, for the live-proof rig.
	ui.Watch(bind(s, func() [2]string {
		switch kd := kind(); kd {
		case stripUnreachable:
			return [2]string{kd, unreachable()}
		case stripQuota:
			return [2]string{kd, quota()}
		case stripReconnecting:
			var text strings.Builder
			for _, sp := range reconnecting(style.Color{}) {
				text.WriteString(sp.Text)
			}
			return [2]string{kd, text.String()}
		case stripDisconnected:
			return [2]string{kd, disconnected}
		case stripConnecting:
			return [2]string{kd, connecting}
		}
		return [2]string{}
	}), func(b, _ [2]string) {
		if b[0] != "" {
			s.rig.banner(b[0], b[1])
		}
	})
	busy := s.when(func() bool { return s.conn.busy })
	ui.DynamicOn(kind, func(kd string) {
		switch kd {
		case stripUnreachable:
			s.banner("warn", "cloud-off", func(ink func() style.Color) {
				ui.Text(s.text(unreachable)).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			}, nil)
		case stripQuota:
			s.banner("warn", "cloud-off", func(ink func() style.Color) {
				ui.Text(s.text(quota)).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			}, nil)
		case stripReconnecting:
			s.banner("warn", "loader-2", func(ink func() style.Color) {
				ui.Spans(bind(s, func() []ui.Span { return reconnecting(ink()) })).Style(style.SingleLine(true), style.MinWidth(0))
			}, func() {
				b := ui.ButtonBase().Key("retry-now").Label("retry now").Disabled(busy).DimDisabled(false).Group()
				b.OnClick(s.act(s.retryConnect))
				b.Style(ui.LiveOpacity(func() float32 { return dim(busy(), 0.4) })).Children(func() {
					textXS.on(ui.Text("retry now")).Style(s.themed(func() style.Attr {
						return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
					}))
				})
			})
		case stripDisconnected:
			s.banner("error", "wifi-off", func(ink func() style.Color) {
				ui.Text(disconnected).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			}, func() {
				b := ui.ButtonBase().Key("retry-now").Style(style.Padding(4, 10, 4, 10), style.Radius(rounded),
					s.hoverFill(func() style.Color { return theme.WithAlpha(k.Foreground, 0.1) }, func() style.Color { return theme.WithAlpha(k.Foreground, 0.15) })).
					Label("Retry now").Disabled(busy).DimDisabled(false)
				b.OnClick(s.act(s.retryConnect))
				b.Style(ui.LiveOpacity(func() float32 { return dim(busy(), 0.4) })).Children(func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						destructive := s.color(func() style.Color { return k.Destructive })
						ui.Icon(icon("rotate-cw")).Style(style.FontSize(12), style.TextColor(destructive))
						textXS.on(ui.Text("Retry now")).Style(style.TextColor(destructive))
					})
				})
			})
		case stripConnecting:
			s.banner("muted", "loader-2", func(ink func() style.Color) {
				ui.Text(connecting).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			}, nil)
		}
	})
}

// revealed is useDelayedFlag: true only once the session has been in state
// continuously for d at now, so a fast bring-up or reconnect never
// flashes.
func (s *Shell) revealed(state app.SessionLifecycle, d time.Duration, now time.Time) bool {
	return s.acct.session == string(state) && s.revealIn(state, d, now) <= 0
}

// revealIn is how long until state, the session's now, is revealed: 0 for
// a state revealed already or not the session's.
func (s *Shell) revealIn(state app.SessionLifecycle, d time.Duration, now time.Time) time.Duration {
	if s.acct.session != string(state) {
		return 0
	}
	return max(0, d-now.Sub(s.conn.stateSince))
}

// retryCountdown is Countdown's visible seconds until the next attempt. The
// backend sends a duration, which runs down from the moment it arrived;
// nothing shows when it doesn't supply one.
func (s *Shell) retryCountdown(now time.Time) (int, bool) {
	if s.conn.nextRetryMs <= 0 {
		return 0, false
	}
	left := s.conn.nextRetryMs - now.Sub(s.conn.retrySince).Milliseconds()
	return int((max(left, 0) + 999) / 1000), true
}

// banner is ConnectionBanner's Banner: the strip itself, in one of three
// tones, with its glyph, its label and an optional action at the end. An
// error strip draws the warning triangle whatever glyph it was given, as
// v0.8.2's ConnectionBanner chose it.
//
// kind is fixed for the element's life (the strip is made anew for each);
// label is given the ink as a color binding.
func (s *Shell) banner(kind, glyph string, label func(ink func() style.Color), action func()) {
	k := &s.k
	tone := func() (bg, border, ink style.Color) {
		switch kind {
		case "error":
			return theme.WithAlpha(k.Destructive, 0.1), theme.WithAlpha(k.Destructive, 0.3), k.Destructive
		case "warn":
			return theme.WithAlpha(k.Primary, 0.1), theme.WithAlpha(k.Primary, 0.3), k.Foreground
		}
		return theme.WithAlpha(k.Secondary, 0.4), k.Border, k.MutedForeground
	}
	if kind == "error" {
		glyph = "alert-triangle"
	}
	bg := s.color(func() style.Color { b, _, _ := tone(); return b })
	border := s.color(func() style.Color { _, b, _ := tone(); return b })
	ink := s.color(func() style.Color { _, _, i := tone(); return i })
	textXS.on(ui.Row().Key("banner").Style(style.NoShrink(true), style.Padding(8, 16, 8, 16), style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Background(bg), style.BorderColor(border), style.BorderWidth(0, 0, 1, 0))).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			if glyph == "loader-2" {
				loaderSpin(14, ui.Untrack(ink))
			} else {
				ui.Icon(icon(glyph)).Style(style.FontSize(14), style.TextColor(ink), style.NoShrink(true))
			}
			label(ink)
		})
		if action != nil {
			ui.Row().Style(style.NoShrink(true)).Children(action)
		}
	})
}
