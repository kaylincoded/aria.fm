package window

import (
	"strings"
	"time"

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

func (s *Shell) connectionBanner(c *ui.Context, _ float32) {
	if !s.acct.signedIn {
		return
	}
	k := &s.k
	now := c.Now()
	kind := stripKind(s.acct.session, s.conn.reach.State,
		s.revealed(c, app.SessionConnecting, revealConnecting),
		s.revealed(c, app.SessionReconnecting, revealReconnecting))
	switch kind {
	case stripUnreachable:
		// Ticks once a second only while this strip shows its age: the
		// backend sends an instant, not an age, so the view owns the clock
		// (aria.fm-tebo).
		c.After(time.Second)
		age, known := reachAgeMs(s.conn.reach, now)
		label := reachBannerLabel(age, known)
		s.rig.banner(kind, label)
		s.banner(c, "warn", "cloud-off", func(ink ui.Color) {
			ui.Text(c, label).TextColor(ink).SingleLine().MinWidth(0)
		}, nil)
	case stripReconnecting:
		s.banner(c, "warn", "loader-2", func(ink ui.Color) {
			quiet := theme.WithAlpha(k.MutedForeground, 0.7)
			spans := []ui.Span{
				{Text: "Reconnecting to Spotify", Color: ink},
				{Text: " · attempt " + itoa(s.conn.attempt) + "/" + itoa(s.conn.maxAttempts), Color: quiet},
			}
			if secs, ok := s.retryCountdown(now); ok {
				spans = append(spans, ui.Span{Text: " · next try in " + itoa(secs) + "s", Color: quiet})
			}
			if s.rig != nil {
				var text strings.Builder
				for _, sp := range spans {
					text.WriteString(sp.Text)
				}
				s.rig.banner(kind, text.String())
			}
			ui.RichText(c, spans...).SingleLine().MinWidth(0)
		}, func() {
			b := ui.ButtonBase(c.Key("retry-now")).Label("retry now").Disabled(s.conn.busy)
			ink := theme.WithAlpha(k.Foreground, 0.8)
			if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() {
				s.retryConnect()
			}
			b.Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				l := textXS.on(ui.Text(c, "retry now")).TextColor(ink)
				if b.Hovered() {
					l.Underline()
				}
			})
		})
	case stripDisconnected:
		label := "Disconnected from Spotify. Check your network and retry."
		s.rig.banner(kind, label)
		s.banner(c, "error", "wifi-off", func(ink ui.Color) {
			ui.Text(c, label).TextColor(ink).SingleLine().MinWidth(0)
		}, func() {
			b := ui.ButtonBase(c.Key("retry-now")).PaddingX(10).PaddingY(4).Radius(rounded).
				Label("Retry now").Disabled(s.conn.busy)
			bg := theme.WithAlpha(k.Foreground, 0.1)
			if b.Hovered() {
				bg = theme.WithAlpha(k.Foreground, 0.15)
			}
			if b.Clicked() {
				s.retryConnect()
			}
			b.Background(bg).Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon("rotate-cw")).FontSize(12).TextColor(k.Destructive)
					textXS.on(ui.Text(c, "Retry now")).TextColor(k.Destructive)
				})
			})
		})
	case stripConnecting:
		label := "Connecting to Spotify…"
		s.rig.banner(kind, label)
		s.banner(c, "muted", "loader-2", func(ink ui.Color) {
			ui.Text(c, label).TextColor(ink).SingleLine().MinWidth(0)
		}, nil)
	}
}

// revealed is useDelayedFlag: true only once the session has been in state
// continuously for d, so a fast bring-up or reconnect never flashes.
func (s *Shell) revealed(c *ui.Context, state app.SessionLifecycle, d time.Duration) bool {
	if s.acct.session != string(state) {
		return false
	}
	left := d - c.Now().Sub(s.conn.stateSince)
	if left > 0 {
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
func (s *Shell) banner(c *ui.Context, kind, glyph string, label func(ink ui.Color), action func()) {
	k := &s.k
	bg, border, ink := theme.WithAlpha(k.Secondary, 0.4), k.Border, k.MutedForeground
	switch kind {
	case "error":
		bg, border, ink = theme.WithAlpha(k.Destructive, 0.1), theme.WithAlpha(k.Destructive, 0.3), k.Destructive
		glyph = "alert-triangle"
	case "warn":
		bg, border, ink = theme.WithAlpha(k.Primary, 0.1), theme.WithAlpha(k.Primary, 0.3), k.Foreground
	}
	textXS.on(ui.Row(c).Key("banner").Shrink(0).PaddingX(16).PaddingY(8).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(border)).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			if glyph == "loader-2" {
				loaderSpin(c, 14, ink)
			} else {
				ui.Icon(c, icon(glyph)).FontSize(14).TextColor(ink).Shrink(0)
			}
			label(ink)
		})
		if action != nil {
			ui.Row(c).Shrink(0).Children(action)
		}
	})
}
