package window

import (
	"fmt"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/audio/eq"
	"aria.fm/internal/theme"
	"aria.fm/internal/updater"
	"aria.fm/internal/webapi"
	"aria.fm/internal/whatsnew"
	"aria.fm/pkg/types"
)

// The panes behind Preferences' rail past General and Appearance
// (PreferencesModal.tsx).

const gib = 1024 * 1024 * 1024

// cacheTab owns the audio cache limit slider, Apply and Clear cache. The
// slider is in GiB integers (range 0–50, where 0 = Unlimited) for
// Spotix-parity; values are persisted in bytes.
func (s *Shell) cacheTab(p *prefs) {
	k := &s.k
	stats, statsDone, _ := load(s, "cache-stats", func(b Backend) (types.CacheStats, error) {
		return b.GetCacheStats(), nil
	})
	persisted := bytesToGiB(p.settings.Cache.AudioLimitBytes)
	dirty := p.draftGiB != persisted

	ui.Column().Style(mygostyle.Gap(24)).Children(func() {
		ui.Column().Style(mygostyle.Gap(8)).Children(func() {
			ui.Row().Style(mygostyle.Align(mygostyle.Baseline), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Audio cache limit")).Style(mygostyle.FontWeight(500), mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(formatGiBLabel(p.draftGiB)).Style(mygostyle.Font(fontMono))).
					Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
			})
			s.cacheSlider(p)
			ui.Row().Style(mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				for _, caption := range []string{"0 — UNLIMITED", "50 GIB"} {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text10.on(ui.Text(caption).Key(caption).Style(mygostyle.Font(fontMono))).Style(mygostyle.LetterSpacing(1), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.5)))
				}
			})
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Audio you've played is kept on disk, so hearing it again doesn't download it again. "+
				"Past this size, whatever you played longest ago is deleted first. Changing the limit "+
				"reconnects to Spotify, which stops playback for a moment.").
				Style(mygostyle.Margin(4, 0, 0, 0))).Style(mygostyle.LineHeight(1.625), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
			ui.Row().Style(mygostyle.Margin(8, 0, 0, 0), mygostyle.Gap(8)).Children(func() {
				apply := s.primaryButton("cache-apply", "Apply", textSM, rounded, !dirty || p.busy)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if apply.Clicked() && dirty && !p.busy {
					s.applyCacheLimit(p)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if dirty {
					b := ui.ButtonBase().Key("cache-reset").Style(mygostyle.Padding(6, 12, 6, 12)).Label("Reset").
						Disabled(p.busy)
					ink := theme.WithAlpha(k.MutedForeground, 0.8)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						ink = k.Foreground
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if b.Clicked() && !p.busy {
						p.draftGiB = persisted
					}
					b.Children(func() {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textSM.on(ui.Text("Reset")).Style(mygostyle.TextColor(ink))
					})
				}
			})
		})

		s.prefsRule("cache-rule")

		ui.Column().Style(mygostyle.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Storage")).Style(mygostyle.FontWeight(500), mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case statsDone && stats.Enabled:
				ui.Column().Children(func() {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("used " + fmtBytes(stats.UsedBytes) + " · " + itoa(stats.FileCount) + " files").
						Style(mygostyle.Font(fontMono))).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
					// The breakdown: cover art and audio call for different
					// responses, so a single total isn't actionable
					// (aria.fm-5eld).
					if len(stats.Parts) > 0 {
						ui.Column().Style(mygostyle.Margin(4, 0, 0, 0)).Children(func() {
							for _, part := range stats.Parts {
								line := part.Name + " " + fmtBytes(part.UsedBytes)
								if part.LimitBytes > 0 {
									line += " / " + fmtBytes(part.LimitBytes)
								}
								// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								textXS.on(ui.Text(line).Key(part.Name).Style(mygostyle.Font(fontMono))).
									Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
							}
						})
					}
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(stats.Path).Style(mygostyle.Margin(4, 0, 0, 0), mygostyle.Font(fontMono))).
						Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.5)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				})
			case statsDone:
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("cache unavailable on this system")).
					Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if p.confirmingClear {
				ui.Row().Style(mygostyle.Margin(4, 0, 0, 0), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("Remove all cached audio, cover art and metadata? Active playback will restart.")).Style(mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.8)), mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0))
					confirm := ui.ButtonBase().Key("cache-confirm").Style(mygostyle.Padding(4, 12, 4, 12), mygostyle.Radius(rounded)).
						Label("Confirm").Disabled(p.busy)
					bg := k.Destructive
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if confirm.Hovered() {
						bg = theme.WithAlpha(k.Destructive, 0.9)
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if confirm.Clicked() && !p.busy {
						s.clearCache(p)
					}
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					confirm.Background(bg).Style(ui.LiveOpacity(dim(p.busy, 0.3))).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.DestructiveFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textXS.on(ui.Text("Confirm")).Style(mygostyle.TextColor(k.DestructiveFg))
					})
					cancel := ui.ButtonBase().Key("cache-cancel").Style(mygostyle.Padding(4, 12, 4, 12)).Label("Cancel").
						Disabled(p.busy)
					ink := theme.WithAlpha(k.MutedForeground, 0.8)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if cancel.Hovered() {
						ink = k.Foreground
					}
					// TODO(mygo 1.0): this handler changes p.confirmingClear, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					cancel.OnClick(func() {
						p.confirmingClear = false
					})
					cancel.Children(func() {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textXS.on(ui.Text("Cancel")).Style(mygostyle.TextColor(ink))
					})
				})
			} else {
				disabled := p.busy || !statsDone || !stats.Enabled
				// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key("cache-clear").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Padding(6, 12, 6, 12), mygostyle.Radius(rounded), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border)).Label("Clear cache").
					Disabled(disabled)
				ink := theme.WithAlpha(k.MutedForeground, 0.9)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() && !disabled {
					ink = k.Foreground
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					b.BorderColor(theme.WithAlpha(k.Border, 0.8))
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if b.Clicked() && !disabled {
					p.confirmingClear = true
				}
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(dim(disabled, 0.3))).Children(func() {
					ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("trash-2")).Style(mygostyle.FontSize(12), mygostyle.TextColor(ink))
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textXS.on(ui.Text("Clear cache")).Style(mygostyle.TextColor(ink))
					})
				})
			}
		})
	})
}

