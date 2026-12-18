package window

import (
	"fmt"
	"strings"
	"time"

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
func (s *Shell) cacheTab(c *ui.Context, p *prefs) {
	k := &s.k
	stats, statsDone, _ := load(s, "cache-stats", func(b Backend) (types.CacheStats, error) {
		return b.GetCacheStats(), nil
	})
	persisted := bytesToGiB(p.settings.Cache.AudioLimitBytes)
	dirty := p.draftGiB != persisted

	ui.Column(c).Gap(24).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Children(func() {
				textSM.on(ui.Text(c, "Audio cache limit")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				textXS.on(ui.Text(c, formatGiBLabel(p.draftGiB)).Font(fontMono)).
					TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
			})
			s.cacheSlider(c, p)
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for _, caption := range []string{"0 — UNLIMITED", "50 GIB"} {
					text10.on(ui.Text(c, caption).Key(caption).Font(fontMono)).LetterSpacing(1).
						TextColor(theme.WithAlpha(k.MutedForeground, 0.5))
				}
			})
			textXS.on(ui.Text(c, "Audio you've played is kept on disk, so hearing it again doesn't download it again. "+
				"Past this size, whatever you played longest ago is deleted first. Changing the limit "+
				"reconnects to Spotify, which stops playback for a moment.").
				Margin(4, 0, 0, 0)).LineHeight(1.625).TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
			ui.Row(c).Margin(8, 0, 0, 0).Gap(8).Children(func() {
				apply := s.primaryButton(c, "cache-apply", "Apply", textSM, rounded, !dirty || p.busy)
				if apply.Clicked() && dirty && !p.busy {
					s.applyCacheLimit(p)
				}
				if dirty {
					b := ui.ButtonBase(c.Key("cache-reset")).PaddingX(12).PaddingY(6).Label("Reset").
						Disabled(p.busy)
					ink := theme.WithAlpha(k.MutedForeground, 0.8)
					if b.Hovered() {
						ink = k.Foreground
					}
					if b.Clicked() && !p.busy {
						p.draftGiB = persisted
					}
					b.Children(func() { textSM.on(ui.Text(c, "Reset")).TextColor(ink) })
				}
			})
		})

		s.prefsRule(c, "cache-rule")

		ui.Column(c).Gap(8).Children(func() {
			textSM.on(ui.Text(c, "Storage")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			switch {
			case statsDone && stats.Enabled:
				ui.Column(c).Children(func() {
					textXS.on(ui.Text(c, "used "+fmtBytes(stats.UsedBytes)+" · "+itoa(stats.FileCount)+" files").
						Font(fontMono)).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
					// The breakdown: cover art and audio call for different
					// responses, so a single total isn't actionable
					// (aria.fm-5eld).
					if len(stats.Parts) > 0 {
						ui.Column(c).Margin(4, 0, 0, 0).Children(func() {
							for _, part := range stats.Parts {
								line := part.Name + " " + fmtBytes(part.UsedBytes)
								if part.LimitBytes > 0 {
									line += " / " + fmtBytes(part.LimitBytes)
								}
								textXS.on(ui.Text(c, line).Key(part.Name).Font(fontMono)).
									TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
							}
						})
					}
					textXS.on(ui.Text(c, stats.Path).Margin(4, 0, 0, 0).Font(fontMono)).
						TextColor(theme.WithAlpha(k.MutedForeground, 0.5)).SingleLine().MinWidth(0)
				})
			case statsDone:
				textXS.on(ui.Text(c, "cache unavailable on this system")).
					TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
			}
			if p.confirmingClear {
				ui.Row(c).Margin(4, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					textXS.on(ui.Text(c, "Remove all cached audio, cover art and metadata? Active playback will restart.")).TextColor(theme.WithAlpha(k.Foreground, 0.8)).Grow(1).Basis(0).MinWidth(0)
					confirm := ui.ButtonBase(c.Key("cache-confirm")).PaddingX(12).PaddingY(4).Radius(rounded).
						Label("Confirm").Disabled(p.busy)
					bg := k.Destructive
					if confirm.Hovered() {
						bg = theme.WithAlpha(k.Destructive, 0.9)
					}
					if confirm.Clicked() && !p.busy {
						s.clearCache(p)
					}
					confirm.Background(bg).Opacity(dim(p.busy, 0.3)).Children(func() {
						textXS.on(ui.Text(c, "Confirm")).TextColor(k.DestructiveFg)
					})
					cancel := ui.ButtonBase(c.Key("cache-cancel")).PaddingX(12).PaddingY(4).Label("Cancel").
						Disabled(p.busy)
					ink := theme.WithAlpha(k.MutedForeground, 0.8)
					if cancel.Hovered() {
						ink = k.Foreground
					}
					if cancel.Clicked() {
						p.confirmingClear = false
					}
					cancel.Children(func() { textXS.on(ui.Text(c, "Cancel")).TextColor(ink) })
				})
			} else {
				disabled := p.busy || !statsDone || !stats.Enabled
				b := ui.ButtonBase(c.Key("cache-clear")).AlignSelf(ui.Start).PaddingX(12).PaddingY(6).
					Radius(rounded).BorderWidth(1).BorderColor(k.Border).Label("Clear cache").
					Disabled(disabled)
				ink := theme.WithAlpha(k.MutedForeground, 0.9)
				if b.Hovered() && !disabled {
					ink = k.Foreground
					b.BorderColor(theme.WithAlpha(k.Border, 0.8))
				}
				if b.Clicked() && !disabled {
					p.confirmingClear = true
				}
				b.Opacity(dim(disabled, 0.3)).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icon("trash-2")).FontSize(12).TextColor(ink)
						textXS.on(ui.Text(c, "Clear cache")).TextColor(ink)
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
func (s *Shell) cacheSlider(c *ui.Context, p *prefs) {
	k := &s.k
	sl := ui.SliderBase(c.Key("cache-limit"), &p.draftGiB, 0, 50).Step(1).Height(16).PaddingX(8).
		Label("Audio cache limit").Disabled(p.busy)
	if d := modifiedArrow(sl); d != 0 && !p.busy {
		p.draftGiB = stepSlider(p.draftGiB, d, 1, 0, 50)
	}
	at := float32(p.draftGiB / 50)
	sl.Opacity(dim(p.busy, 0.5)).Draw(func(pt *ui.Painter, r ui.Rect) {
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
	rangeTrack = ui.Hex("#efefef")
	rangeEdge  = ui.Hex("#767676")
)

// rangeBar is one run of the stock range's track: a pill in fill with the
// hairline around it, which Chromium lays at half strength over the fill.
func rangeBar(pt *ui.Painter, r ui.Rect, fill ui.Color) {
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
func (s *Shell) accountTab(c *ui.Context, p *prefs) {
	k := &s.k
	profile, done, err := load(s, "account-profile", func(b Backend) (*webapi.CurrentUser, error) {
		return b.GetAccountProfile()
	})
	if done && err != nil {
		// EmptyState.tsx, which the error case is the tab's only use of.
		ui.Column(c).PaddingY(64).PaddingX(24).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("user")).FontSize(32).TextColor(theme.WithAlpha(k.MutedForeground, 0.4))
			textSM.on(ui.Text(c, "Couldn't load account")).TextColor(theme.WithAlpha(k.Foreground, 0.8)).TextAlign(ui.Center)
			textXS.on(ui.Text(c, formatError(err, ""))).MaxWidth(384).LineHeight(1.625).
				TextColor(theme.WithAlpha(k.MutedForeground, 0.6)).TextAlign(ui.Center)
		})
		return
	}
	if !done || profile == nil {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(64, 64).Radius(roundFull).Background(k.Secondary)
			ui.Column(c).Gap(8).Children(func() {
				ui.Box(c).Size(160, 16).Radius(rounded).Background(k.Secondary)
				ui.Box(c).Size(112, 12).Radius(rounded).Background(theme.WithAlpha(k.Secondary, 0.6))
			})
		})
		return
	}

	ui.Column(c).Gap(24).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			// profile.images[0], the picture sign-in warmed (warmAccount).
			if bmp := s.art.get(firstImage(profile.Images)); bmp != nil {
				ui.Image(c, bmp).Size(64, 64).Fit(ui.Cover).Radius(roundFull).
					Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.3))
			} else {
				ui.Row(c).Size(64, 64).Radius(roundFull).Background(k.Secondary).
					Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon("user")).FontSize(26).TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				name := profile.DisplayName
				if name == "" {
					name = profile.ID
				}
				textLG.on(ui.Text(c, name)).TextColor(k.Foreground).SingleLine().MinWidth(0)
				if profile.Email != "" {
					textXS.on(ui.Text(c, profile.Email)).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).
						SingleLine().MinWidth(0)
				}
			})
		})

		ui.Column(c).Children(func() {
			s.definitionRow(c, "plan", "Plan", planLabel(profile.Product), "")
			s.definitionRow(c, "country", "Country", theme.OrDefault(profile.Country, "—"), "tnum")
			s.definitionRow(c, "user-id", "User ID", profile.ID, "mono")
		})

		b := ui.ButtonBase(c.Key("sign-out")).AlignSelf(ui.Start).PaddingX(16).PaddingY(6).Radius(rounded).
			BorderWidth(1).BorderColor(k.Border).Label("Sign out").Disabled(p.signingOut)
		ink := theme.WithAlpha(k.MutedForeground, 0.9)
		if b.Hovered() && !p.signingOut {
			ink = k.Foreground
			b.BorderColor(theme.WithAlpha(k.Border, 0.8))
		}
		if b.Clicked() && !p.signingOut {
			p.signingOut = true
			s.prefsSave("SignOut", "Sign out failed", func() { p.signingOut = false }, s.b.SignOut)
		}
		label := "Sign out"
		if p.signingOut {
			label = "Signing out…"
		}
		b.Opacity(dim(p.signingOut, 0.4)).Children(func() {
			textXS.on(ui.Text(c, label)).TextColor(ink)
		})
	})
}

