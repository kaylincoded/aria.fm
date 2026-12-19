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
// idle and connected with Spotify answering draw nothing. Precedence is
// stripKind's, in reach.go.
const (
	// Cold-start connecting takes ~2s, so the reveal floor sits above it; a
	// fast reconnect (2-4s, resuming at the saved position) should be
	// invisible altogether.
	revealConnecting   = 3 * time.Second
	revealReconnecting = 4 * time.Second
)

func (s *Shell) connectionBanner(_ float32) {
	c := ui.Current()
	if !s.acct.signedIn {
		return
	}
	k := &s.k
	now := c.Now()
	kind := stripKind(s.acct.session, s.conn.reach.State,
		s.revealed(app.SessionConnecting, revealConnecting),
		s.revealed(app.SessionReconnecting, revealReconnecting))
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch kind {
	case stripUnreachable:
		// Ticks once a second only while this strip shows its age: the
		// backend sends an instant, not an age, so the view owns the clock
		// (aria.fm-tebo).
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second)
		age, known := reachAgeMs(s.conn.reach, now)
		label := reachBannerLabel(age, known)
		s.rig.banner(kind, label)
		s.banner("warn", "cloud-off", func(ink style.Color) {
			ui.Text(label).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
		}, nil)
	case stripReconnecting:
		s.banner("warn", "loader-2", func(ink style.Color) {
			quiet := theme.WithAlpha(k.MutedForeground, 0.7)
			spans := []ui.Span{
				{Text: "Reconnecting to Spotify", Style: style.TextColor(ink)},
				{Text: " · attempt " + itoa(s.conn.attempt) + "/" + itoa(s.conn.maxAttempts), Style: style.TextColor(quiet)},
			}
			if secs, ok := s.retryCountdown(now); ok {
				spans = append(spans, ui.Span{Text: " · next try in " + itoa(secs) + "s", Style: style.TextColor(quiet)})
			}
			if s.rig != nil {
				var text strings.Builder
				for _, sp := range spans {
					text.WriteString(sp.Text)
				}
				s.rig.banner(kind, text.String())
			}
			ui.Spans(spans).Style(style.SingleLine(true), style.MinWidth(0))
		}, func() {
			b := ui.ButtonBase().Key("retry-now").Label("retry now").Disabled(s.conn.busy)
			ink := theme.WithAlpha(k.Foreground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			b.OnClick(func() {
				s.retryConnect()
			})
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(dim(s.conn.busy, 0.4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				l := textXS.on(ui.Text("retry now")).Style(style.TextColor(ink))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
					l.Underline()
				}
			})
		})
	case stripDisconnected:
		label := "Disconnected from Spotify. Check your network and retry."
		s.rig.banner(kind, label)
		s.banner("error", "wifi-off", func(ink style.Color) {
			ui.Text(label).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
		}, func() {
			b := ui.ButtonBase().Key("retry-now").Style(style.Padding(4, 10, 4, 10), style.Radius(rounded)).
				Label("Retry now").Disabled(s.conn.busy)
			bg := theme.WithAlpha(k.Foreground, 0.1)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				bg = theme.WithAlpha(k.Foreground, 0.15)
			}
			b.OnClick(func() {
				s.retryConnect()
			})
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(bg).Style(ui.LiveOpacity(dim(s.conn.busy, 0.4))).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.Destructive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("rotate-cw")).Style(style.FontSize(12), style.TextColor(k.Destructive))
					// TODO(mygo 1.0): .TextColor(k.Destructive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("Retry now")).Style(style.TextColor(k.Destructive))
				})
			})
		})
	case stripConnecting:
		label := "Connecting to Spotify…"
		s.rig.banner(kind, label)
		s.banner("muted", "loader-2", func(ink style.Color) {
			ui.Text(label).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
		}, nil)
	}
}

// revealed is useDelayedFlag: true only once the session has been in state
// continuously for d, so a fast bring-up or reconnect never flashes.
func (s *Shell) revealed(state app.SessionLifecycle, d time.Duration) bool {
	c := ui.Current()
	if s.acct.session != string(state) {
		return false
	}
	left := d - c.Now().Sub(s.conn.stateSince)
	if left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return false
	}
	return true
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
func (s *Shell) banner(kind, glyph string, label func(ink style.Color), action func()) {
	k := &s.k
	bg, border, ink := theme.WithAlpha(k.Secondary, 0.4), k.Border, k.MutedForeground
	switch kind {
	case "error":
		bg, border, ink = theme.WithAlpha(k.Destructive, 0.1), theme.WithAlpha(k.Destructive, 0.3), k.Destructive
		glyph = "alert-triangle"
	case "warn":
		bg, border, ink = theme.WithAlpha(k.Primary, 0.1), theme.WithAlpha(k.Primary, 0.3), k.Foreground
	}
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	textXS.on(ui.Row().Key("banner").Style(style.NoShrink(true), style.Padding(8, 16, 8, 16), style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Background(bg), style.BorderColor(border), style.BorderWidth(0, 0, 1, 0))).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			if glyph == "loader-2" {
				loaderSpin(14, ink)
			} else {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon(glyph)).Style(style.FontSize(14), style.TextColor(ink), style.NoShrink(true))
			}
			label(ink)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if action != nil {
			ui.Row().Style(style.NoShrink(true)).Children(action)
		}
	})
}