// cacheSlider is the <input type="range" className="w-full accent-primary">:
// Chromium's own range control, which the TSX leaves as it comes, drawn
// here to its measure (aria.fm-i24e.19.37). The track is 8 tall with a
// hairline around it, from 1 inside the box to 1 inside it, filled in the
// accent up to the thumb. The thumb is 16px, its center traveling from 8
// inside the box to 8 inside it, and its disc is painted half a pixel
// inside that: 15 across.
func (s *Shell) cacheSlider(p *prefs) {
	k := &s.k
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep p.draftGiB in a *ui.Signal and pass it
	sl := ui.SliderBase(&p.draftGiB, 0, 50, ui.SliderOptions{Step: 1}).Key("cache-limit").Style(mygostyle.Height(16), mygostyle.Padding(0, 8, 0, 8)).
		Label("Audio cache limit").Disabled(p.busy)
	if d := modifiedArrow(sl); d != 0 && !p.busy {
		p.draftGiB = stepSlider(p.draftGiB, d, 1, 0, 50)
	}
	at := float32(p.draftGiB / 50)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	sl.Style(ui.LiveOpacity(dim(p.busy, 0.5))).Draw(func(pt *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		thumb := r.X + 8 + (r.W-16)*at
		track := ui.Rect{X: r.X + 1, Y: y - 4, W: r.W - 2, H: 8}
		rangeBar(pt, track, rangeTrack)
		track.W = thumb - track.X
		rangeBar(pt, track, k.Primary)
		pt.Fill(ui.Rect{X: thumb - 7.5, Y: y - 7.5, W: 15, H: 15}, k.Primary, 7.5)
	})
}

// rangeTrack and rangeEdge are the colors Chromium draws a range input's
// track and its hairline in under the light scheme. The app is dark, but an
// accent that does not stand 3:1 off the dark scheme's track flips the
// control to the light one, and the brand rose, which is every theme's
// accent, does not (2.99:1): the track is light on every theme.
var (
	rangeTrack = mygostyle.Hex("#efefef")
	rangeEdge  = mygostyle.Hex("#767676")
)

// rangeBar is one run of the stock range's track: a pill in fill with the
// hairline around it, which Chromium lays at half strength over the fill.
func rangeBar(pt *ui.Painter, r ui.Rect, fill mygostyle.Color) {
	pt.Fill(r, lerpColor(fill, rangeEdge, 0.5), r.H/2)
	pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, fill, r.H/2-1)
}

func (s *Shell) applyCacheLimit(p *prefs) {
	bytes := uint64(p.draftGiB) * gib
	previous := p.settings.Cache.AudioLimitBytes
	p.busy = true
	p.settings.Cache.AudioLimitBytes = bytes
	background(func() {
		err := s.b.UpdateCacheLimit(bytes)
		s.update(func() {
			p.busy = false
			if err != nil {
				p.settings.Cache.AudioLimitBytes = previous
				s.toast(formatError(err, ""), toastError, "")
				return
			}
			s.forget("cache-stats")
			s.toast("Cache cap applied — restarting session", toastInfo, "spinner")
		})
	})
}

func (s *Shell) clearCache(p *prefs) {
	p.busy = true
	background(func() {
		err := s.b.ClearCache()
		s.update(func() {
			p.busy = false
			if err != nil {
				s.toast(formatError(err, ""), toastError, "")
				return
			}
			p.confirmingClear = false
			s.forget("cache-stats")
			s.toast("Cache cleared", toastInfo, "cache")
		})
	})
}