// definitionRow is the <dl> both Account and About lay their facts out in.
// style is the value's: "tnum" for a figure, "mono" for an identifier,
// which is also smaller and never pushes the term off the row.
func (s *Shell) definitionRow(c *ui.Context, key, term, value, style string) {
	k := &s.k
	// `flex justify-between` with no items-center: a value in a shorter
	// line (the mono text-xs id) starts at the top of the row.
	ui.Row(c).Key(key).PaddingY(8).Justify(ui.SpaceBetween).Gap(16).AlignItems(ui.Start).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		textSM.on(ui.Text(c, term)).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		v := textSM.on(ui.Text(c, value)).TextColor(theme.WithAlpha(k.Foreground, 0.9)).SingleLine().MinWidth(0)
		switch style {
		case "tnum":
			v.FontFeatures("tnum")
		case "mono":
			textXS.on(v.Font(fontMono)).MaxWidthPercent(55)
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
func (s *Shell) aboutTab(c *ui.Context, p *prefs) {
	k := &s.k
	version, _, _ := load(s, "version", func(b Backend) (string, error) { return b.GetVersion(), nil })
	managed, _, _ := load(s, "managed-install", func(b Backend) (bool, error) { return b.IsManagedInstall(), nil })
	// What's New on-demand entry (aria.fm-7lx1): notes for the running
	// version, shown inline regardless of the auto-show toggle or prior
	// dismissal. None authored (dev builds) means no entry point.
	notes, _, _ := load(s, "whats-new", func(b Backend) (*whatsnew.Notes, error) { return b.GetWhatsNew(), nil })

	if p.showNotes && notes != nil {
		ui.Column(c).Gap(16).Children(func() {
			b := ui.ButtonBase(c.Key("notes-back")).AlignSelf(ui.Start).Label("Back")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() {
				p.showNotes = false
			}
			b.Children(func() { textXS.on(ui.Text(c, "← Back")).TextColor(ink) })
			s.whatsNewContent(c, notes)
		})
		return
	}

	ui.Column(c).Gap(20).Children(func() {
		ui.Column(c).Children(func() {
			textXL.on(ui.Text(c, "aria.fm")).FontWeight(300).TextColor(k.Foreground)
			textXS.on(ui.Text(c, theme.OrDefault(version, "—")).Margin(2, 0, 0, 0).Font(fontMono)).
				FontFeatures("tnum").TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
			if notes != nil {
				// mt-1.5 on a button left inline: its text-xs line sits on
				// the baseline of the body's line around it, which shows 3
				// under it (the 5 above are inside the margin).
				above, below := textBase.holding(textXS)
				b := ui.ButtonBase(c.Key("show-notes")).AlignSelf(ui.Start).Margin(max(6, above), 0, below, 0).
					Label("What's new in " + notes.Version)
				if b.Clicked() {
					p.showNotes = true
				}
				b.Children(func() {
					l := textXS.on(ui.Text(c, "What's new in "+notes.Version)).TextColor(k.Primary)
					if b.Hovered() {
						l.Underline()
					}
				})
			}
		})
		textSM.on(ui.Text(c, "A native Spotify desktop client, built on librespot. MIT licensed.")).LineHeight(1.625).TextColor(theme.WithAlpha(k.MutedForeground, 0.85))

		if managed {
			textXS.on(ui.Text(c, "Updates are managed by your package manager.")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		} else {
			s.updateControls(c, p)
		}

		ui.Column(c).Children(func() {
			s.definitionLink(c, "repository", "Repository", "gitlab.com/cmdly/aria.fm", prefsRepoURL)
			s.definitionRow(c, "license", "License", "MIT", "")
			s.noticesRow(c)
			s.definitionLink(c, "privacy", "Privacy", "aria.fm/privacy", prefsPrivacyURL)
			s.reportProblemRow(c)
		})
	})
}

// reportProblemRow is About's way to the bug report (aria.fm-gxdu.5), set
// out as the rows above it are.
func (s *Shell) reportProblemRow(c *ui.Context) {
	k := &s.k
	ui.Row(c).Key("report").PaddingY(8).Justify(ui.SpaceBetween).Gap(16).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		textSM.on(ui.Text(c, "Something wrong?")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		b := ui.ButtonBase(c.Key("report-problem")).Label("Report a problem")
		if b.Clicked() {
			s.openReport("")
		}
		b.Children(func() {
			l := textSM.on(ui.Text(c, "Report a problem")).TextColor(k.Primary)
			if b.Hovered() {
				l.Underline()
			}
		})
	})
}

func (s *Shell) definitionLink(c *ui.Context, key, term, label, url string) {
	k := &s.k
	ui.Row(c).Key(key).PaddingY(8).Justify(ui.SpaceBetween).Gap(16).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		textSM.on(ui.Text(c, term)).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		textSM.on(ui.Link(c, label, url)).TextColor(k.Primary)
	})
}

