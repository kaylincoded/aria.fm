package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerOverlay("credits", (*Shell).creditsModal) }

// CreditsModal.tsx with lib/creditsOps.tsx (aria.fm-mtcj). Loading, empty,
// error and ready must stay distinct: most long-tail tracks have no credits,
// and the endpoint is an "experimental" internal spclient view that can
// break on its own, so an outage must not look like an uncredited track.
//
// creditsOps' module-level trigger is component_menus.go's requestCredits, which sets
// creditsFor; this overlay is the mounted provider.
func (s *Shell) creditsModal() {
	c := ui.Current()
	k := &s.k
	// DialogBase takes a flag, and the shell holds the track creditsOps
	// hands it: the flag follows the track, and a close, however it was
	// asked for, hands the track back.
	open := ui.NewSignal(s.creditsFor != nil)
	ui.Watch(s.when(func() bool { return s.creditsFor != nil }), func(on, _ bool) { open.Set(on) })
	ui.Watch(open.Get, func(on, _ bool) {
		if !on && s.creditsFor != nil {
			s.creditsFor = nil
			s.touch()
		}
	})
	ui.Watch(bind(s, func() *types.Track { return s.creditsFor }), func(t, was *types.Track) {
		if was != nil && t != was {
			// Fetched again on every open, as the 0.8.x app fetched on every
			// mount, which keeps an outage from being remembered as an
			// uncredited track.
			s.forget("credits:" + was.URI)
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		s.opened(underToasts)
		// Blurred as the command palette's scrim is (aria.fm-owz3).
		backdropBlur(backdrop, 8, theme.WithAlpha(k.Scrim, 0.6), 0).Style(style.Padding(16))
		// A fixed height, not a max, so the dialog doesn't jump when the
		// credits replace "Loading…"; the max only so a short window cannot
		// push it off screen.
		s.body(panel).Style(style.Width(440), style.MaxWidth(bind(s, func() float32 { return 0.9 * s.winW })), style.Height(460),
			style.MaxHeight(func() float32 { return 0.85 * c.Size().Get().Height }), style.Radius(rounded),
			style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Overflow(style.Clip)).Label("Credits")
		// The content is the track's: another track asked for while it
		// shows makes it anew.
		ui.DynamicOn(bind(s, func() *types.Track { return s.creditsFor }), func(t *types.Track) {
			if t != nil {
				s.creditsBody(t, open)
			}
		})
	})
}

// creditsBody is the dialog's header and its scroller, for one track.
func (s *Shell) creditsBody(t *types.Track, open *ui.Signal[bool]) {
	k := &s.k
	key := "credits:" + t.URI
	fetch := func() (*types.TrackCredits, bool, error) {
		return load(s, key, func(b Backend) (*types.TrackCredits, error) {
			return b.GetTrackCredits(t.URI)
		})
	}
	title := s.text(func() string {
		if credits, done, err := fetch(); done && err == nil && credits != nil {
			return credits.TrackTitle
		}
		return t.Name
	})
	ui.Row().Style(style.NoShrink(true), style.Padding(16, 20, 16, 20), style.Gap(16), style.Align(style.Start), style.Justify(style.SpaceBetween), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			textSM.on(ui.Text("Credits")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			ui.Show(func() bool { return title() != "" }, func() {
				textXS.on(ui.Text(title)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })), style.SingleLine(true), style.MinWidth(0), style.Margin(2, 0, 0, 0))
			})
		})
		x := ui.ButtonBase().Key("close").Style(style.Padding(4), style.Radius(rounded), style.NoShrink(true)).
			Label("Close credits").Tooltip("Close credits")
		x.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
		x.OnClick(func() {
			open.Set(false)
		})
		x.Children(func() {
			ui.Icon(icon("x")).Style(style.FontSize(16))
		})
	})
	body := ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(16, 20, 16, 20))
	gutter := s.gutterWhileOverflowing("credits", body)
	body.Style(style.PaddingEnd(func() float32 { return 20 + gutter() }))
	body.Children(func() {
		// Loading, empty, error and ready each make the body anew; ready
		// makes it from the credits as they landed.
		ui.DynamicOn(bind(s, func() creditsPhase {
			credits, done, err := fetch()
			switch {
			case err != nil:
				return creditsPhase{msg: formatError(err, "Couldn't load credits"), failed: true}
			case !done:
				return creditsPhase{msg: "Loading…"}
			case credits == nil:
				// nil is "no credits", which the backend is careful to
				// distinguish from a failure. Keep that distinction.
				return creditsPhase{msg: "Spotify has no credits for this track."}
			}
			return creditsPhase{ready: true}
		}), func(ph creditsPhase) {
			if !ph.ready {
				// The one-line states sit centered; pinned to the top of a
				// 460px box they read as a rendering failure.
				a := float32(0.7)
				if ph.failed {
					a = 0.9
				}
				ui.Column().Style(style.Grow(1), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					textXS.on(ui.Text(ph.msg)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, a) })), style.TextAlign(style.Center))
				})
				return
			}
			credits, _, _ := fetch()
			ui.Column().Style(style.Gap(20)).Children(func() {
				for i, role := range credits.Roles {
					s.creditRole(i, role)
				}
				if len(credits.SourceNames) > 0 {
					ui.Column().Style(style.Padding(4, 0, 0, 0), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(1, 0, 0, 0)).Children(func() {
						textPx(11).on(ui.Text(strings.Join(credits.SourceNames, " · "))).
							Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })), style.Margin(12, 0, 0, 0))
					})
				}
			})
		})
	})
}

// creditsPhase is which of its states the credits body shows: the one-line
// message of loading, empty or failed, or the credits.
type creditsPhase struct {
	msg    string
	failed bool
	ready  bool
}

// creditRole is one heading and the people under it. Subroles narrow the
// heading: under Producers, someone may be "vocal producer".
func (s *Shell) creditRole(key int, role types.CreditRole) {
	k := &s.k
	muted := s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })
	ui.Column().Key(key).Children(func() {
		text10.on(ui.Text(strings.ToUpper(role.Title)).Style(style.Font(fontMono))).Style(style.LetterSpacing(0.1*text10.px), style.TextColor(muted))
		ui.Column().Style(style.Gap(6), style.Margin(8, 0, 0, 0)).Children(func() {
			for i, a := range role.Artists {
				ui.Row().Key(i).Style(style.Align(style.Baseline)).Children(func() {
					textSM.on(ui.Text(a.Name)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
					if len(a.Subroles) > 0 {
						textXS.on(ui.Text(strings.Join(a.Subroles, ", "))).
							Style(style.TextColor(muted), style.Margin(0, 0, 0, 8))
					}
				})
			}
		})
	})
}