func bytesToGiB(n uint64) float64 {
	if n <= 0 {
		return 0
	}
	return float64((n + gib/2) / gib)
}

func formatGiBLabel(gib float64) string {
	if gib <= 0 {
		return "Unlimited"
	}
	return itoa(int(gib)) + " GiB"
}

// accountTab shows the signed-in user's profile and a sign-out shortcut.
func (s *Shell) accountTab(p *prefs) {
	k := &s.k
	profile, done, err := load(s, "account-profile", func(b Backend) (*webapi.CurrentUser, error) {
		return b.GetAccountProfile()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if done && err != nil {
		// EmptyState.tsx, which the error case is the tab's only use of.
		ui.Column().Style(mygostyle.Padding(64, 24, 64, 24), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("user")).Style(mygostyle.FontSize(32), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Couldn't load account")).Style(mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.8)), mygostyle.TextAlign(mygostyle.Center))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(formatError(err, ""))).Style(mygostyle.MaxWidth(384), mygostyle.LineHeight(1.625), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)), mygostyle.TextAlign(mygostyle.Center))
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !done || profile == nil {
		ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Background(k.Secondary))
			ui.Column().Style(mygostyle.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(160), mygostyle.Height(16), mygostyle.Radius(rounded), mygostyle.Background(k.Secondary))
				// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(112), mygostyle.Height(12), mygostyle.Radius(rounded), mygostyle.Background(theme.WithAlpha(k.Secondary, 0.6)))
			})
		})
		return
	}

	ui.Column().Style(mygostyle.Gap(24)).Children(func() {
		ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center)).Children(func() {
			// profile.images[0], the picture sign-in warmed (warmAccount).
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp := s.art.get(firstImage(profile.Images)); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: mygostyle.RGBA(0, 0, 0, 0.3)}))
			} else {
				// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Background(k.Secondary), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("user")).Style(mygostyle.FontSize(26), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
				})
			}
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
				name := profile.DisplayName
				if name == "" {
					name = profile.ID
				}
				// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textLG.on(ui.Text(name)).Style(mygostyle.TextColor(k.Foreground), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if profile.Email != "" {
					// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(profile.Email)).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				}
			})
		})

		ui.Column().Children(func() {
			s.definitionRow("plan", "Plan", planLabel(profile.Product), "")
			s.definitionRow("country", "Country", theme.OrDefault(profile.Country, "—"), "tnum")
			s.definitionRow("user-id", "User ID", profile.ID, "mono")
		})

		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key("sign-out").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(rounded), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border)).Label("Sign out").Disabled(p.signingOut)
		ink := theme.WithAlpha(k.MutedForeground, 0.9)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() && !p.signingOut {
			ink = k.Foreground
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			b.BorderColor(theme.WithAlpha(k.Border, 0.8))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if b.Clicked() && !p.signingOut {
			p.signingOut = true
			s.prefsSave("SignOut", "Sign out failed", func() { p.signingOut = false }, s.b.SignOut)
		}
		label := "Sign out"
		if p.signingOut {
			label = "Signing out…"
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(dim(p.signingOut, 0.4))).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(label)).Style(mygostyle.TextColor(ink))
		})
	})
}

// definitionRow is the <dl> both Account and About lay their facts out in.
// style is the value's: "tnum" for a figure, "mono" for an identifier,
// which is also smaller and never pushes the term off the row.
func (s *Shell) definitionRow(key, term, value, style string) {
	k := &s.k
	// `flex justify-between` with no items-center: a value in a shorter
	// line (the mono text-xs id) starts at the top of the row.
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.Align(mygostyle.Start), mygostyle.BorderColor(k.Border), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text(term)).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		v := textSM.on(ui.Text(value)).Style(mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.9)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
		switch style {
		case "tnum":
			// TODO(mygo 1.0): .FontFeatures() is gone: s.Columns(…) or s.Rows(…) in the element's Style make it a grid
			v.FontFeatures("tnum")
		case "mono":
			// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
			textXS.on(v.Font(fontMono)).Style(mygostyle.MaxWidth(mygostyle.Percent(55)))
		}
	})
}

func planLabel(product string) string {
	switch product {
	case "premium":
		return "Premium"
	case "free":
		return "Free"
	}
	return theme.OrDefault(product, "—")
}