// updateControls is About's check-and-apply: the check, what it found, and
// the three ways a found update ends.
func (s *Shell) updateControls(c *ui.Context, p *prefs) {
	k := &s.k
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			label := "Check for updates"
			if p.checking {
				label = "Checking…"
			}
			disabled := p.checking || p.applying
			b := ui.ButtonBase(c.Key("check-update")).PaddingX(16).PaddingY(6).Radius(rounded).
				BorderWidth(1).BorderColor(k.Border).Label(label).Disabled(disabled)
			ink := theme.WithAlpha(k.MutedForeground, 0.9)
			if b.Hovered() && !disabled {
				ink = k.Foreground
				b.BorderColor(theme.WithAlpha(k.Border, 0.8))
			}
			if b.Clicked() && !disabled {
				s.checkForUpdate(p)
			}
			b.Opacity(dim(disabled, 0.4)).Children(func() {
				textXS.on(ui.Text(c, label)).TextColor(ink)
			})
			if p.info != nil && !p.info.Available && !p.applied && p.info.Status != updater.StatusNoAsset {
				textXS.on(ui.Text(c, "You're up to date.")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
			}
		})

		if p.info != nil && !p.info.Available && !p.applied && p.info.Status == updater.StatusNoAsset {
			ui.Column(c).Gap(4).Children(func() {
				textXS.on(ui.Text(c, p.info.Version+" is available, but this install can't update itself.")).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				textXS.on(ui.Link(c, "Download it from the releases page", prefsRepoURL+"/-/releases")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).Underline()
			})
		}

		if p.info != nil && p.info.Available && !p.applied {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				textXS.on(ui.Text(c, p.info.Version+" available")).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				label := "Download & install"
				if p.applying {
					label = "Downloading…"
				}
				b := s.primaryButton(c, "apply-update", label, textXS, roundFull, p.applying)
				if b.Clicked() && !p.applying {
					s.applyUpdate(p)
				}
			})
		}

		if p.applied {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				textXS.on(ui.Text(c, appliedUpdateCopy(p.info, s.relaunch != nil))).TextColor(k.Success)
				// On macOS the bundle was replaced under the running
				// process, so only a restart applies the update
				// (aria.fm-qcdr).
				if (p.info == nil || p.info.Method != "installer") && s.relaunch != nil {
					b := ui.ButtonBase(c.Key("restart-now")).PaddingX(12).PaddingY(4).Radius(rounded).Label("Restart now")
					bg := k.Primary
					if b.Hovered() {
						bg = theme.WithAlpha(k.Primary, 0.9)
					}
					if b.Clicked() {
						s.relaunch()
					}
					b.Background(bg).Children(func() {
						textXS.on(ui.Text(c, "Restart now")).TextColor(k.PrimaryFg)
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
func (s *Shell) playbackTab(c *ui.Context, p *prefs) {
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

	ui.Column(c).Gap(16).Children(func() {
		s.prefsRow(c, "autoplay", "Autoplay similar songs",
			"When an album, playlist or queue runs out, playback goes on with songs like them.",
			func() {
				if s.toggleSwitch(c, "autoplay-toggle", autoplay, "Autoplay similar songs") && p.loaded {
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

		s.prefsRule(c, "autoplay-rule")

		s.prefsRow(c, "normalisation", "Volume normalization",
			"Evens out the loudness of different songs.",
			func() {
				if s.toggleSwitch(c, "normalisation-toggle", normalisation, "Volume normalization") && p.loaded {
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
		ui.Column(c).Key("volume-level-dim").Opacity(dim(!normalisation, 0.5)).Children(func() {
			s.prefsRow(c, "volume-level", "Volume level",
				"Loud for a noisy room, Quiet for a still one. Normal is what most music is mastered for.",
				func() { s.volumeLevels(c, p, normalisation) })
		})

		mono := p.settings.Audio.Mono
		s.prefsRow(c, "mono", "Mono audio", "Plays the same sound in both ears.", func() {
			if s.toggleSwitch(c, "mono-toggle", mono, "Mono audio") && p.loaded {
				p.settings.Audio.Mono = !mono
				s.prefsSave("SetMonoAudio", "Couldn't save setting",
					func() { p.settings.Audio.Mono = mono },
					func() error { return s.b.SetMonoAudio(!mono) })
			}
		})

		s.prefsRule(c, "normalisation-rule")

		s.prefsRow(c, "equalizer", "Equalizer",
			eqPresetCount+" presets, or your own curve saved by name.", func() {
				if s.toggleSwitch(c, "eq-toggle", enabled, "Equalizer") && p.loaded {
					s.commitEQ(c, p, !enabled, p.settings.Audio.EQ.Preset, p.gains)
				}
			})

		if enabled {
			ui.Row(c).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				textSM.on(ui.Text(c, "Preset")).TextColor(theme.WithAlpha(s.k.Foreground, 0.9))
				ui.Row(c).Key("preset-controls").Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
					s.curveControl(c, p)
					s.presetSelect(c, p, presets)
				})
			})
			s.curveNameRow(c, p)
			s.eqStrip(c, p, bands)
		}

		s.prefsRule(c, "equalizer-rule")

		// Stored as "off" so a file from before the switch plays everything
		// (aria.fm-0hrx.14). The rows on screen follow at once.
		allow := !p.settings.Playback.ExplicitOff
		s.prefsRow(c, "explicit", "Allow explicit content",
			"Off skips songs marked explicit, and says so when it does.",
			func() {
				if s.toggleSwitch(c, "explicit-toggle", allow, "Allow explicit content") && p.loaded {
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
func (s *Shell) eqStrip(c *ui.Context, p *prefs, bands []float64) {
	k := &s.k
	ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
		// The ends sit half a line outside the track (-top-1.5, -bottom-1.5),
		// so +12 and −12 line up with the travel's ends rather than with
		// the text above and below them.
		ui.Column(c).Size(32, 120).Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.End).Children(func() {
			for i, mark := range []string{"+12", "0", "−12"} {
				l := text10.on(ui.Text(c, mark).Key(mark).Font(fontMono)).
					TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
				switch i {
				case 0:
					l.Margin(-6, 0, 0, 0)
				case 2:
					l.Margin(0, 0, -6, 0)
				}
			}
		})
		for i := range p.gains {
			label := bandLabel(bandAt(bands, i))
			ui.Column(c).Key(i).Gap(4).AlignItems(ui.Center).Children(func() {
				s.eqFader(c, p, i, label)
				text10.on(ui.Text(c, label).Font(fontMono)).TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
			})
		}
	})
}

func (s *Shell) eqFader(c *ui.Context, p *prefs, i int, label string) {
	k := &s.k
	// cursor: pointer, as .eq-fader gives it.
	sl := ui.SliderBase(c.Key("band-"+itoa(i)), &p.gains[i], -12, 12).Step(0.5).Vertical().Cursor(ui.CursorPointer).
		Size(24, 120).PaddingY(6).Label(label + " Hz gain").Tooltip(eqTooltip(label, p.gains[i]))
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
	changed := sl.Changed()
	if d := modifiedArrow(sl); d != 0 {
		if v := stepSlider(p.gains[i], d, 0.5, -12, 12); v != p.gains[i] {
			p.gains[i], changed = v, true
		}
	}
	if changed {
		s.commitEQ(c, p, p.settings.Audio.EQ.Enabled, "custom", p.gains)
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
func (s *Shell) volumeLevels(c *ui.Context, p *prefs, live bool) {
	k := &s.k
	current := volumeLevel(p.settings.Playback.VolumeLevel)
	ui.Row(c).Shrink(0).Padding(2).Radius(rounded).BorderWidth(1).BorderColor(k.Border).
		Background(theme.WithAlpha(k.Background, 0.6)).Children(func() {
		for _, m := range []struct{ level, label string }{
			{"loud", "Loud"}, {"normal", "Normal"}, {"quiet", "Quiet"},
		} {
			b := ui.ButtonBase(c.Key("level-" + m.level)).PaddingX(10).PaddingY(4).Radius(roundMD).
				Label(m.label).Disabled(!live)
			ink := k.MutedForeground
			switch {
			case current == m.level:
				b.Background(k.Secondary)
				ink = k.Foreground
			case live && b.Hovered():
				ink = k.Foreground
			}
			if live && b.Clicked() && p.loaded && current != m.level {
				next, previous := m.level, p.settings.Playback.VolumeLevel
				p.settings.Playback.VolumeLevel = next
				s.prefsSave("SetVolumeLevel", "Couldn't save setting",
					func() { p.settings.Playback.VolumeLevel = previous },
					func() error { return s.b.SetVolumeLevel(next) })
			}
			b.Children(func() { textXS.on(ui.Text(c, m.label)).TextColor(ink).NoWrap() })
		}
	})
}

// commitEQ shows the change at once and arms the debounce.
func (s *Shell) commitEQ(c *ui.Context, p *prefs, enabled bool, preset string, gains []float64) {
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
func (s *Shell) flushEQ(c *ui.Context, p *prefs) {
	if p.eqDue.IsZero() {
		return
	}
	if left := p.eqDue.Sub(c.Now()); left > 0 {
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
func (s *Shell) presetSelect(c *ui.Context, p *prefs, presets []eq.Preset) {
	k := &s.k
	value := p.settings.Audio.EQ.Preset
	// The presets, then the curves the listener kept by name
	// (aria.fm-0hrx.19, overlay_preferences_eq.go).
	curves := p.settings.Audio.EQCurves
	options, _ := eqChoices(value, presets, curves)
	presetLabel := func(name string) string { return eqChoiceLabel(curves, name) }

	ui.Box(c).Shrink(0).Children(func() {
		b := ui.ButtonBase(c.Key("preset")).MinWidth(136).PaddingX(10).PaddingY(6).Radius(rounded).
			Background(k.Card).BorderWidth(1).BorderColor(k.Border).Label("EQ preset").Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))
		}
		if b.Clicked() {
			p.presetOpen = !p.presetOpen
		}
		b.Children(func() {
			ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				textXS.on(ui.Text(c, presetLabel(value))).TextColor(k.Foreground).SingleLine().MinWidth(0)
				chevron := ui.Icon(c, icon("chevron-down")).FontSize(12).Shrink(0).Opacity(0.6).TextColor(k.Foreground)
				if p.presetOpen {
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
			if b.PressedOutside() {
				p.presetOpen = false
			}
		}()
		// The presets and an optional "Custom" row fit the modal; the
		// listener's own curves can outgrow it, so the list is as tall as
		// ten rows at most and scrolls past that (aria.fm-0hrx.19).
		ui.Overlay(c, func() {
			s.body(ui.Scroll(c)).Key("preset-list").AttachTo(b, ui.AnchorBottomRight, ui.AnchorTopRight).
				Margin(4, 0, 0, 0).MinWidth(136).MaxWidth(240).MaxHeight(presetListMax).Padding(6).Radius(roundMD).Background(k.Card).
				BorderWidth(1).BorderColor(k.Border).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
				for _, name := range options {
					selected := name == value
					row := ui.ButtonBase(c.Key("preset-" + name)).PaddingX(10).PaddingY(6).Radius(6).
						Label(presetLabel(name)).Cursor(ui.CursorPointer)
					ink := k.Foreground
					switch {
					case selected:
						// Selected uses a tinted wash, like the rest of the
						// app, not a solid fill.
						row.Background(theme.WithAlpha(k.Primary, 0.15))
						ink = k.Primary
					case row.Hovered():
						row.Background(theme.WithAlpha(k.Foreground, 0.05))
					}
					if row.Clicked() {
						s.applyPreset(c, p, presets, name)
						p.presetOpen = false
					}
					row.Children(func() {
						ui.Row(c).Grow(1).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
							textXS.on(ui.Text(c, presetLabel(name))).TextColor(ink).SingleLine().MinWidth(0)
							if selected {
								ui.Icon(c, icon("check")).FontSize(12).Shrink(0).TextColor(ink)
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

func (s *Shell) applyPreset(c *ui.Context, p *prefs, presets []eq.Preset, name string) {
	if kept, ok := eqCurve(p.settings.Audio.EQCurves, name); ok {
		p.gains = eqGains(kept.Gains)
		s.commitEQ(c, p, p.settings.Audio.EQ.Enabled, kept.Name, p.gains)
		return
	}
	for _, preset := range presets {
		if preset.Name != name {
			continue
		}
		p.gains = append([]float64(nil), preset.Gains[:]...)
		s.commitEQ(c, p, p.settings.Audio.EQ.Enabled, name, p.gains)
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
func (s *Shell) primaryButton(c *ui.Context, key, label string, size textSize, radius float32, disabled bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).PaddingX(16).PaddingY(6).Radius(radius).Label(label).
		Disabled(disabled)
	bg := k.Primary
	if b.Hovered() && !disabled {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	if disabled {
		b.Cursor(ui.CursorNotAllowed)
	}
	b.Background(bg).Opacity(dim(disabled, 0.3)).Children(func() {
		size.on(ui.Text(c, label)).TextColor(k.PrimaryFg)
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