// aboutTab shows version, project links, license and the manual
// self-update control.
func (s *Shell) aboutTab(p *prefs) {
	k := &s.k
	version, _, _ := load(s, "version", func(b Backend) (string, error) { return b.GetVersion(), nil })
	managed, _, _ := load(s, "managed-install", func(b Backend) (bool, error) { return b.IsManagedInstall(), nil })
	// What's New on-demand entry (aria.fm-7lx1): notes for the running
	// version, shown inline regardless of the auto-show toggle or prior
	// dismissal. None authored (dev builds) means no entry point.
	notes, _, _ := load(s, "whats-new", func(b Backend) (*whatsnew.Notes, error) { return b.GetWhatsNew(), nil })

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.showNotes && notes != nil {
		ui.Column().Style(mygostyle.Gap(16)).Children(func() {
			b := ui.ButtonBase().Key("notes-back").Style(mygostyle.AlignSelf(mygostyle.Start)).Label("Back")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes p.showNotes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				p.showNotes = false
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("← Back")).Style(mygostyle.TextColor(ink))
			})
			s.whatsNewContent(notes)
		})
		return
	}

	ui.Column().Style(mygostyle.Gap(20)).Children(func() {
		ui.Column().Children(func() {
			// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXL.on(ui.Text("aria.fm")).Style(mygostyle.FontWeight(300), mygostyle.TextColor(k.Foreground))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(theme.OrDefault(version, "—")).Style(mygostyle.Margin(2, 0, 0, 0), mygostyle.Font(fontMono))).
				Style(mygostyle.FontFeatures("tnum"), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if notes != nil {
				// mt-1.5 on a button left inline: its text-xs line sits on
				// the baseline of the body's line around it, which shows 3
				// under it (the 5 above are inside the margin).
				above, below := textBase.holding(textXS)
				// TODO(mygo 1.0): .Margin(max(6, above)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key("show-notes").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Margin(max(6, above), 0, below, 0)).
					Label("What's new in " + notes.Version)
				b.OnClick(func() {
					p.showNotes = true
				})
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					l := textXS.on(ui.Text("What's new in " + notes.Version)).Style(mygostyle.TextColor(k.Primary))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
						l.Underline()
					}
				})
			}
		})
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text("A native Spotify desktop client, built on librespot. MIT licensed.")).Style(mygostyle.LineHeight(1.625), mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.85)))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if managed {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Updates are managed by your package manager.")).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
		} else {
			s.updateControls(p)
		}

		ui.Column().Children(func() {
			s.definitionLink("repository", "Repository", "gitlab.com/cmdly/aria.fm", prefsRepoURL)
			s.definitionRow("license", "License", "MIT", "")
			s.noticesRow()
			s.definitionLink("privacy", "Privacy", "aria.fm/privacy", prefsPrivacyURL)
			s.reportProblemRow()
		})
	})
}

// reportProblemRow is About's way to the bug report (aria.fm-gxdu.5), set
// out as the rows above it are.
func (s *Shell) reportProblemRow() {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("report").Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.BorderColor(k.Border), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text("Something wrong?")).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
		b := ui.ButtonBase().Key("report-problem").Label("Report a problem")
		b.OnClick(func() {
			s.openReport("")
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			l := textSM.on(ui.Text("Report a problem")).Style(mygostyle.TextColor(k.Primary))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
				l.Underline()
			}
		})
	})
}

func (s *Shell) definitionLink(key, term, label, url string) {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.BorderColor(k.Border), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text(term)).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
		// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Link(label, url)).Style(mygostyle.TextColor(k.Primary))
	})
}

// updateControls is About's check-and-apply: the check, what it found, and
// the three ways a found update ends.
func (s *Shell) updateControls(p *prefs) {
	k := &s.k
	ui.Column().Style(mygostyle.Gap(8)).Children(func() {
		ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
			label := "Check for updates"
			if p.checking {
				label = "Checking…"
			}
			disabled := p.checking || p.applying
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("check-update").Style(mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(rounded), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border)).Label(label).Disabled(disabled)
			ink := theme.WithAlpha(k.MutedForeground, 0.9)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() && !disabled {
				ink = k.Foreground
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				b.BorderColor(theme.WithAlpha(k.Border, 0.8))
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && !disabled {
				s.checkForUpdate(p)
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(dim(disabled, 0.4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(label)).Style(mygostyle.TextColor(ink))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if p.info != nil && !p.info.Available && !p.applied && p.info.Status != updater.StatusNoAsset {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("You're up to date.")).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.info != nil && !p.info.Available && !p.applied && p.info.Status == updater.StatusNoAsset {
			ui.Column().Style(mygostyle.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(p.info.Version + " is available, but this install can't update itself.")).Style(mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Link("Download it from the releases page", prefsRepoURL+"/-/releases")).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), mygostyle.Underline(true))
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.info != nil && p.info.Available && !p.applied {
			ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(p.info.Version + " available")).Style(mygostyle.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				label := "Download & install"
				if p.applying {
					label = "Downloading…"
				}
				b := s.primaryButton("apply-update", label, textXS, roundFull, p.applying)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if b.Clicked() && !p.applying {
					s.applyUpdate(p)
				}
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.applied {
			ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(appliedUpdateCopy(p.info, s.relaunch != nil))).Style(mygostyle.TextColor(k.Success))
				// On macOS the bundle was replaced under the running
				// process, so only a restart applies the update
				// (aria.fm-qcdr).
				if (p.info == nil || p.info.Method != "installer") && s.relaunch != nil {
					b := ui.ButtonBase().Key("restart-now").Style(mygostyle.Padding(4, 12, 4, 12), mygostyle.Radius(rounded)).Label("Restart now")
					bg := k.Primary
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						bg = theme.WithAlpha(k.Primary, 0.9)
					}
					b.OnClick(func() {
						s.relaunch()
					})
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(bg).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textXS.on(ui.Text("Restart now")).Style(mygostyle.TextColor(k.PrimaryFg))
					})
				}
			})
		}
	})
}

// appliedUpdateCopy words the outcome. With a shell that can restart, the
// Restart now button beside it finishes the job; without one, the restart
// is the listener's to make.
func appliedUpdateCopy(info *updater.UpdateInfo, canRestart bool) string {
	switch {
	case info != nil && info.Method == "installer":
		return "Installer launched — follow it to finish updating."
	case canRestart:
		return "Update installed."
	}
	return "Update installed — restart aria.fm to finish."
}

func (s *Shell) checkForUpdate(p *prefs) {
	p.checking, p.info = true, nil
	background(func() {
		info, err := s.b.CheckForUpdate()
		s.update(func() {
			p.checking = false
			if err != nil {
				s.toast(formatError(err, "Update check failed"), toastError, "")
				return
			}
			p.info = info
		})
	})
}

func (s *Shell) applyUpdate(p *prefs) {
	if p.info == nil || p.info.DownloadURL == "" {
		return
	}
	url := p.info.DownloadURL
	p.applying = true
	background(func() {
		err := s.b.ApplyUpdate(url)
		s.update(func() {
			p.applying = false
			if err != nil {
				s.toast(formatError(err, "Update failed"), toastError, "")
				return
			}
			p.applied = true
		})
	})
}

// playbackTab hosts the playback and audio-pipeline knobs, including the
// 10-band parametric EQ (aria.fm-q47y), whose presets and band frequencies
// come from the Go backend. Slider drags persist on a trailing-edge
// debounce: SetEQ writes settings.json on every call.
func (s *Shell) playbackTab(p *prefs) {
	presets, _, _ := load(s, "eq-presets", func(b Backend) ([]eq.Preset, error) { return b.GetEQPresets(), nil })
	bands, _, _ := load(s, "eq-bands", func(b Backend) ([]float64, error) { return b.GetEQBands(), nil })

	// "" (follow the account) reads as on, which is what almost every
	// account does; the toggle says what will happen, not what is stored.
	autoplay := p.settings.Playback.Autoplay != "off"
	// Absent reads as off, the stored default. On maps to "auto" (album
	// gain in an album, track gain otherwise), as the service's own clients
	// do; the album/track split is deliberately not exposed.
	normalisation := theme.OrDefault(p.settings.Playback.Normalisation, "off") != "off"
	enabled := p.settings.Audio.EQ.Enabled

	ui.Column().Style(mygostyle.Gap(16)).Children(func() {
		s.prefsRow("autoplay", "Autoplay similar songs",
			"When an album, playlist or queue runs out, playback goes on with songs like them.",
			func() {
				if s.toggleSwitch("autoplay-toggle", autoplay, "Autoplay similar songs") && p.loaded {
					previous := p.settings.Playback.Autoplay
					next := "on"
					if autoplay {
						next = "off"
					}
					p.settings.Playback.Autoplay = next
					s.prefsSave("SetAutoplay", "Couldn't save setting",
						func() { p.settings.Playback.Autoplay = previous },
						func() error { return s.b.SetAutoplay(next) })
				}
			})

		s.prefsRule("autoplay-rule")

		s.prefsRow("normalisation", "Volume normalization",
			"Evens out the loudness of different songs.",
			func() {
				if s.toggleSwitch("normalisation-toggle", normalisation, "Volume normalization") && p.loaded {
					previous := p.settings.Playback.Normalisation
					next := "auto"
					if normalisation {
						next = "off"
					}
					p.settings.Playback.Normalisation = next
					s.prefsSave("SetNormalisation", "Couldn't save setting",
						func() { p.settings.Playback.Normalisation = previous },
						func() error { return s.b.SetNormalisation(next) })
				}
			})

		// The level is where normalization aims, so without normalization
		// it is dimmed and takes no press (aria.fm-0hrx.17).
		// TODO(mygo 1.0): .Opacity(dim(!normalisation, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("volume-level-dim").Style(mygostyle.Opacity(dim(!normalisation, 0.5))).Children(func() {
			s.prefsRow("volume-level", "Volume level",
				"Loud for a noisy room, Quiet for a still one. Normal is what most music is mastered for.",
				func() { s.volumeLevels(p, normalisation) })
		})

		mono := p.settings.Audio.Mono
		s.prefsRow("mono", "Mono audio", "Plays the same sound in both ears.", func() {
			if s.toggleSwitch("mono-toggle", mono, "Mono audio") && p.loaded {
				p.settings.Audio.Mono = !mono
				s.prefsSave("SetMonoAudio", "Couldn't save setting",
					func() { p.settings.Audio.Mono = mono },
					func() error { return s.b.SetMonoAudio(!mono) })
			}
		})

		s.prefsRule("normalisation-rule")

		s.prefsRow("equalizer", "Equalizer",
			eqPresetCount+" presets, or your own curve saved by name.", func() {
				if s.toggleSwitch("eq-toggle", enabled, "Equalizer") && p.loaded {
					s.commitEQ(p, !enabled, p.settings.Audio.EQ.Preset, p.gains)
				}
			})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if enabled {
			ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(s.k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Preset")).Style(mygostyle.TextColor(theme.WithAlpha(s.k.Foreground, 0.9)))
				ui.Row().Key("preset-controls").Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
					s.curveControl(p)
					s.presetSelect(p, presets)
				})
			})
			s.curveNameRow(p)
			s.eqStrip(p, bands)
		}

		s.prefsRule("equalizer-rule")

		// Stored as "off" so a file from before the switch plays everything
		// (aria.fm-0hrx.14). The rows on screen follow at once.
		allow := !p.settings.Playback.ExplicitOff
		s.prefsRow("explicit", "Allow explicit content",
			"Off skips songs marked explicit, and says so when it does.",
			func() {
				if s.toggleSwitch("explicit-toggle", allow, "Allow explicit content") && p.loaded {
					next := !allow
					p.settings.Playback.ExplicitOff = !next
					s.setExplicitOff(!next)
					s.prefsSave("SetAllowExplicit", "Couldn't save setting",
						func() {
							p.settings.Playback.ExplicitOff = next
							s.setExplicitOff(next)
						},
						func() error { return s.b.SetAllowExplicit(next) })
				}
			})
	})
}

// eqStrip is the fader strip: a dB scale on the left, then one vertical
// fader per band, classic graphic-EQ layout. The filled span runs from the
// 0 dB midpoint to the thumb (center-detent).
func (s *Shell) eqStrip(p *prefs, bands []float64) {
	k := &s.k
	ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Start)).Children(func() {
		// The ends sit half a line outside the track (-top-1.5, -bottom-1.5),
		// so +12 and −12 line up with the travel's ends rather than with
		// the text above and below them.
		ui.Column().Style(mygostyle.Width(32), mygostyle.Height(120), mygostyle.NoShrink(true), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Align(mygostyle.End)).Children(func() {
			for i, mark := range []string{"+12", "0", "−12"} {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				l := text10.on(ui.Text(mark).Key(mark).Style(mygostyle.Font(fontMono))).
					Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
				switch i {
				case 0:
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					l.Margin(-6, 0, 0, 0)
				case 2:
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					l.Margin(0, 0, -6, 0)
				}
			}
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range p.gains {
			label := bandLabel(bandAt(bands, i))
			ui.Column().Key(i).Style(mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
				s.eqFader(p, i, label)
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text(label).Style(mygostyle.Font(fontMono))).Style(mygostyle.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
			})
		}
	})
}

func (s *Shell) eqFader(p *prefs, i int, label string) {
	k := &s.k
	// cursor: pointer, as .eq-fader gives it.
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep p.gains[i] in a *ui.Signal and pass it
	sl := ui.SliderBase(&p.gains[i], -12, 12, ui.SliderOptions{Step: 0.5, Orientation: ui.Vertical}).Key("band-"+itoa(i)).Style(mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Width(24), mygostyle.Height(120), mygostyle.Padding(6, 0, 6, 0)).Label(label + " Hz gain").Tooltip(eqTooltip(label, p.gains[i]))
	// Map dB (-12…+12) to a fraction of the track from the 0 dB midpoint.
	off := float32(p.gains[i] / 24)
	from, to := 0.5+min(0, off), 0.5+max(0, off)
	sl.Draw(func(pt *ui.Painter, r ui.Rect) {
		x := r.X + r.W/2
		y0, h := r.Y+6, r.H-12
		pt.Fill(ui.Rect{X: x - 2, Y: y0, W: 4, H: h}, k.Secondary, 2)
		pt.Fill(ui.Rect{X: x - 2, Y: y0 + h*(1-to), W: 4, H: h * (to - from)}, k.Primary, 2)
		pt.Fill(ui.Rect{X: x - 6, Y: y0 + h*(1-to-from) + h/2 - 6, W: 12, H: 12}, k.Foreground, 6)
	})
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	changed := sl.Changed()
	if d := modifiedArrow(sl); d != 0 {
		if v := stepSlider(p.gains[i], d, 0.5, -12, 12); v != p.gains[i] {
			p.gains[i], changed = v, true
		}
	}
	if changed {
		s.commitEQ(p, p.settings.Audio.EQ.Enabled, "custom", p.gains)
	}
}

func eqTooltip(label string, db float64) string {
	sign := ""
	if db > 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s Hz: %s%.1f dB", label, sign, db)
}

func bandAt(bands []float64, i int) float64 {
	if i < len(bands) {
		return bands[i]
	}
	return 0
}

func bandLabel(f float64) string {
	if f >= 1000 {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", f/1000), ".0") + "k"
	}
	return itoa(int(f + 0.5))
}

// eqGains is the strip's copy of the stored gains. A list that isn't
// there, in a settings.json written by hand or before the EQ, reads as
// every band flat (`eq?.gains ?? Array(10).fill(0)`), so the EQ can be on
// and still have its faders.
func eqGains(stored []float64) []float64 {
	if stored == nil {
		return make([]float64, eq.BandCount)
	}
	return append([]float64(nil), stored...)
}

// volumeLevel reads the stored level: empty and anything unknown is
// normal, as App reads it.
func volumeLevel(raw string) string {
	switch raw {
	case "loud", "quiet":
		return raw
	}
	return "normal"
}

// volumeLevels is the Loud / Normal / Quiet choice, in hintModes' grammar.
// Not live, it shows the stored choice and takes no press.
func (s *Shell) volumeLevels(p *prefs, live bool) {
	k := &s.k
	current := volumeLevel(p.settings.Playback.VolumeLevel)
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Background, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Padding(2), mygostyle.Radius(rounded), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border), mygostyle.Background(theme.WithAlpha(k.Background, 0.6))).Children(func() {
		for _, m := range []struct{ level, label string }{
			{"loud", "Loud"}, {"normal", "Normal"}, {"quiet", "Quiet"},
		} {
			b := ui.ButtonBase().Key("level-"+m.level).Style(mygostyle.Padding(4, 10, 4, 10), mygostyle.Radius(roundMD)).
				Label(m.label).Disabled(!live)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case current == m.level:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.Secondary)
				ink = k.Foreground
			case live && b.Hovered():
				ink = k.Foreground
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if live && b.Clicked() && p.loaded && current != m.level {
				next, previous := m.level, p.settings.Playback.VolumeLevel
				p.settings.Playback.VolumeLevel = next
				s.prefsSave("SetVolumeLevel", "Couldn't save setting",
					func() { p.settings.Playback.VolumeLevel = previous },
					func() error { return s.b.SetVolumeLevel(next) })
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(m.label)).Style(mygostyle.TextColor(ink), mygostyle.NoWrap(true))
			})
		}
	})
}

// commitEQ shows the change at once and arms the debounce.
func (s *Shell) commitEQ(p *prefs, enabled bool, preset string, gains []float64) {
	c := ui.Current()
	if !p.loaded {
		return
	}
	p.settings.Audio.EQ.Enabled = enabled
	p.settings.Audio.EQ.Preset = preset
	p.settings.Audio.EQ.Gains = append([]float64(nil), gains...)
	p.eqDue = c.Now().Add(250 * time.Millisecond)
}

// flushEQ is the trailing edge of the debounce: the frame that arrives
// after the last change writes it. The Preferences overlay runs it every
// frame, so the write does not wait on the Playback tab being drawn again.
func (s *Shell) flushEQ(p *prefs) {
	c := ui.Current()
	if p.eqDue.IsZero() {
		return
	}
	if left := p.eqDue.Sub(c.Now()); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return
	}
	s.saveEQ(p)
}

// saveEQ writes a change the debounce still holds, now; with none pending
// it does nothing.
func (s *Shell) saveEQ(p *prefs) {
	if p.eqDue.IsZero() {
		return
	}
	p.eqDue = time.Time{}
	p.eqSaves++
	seq, epoch := p.eqSaves, s.epoch
	e := p.settings.Audio.EQ
	gains := append([]float64(nil), e.Gains...)
	b := s.b
	background(func() {
		err := b.SetEQ(e.Enabled, e.Preset, gains)
		if err == nil {
			return
		}
		logQuiet("SetEQ", err)
		// A failed save changes nothing (App.SetEQ), so what is stored is
		// what plays: the switch, the preset and the faders go back to it,
		// as every other control here does (prefsSave), unless a newer
		// change has been made since, which is the user's latest word
		// (aria.fm-i24e.33).
		stored := b.GetSettings().Audio.EQ
		s.update(func() {
			// Saved at a session's end (resetSession), it is that
			// session's: the next one's Preferences and toasts aren't
			// its to touch (aria.fm-i24e.33).
			if s.epoch != epoch {
				return
			}
			if p.eqSaves == seq && p.eqDue.IsZero() {
				stored.Gains = append([]float64(nil), stored.Gains...)
				p.settings.Audio.EQ = stored
				p.gains = eqGains(stored.Gains)
			}
			s.toast(formatError(err, "Couldn't save EQ"), toastError, "")
		})
	})
}

// presetSelect is a listbox styled like the app's context menus, as the
// 0.8.x app's was: a native popup is an OS-level menu that cannot be themed.
func (s *Shell) presetSelect(p *prefs, presets []eq.Preset) {
	k := &s.k
	value := p.settings.Audio.EQ.Preset
	// The presets, then the curves the listener kept by name
	// (aria.fm-0hrx.19, overlay_preferences_eq.go).
	curves := p.settings.Audio.EQCurves
	options, _ := eqChoices(value, presets, curves)
	presetLabel := func(name string) string { return eqChoiceLabel(curves, name) }

	ui.Box().Style(mygostyle.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key("preset").Style(mygostyle.MinWidth(136), mygostyle.Padding(6, 10, 6, 10), mygostyle.Radius(rounded), mygostyle.Background(k.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border), mygostyle.Cursor(mygostyle.CursorPointer)).Label("EQ preset")
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			b.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))
		}
		// TODO(mygo 1.0): this handler changes p.presetOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			p.presetOpen = !p.presetOpen
		})
		b.Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(presetLabel(value))).Style(mygostyle.TextColor(k.Foreground), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				chevron := ui.Icon(icon("chevron-down")).Style(mygostyle.FontSize(12), mygostyle.NoShrink(true), mygostyle.Opacity(0.6), mygostyle.TextColor(k.Foreground))
				if p.presetOpen {
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					chevron.Rotate(180)
				}
			})
		})
		if !p.presetOpen {
			return
		}
		// A press outside closes it, as the 0.8.x app's pointerdown
		// handler did. Asked after the list is built, so a press ON the
		// list is inside the trigger's popover and chooses a preset instead
		// (otherwise the row is gone before the pointer comes up).
		defer func() {
			b.OnPressOutside(func() {
				p.presetOpen = false
			})
		}()
		// The presets and an optional "Custom" row fit the modal; the
		// listener's own curves can outgrow it, so the list is as tall as
		// ten rows at most and scrolls past that (aria.fm-0hrx.19).
		ui.Overlay(func() {
			// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
			s.body(ui.ScrollView()).Key("preset-list").AttachTo(b, mygostyle.AnchorBottomRight, mygostyle.AnchorTopRight).
				Style(mygostyle.Margin(4, 0, 0, 0), mygostyle.MinWidth(136), mygostyle.MaxWidth(240), mygostyle.MaxHeight(presetListMax), mygostyle.Padding(6), mygostyle.Radius(roundMD), mygostyle.Background(k.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.Border), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.25)})).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, name := range options {
					selected := name == value
					row := ui.ButtonBase().Key("preset-"+name).Style(mygostyle.Padding(6, 10, 6, 10), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(presetLabel(name))
					ink := k.Foreground
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					switch {
					case selected:
						// Selected uses a tinted wash, like the rest of the
						// app, not a solid fill.
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Background(theme.WithAlpha(k.Primary, 0.15))
						ink = k.Primary
					case row.Hovered():
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Background(theme.WithAlpha(k.Foreground, 0.05))
					}
					row.OnClick(func() {
						s.applyPreset(p, presets, name)
						p.presetOpen = false
					})
					row.Children(func() {
						ui.Row().Style(mygostyle.Grow(1), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textXS.on(ui.Text(presetLabel(name))).Style(mygostyle.TextColor(ink), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
							if selected {
								// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(icon("check")).Style(mygostyle.FontSize(12), mygostyle.NoShrink(true), mygostyle.TextColor(ink))
							}
						})
					})
				}
			})
		})
	})
}

// eqPresetCount is how many presets the Equalizer row says there are, in
// the word the row uses; a test holds it to eq.Presets.
const eqPresetCount = "Nine"

// presetListMax is ten of the preset list's 28px rows and its padding.
const presetListMax = 10*28 + 12

func (s *Shell) applyPreset(p *prefs, presets []eq.Preset, name string) {
	if kept, ok := eqCurve(p.settings.Audio.EQCurves, name); ok {
		p.gains = eqGains(kept.Gains)
		s.commitEQ(p, p.settings.Audio.EQ.Enabled, kept.Name, p.gains)
		return
	}
	for _, preset := range presets {
		if preset.Name != name {
			continue
		}
		p.gains = append([]float64(nil), preset.Gains[:]...)
		s.commitEQ(p, p.settings.Audio.EQ.Enabled, name, p.gains)
		return
	}
}

// presetLabel is "hip-hop" -> "Hip Hop". Preset names are lowercase kebab
// on the Go side.
func presetLabel(name string) string {
	words := strings.Split(name, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// primaryButton is the brand pill both Apply and Download & install are.
func (s *Shell) primaryButton(key, label string, size textSize, radius float32, disabled bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(radius)).Label(label).
		Disabled(disabled)
	bg := k.Primary
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !disabled {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	if disabled {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		b.Cursor(mygostyle.CursorNotAllowed)
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(bg).Style(ui.LiveOpacity(dim(disabled, 0.3))).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		size.on(ui.Text(label)).Style(mygostyle.TextColor(k.PrimaryFg))
	})
	return b
}

// firstImage is `images?.[0]?.url`: the first image as the provider lists
// them, whatever its width, for the places the 0.8.x app took it so and
// not through artUrl (the account's avatar, aria.fm-i24e.23).
func firstImage(imgs []types.Image) string {
	if len(imgs) == 0 {
		return ""
	}
	return imgs[0].URL
}
