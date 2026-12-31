package window

import (
	"fmt"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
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

// repaintOn repaints el, whose Draw reads the Shell's state as it paints,
// on every revision: Draw follows no signal of its own.
func (s *Shell) repaintOn(el ui.Element) {
	ui.Effect(func() {
		s.follow()
		el.Repaint()
	})
}

// outlineButton is the bordered pill Clear cache, Sign out and Check for
// updates are: its hairline lightens under the pointer, and a disabled one
// keeps its rest look at its own dim (dim), not MyGo's.
func (s *Shell) outlineButton(b ui.Element, disabled func() bool, faded float32) ui.Element {
	k := &s.k
	return b.Disabled(disabled).DimDisabled(false).Style(
		mygostyle.BorderWidth(1),
		s.themed(func() mygostyle.Attr {
			return mygostyle.Of(mygostyle.BorderColor(k.Border),
				mygostyle.Hover(mygostyle.BorderColor(theme.WithAlpha(k.Border, 0.8))),
				mygostyle.Disabled(mygostyle.BorderColor(k.Border)))
		}),
		s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.9), s.tokenOf(&k.Foreground)),
		ui.LiveOpacity(bind(s, func() float32 { return dim(disabled(), faded) })))
}

// cacheTab owns the audio cache limit slider, Apply and Clear cache. The
// slider is in GiB integers (range 0–50, where 0 = Unlimited) for
// Spotix-parity; values are persisted in bytes.
func (s *Shell) cacheTab(p *prefs) {
	k := &s.k
	stats := func() (types.CacheStats, bool) {
		st, done, _ := load(s, "cache-stats", func(b Backend) (types.CacheStats, error) {
			return b.GetCacheStats(), nil
		})
		return st, done
	}
	persisted := func() float64 { return bytesToGiB(p.settings.Cache.AudioLimitBytes) }
	dirty := s.when(func() bool { return p.draftGiB != persisted() })

	ui.Column().Style(mygostyle.Gap(24)).Children(func() {
		ui.Column().Style(mygostyle.Gap(8)).Children(func() {
			ui.Row().Style(mygostyle.Align(mygostyle.Baseline), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				textSM.on(ui.Text("Audio cache limit")).Style(mygostyle.FontWeight(500), mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.9)))
				textXS.on(ui.Text(s.text(func() string { return formatGiBLabel(p.draftGiB) }))).Style(mygostyle.Font(fontMono)).
					Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
			})
			s.cacheSlider(p)
			ui.Row().Style(mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				for _, caption := range []string{"0 — UNLIMITED", "50 GIB"} {
					text10.on(ui.Text(caption).Key(caption)).Style(mygostyle.Font(fontMono)).Style(mygostyle.LetterSpacing(1), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.5)))
				}
			})
			textXS.on(ui.Text("Audio you've played is kept on disk, so hearing it again doesn't download it again. "+
				"Past this size, whatever you played longest ago is deleted first. Changing the limit "+
				"reconnects to Spotify, which stops playback for a moment.").
				Style(mygostyle.Margin(4, 0, 0, 0))).Style(mygostyle.LineHeight(1.625), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.6)))
			ui.Row().Style(mygostyle.Margin(8, 0, 0, 0), mygostyle.Gap(8)).Children(func() {
				apply := s.primaryButton("cache-apply", "Apply", textSM, rounded, func() bool { return !dirty() || p.busy })
				apply.OnClick(s.act(func() {
					if dirty() && !p.busy {
						s.applyCacheLimit(p)
					}
				}))
				ui.Show(dirty, func() {
					b := ui.ButtonBase().Key("cache-reset").Style(mygostyle.Padding(6, 12, 6, 12)).Label("Reset").
						Disabled(bind(s, func() bool { return p.busy }))
					b.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.8), s.tokenOf(&k.Foreground)))
					b.OnClick(s.act(func() {
						if !p.busy {
							p.draftGiB = persisted()
						}
					}))
					b.Children(func() {
						textSM.on(ui.Text("Reset"))
					})
				})
			})
		})

		s.prefsRule("cache-rule")

		ui.Column().Style(mygostyle.Gap(8)).Children(func() {
			textSM.on(ui.Text("Storage")).Style(mygostyle.FontWeight(500), mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.9)))
			// The readout is made from the stats as they stand, and again
			// whenever they change (a clear, an applied cap).
			ui.DynamicOn(bind(s, func() string {
				st, done := stats()
				if !done {
					return ""
				}
				return fmt.Sprintf("%+v", st)
			}), func(string) {
				st, done := stats()
				switch {
				case done && st.Enabled:
					ui.Column().Children(func() {
						textXS.on(ui.Text("used " + fmtBytes(st.UsedBytes) + " · " + itoa(st.FileCount) + " files")).Style(mygostyle.Font(fontMono)).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
						// The breakdown: cover art and audio call for different
						// responses, so a single total isn't actionable
						// (aria.fm-5eld).
						if len(st.Parts) > 0 {
							ui.Column().Style(mygostyle.Margin(4, 0, 0, 0)).Children(func() {
								for _, part := range st.Parts {
									line := part.Name + " " + fmtBytes(part.UsedBytes)
									if part.LimitBytes > 0 {
										line += " / " + fmtBytes(part.LimitBytes)
									}
									textXS.on(ui.Text(line).Key(part.Name)).Style(mygostyle.Font(fontMono)).
										Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.6)))
								}
							})
						}
						textXS.on(ui.Text(st.Path).Style(mygostyle.Margin(4, 0, 0, 0))).Style(mygostyle.Font(fontMono)).
							Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.5)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					})
				case done:
					textXS.on(ui.Text("cache unavailable on this system")).
						Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.6)))
				}
			})
			ui.Show(s.when(func() bool { return p.confirmingClear }), func() {
				busy := s.when(func() bool { return p.busy })
				ui.Row().Style(mygostyle.Margin(4, 0, 0, 0), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
					textXS.on(ui.Text("Remove all cached audio, cover art and metadata? Active playback will restart.")).Style(mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.8)), mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0))
					confirm := ui.ButtonBase().Key("cache-confirm").Style(mygostyle.Padding(4, 12, 4, 12), mygostyle.Radius(rounded)).
						Label("Confirm").Disabled(busy).DimDisabled(false)
					confirm.Style(s.themed(func() mygostyle.Attr {
						return mygostyle.Of(mygostyle.Background(k.Destructive), mygostyle.TextColor(k.DestructiveFg),
							mygostyle.Hover(mygostyle.Background(theme.WithAlpha(k.Destructive, 0.9))))
					}), ui.LiveOpacity(func() float32 { return dim(busy(), 0.3) }))
					confirm.OnClick(s.act(func() {
						if !p.busy {
							s.clearCache(p)
						}
					}))
					confirm.Children(func() {
						textXS.on(ui.Text("Confirm"))
					})
					cancel := ui.ButtonBase().Key("cache-cancel").Style(mygostyle.Padding(4, 12, 4, 12)).Label("Cancel").
						Disabled(busy)
					cancel.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.8), s.tokenOf(&k.Foreground)))
					cancel.OnClick(s.act(func() {
						p.confirmingClear = false
					}))
					cancel.Children(func() {
						textXS.on(ui.Text("Cancel"))
					})
				})
			}, func() {
				disabled := s.when(func() bool {
					st, done := stats()
					return p.busy || !done || !st.Enabled
				})
				b := ui.ButtonBase().Key("cache-clear").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Padding(6, 12, 6, 12), mygostyle.Radius(rounded)).Label("Clear cache")
				s.outlineButton(b, disabled, 0.3)
				b.OnClick(s.act(func() {
					if !disabled() {
						p.confirmingClear = true
					}
				}))
				b.Children(func() {
					ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Icon(icon("trash-2")).Style(mygostyle.FontSize(12))
						textXS.on(ui.Text("Clear cache"))
					})
				})
			})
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
	busy := s.when(func() bool { return p.busy })
	sl := ui.SliderBase(fieldSignal(s, &p.draftGiB), 0, 50, ui.SliderOptions{Step: 1}).Key("cache-limit").Style(mygostyle.Height(16), mygostyle.Padding(0, 8, 0, 8)).
		Label("Audio cache limit").Disabled(busy).DimDisabled(false)
	onModifiedArrow(sl, func(d float64) {
		s.act(func() {
			if !p.busy {
				p.draftGiB = stepSlider(p.draftGiB, d, 1, 0, 50)
			}
		})()
	})
	// The value and the accent are read as it paints, and it is painted
	// again on every revision.
	sl.Style(ui.LiveOpacity(func() float32 { return dim(busy(), 0.5) })).Draw(func(pt *ui.Painter, r ui.Rect) {
		at := float32(p.draftGiB / 50)
		y := r.Y + r.H/2
		thumb := r.X + 8 + (r.W-16)*at
		track := ui.Rect{X: r.X + 1, Y: y - 4, W: r.W - 2, H: 8}
		rangeBar(pt, track, rangeTrack)
		track.W = thumb - track.X
		rangeBar(pt, track, k.Primary)
		pt.Fill(ui.Rect{X: thumb - 7.5, Y: y - 7.5, W: 15, H: 15}, k.Primary, 7.5)
	})
	s.repaintOn(sl)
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

// accountPhase is what the Account tab is made from: loading, failed, or
// the profile it shows.
type accountPhase struct {
	done, failed bool
	profile      *webapi.CurrentUser
}

// accountTab shows the signed-in user's profile and a sign-out shortcut.
func (s *Shell) accountTab(p *prefs) {
	k := &s.k
	fetch := func() (*webapi.CurrentUser, bool, error) {
		return load(s, "account-profile", func(b Backend) (*webapi.CurrentUser, error) {
			return b.GetAccountProfile()
		})
	}
	ui.DynamicOn(bind(s, func() accountPhase {
		profile, done, err := fetch()
		return accountPhase{done: done, failed: err != nil, profile: profile}
	}), func(ph accountPhase) {
		if ph.done && ph.failed {
			_, _, err := fetch()
			// EmptyState.tsx, which the error case is the tab's only use of.
			ui.Column().Style(mygostyle.Padding(64, 24, 64, 24), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Icon(icon("user")).Style(mygostyle.FontSize(32), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.4)))
				textSM.on(ui.Text("Couldn't load account")).Style(mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.8)), mygostyle.TextAlign(mygostyle.Center))
				textXS.on(ui.Text(formatError(err, ""))).Style(mygostyle.MaxWidth(384), mygostyle.LineHeight(1.625), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.6)), mygostyle.TextAlign(mygostyle.Center))
			})
			return
		}
		if !ph.done || ph.profile == nil {
			ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Box().Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Background(s.tokenOf(&k.Secondary)))
				ui.Column().Style(mygostyle.Gap(8)).Children(func() {
					ui.Box().Style(mygostyle.Width(160), mygostyle.Height(16), mygostyle.Radius(rounded), mygostyle.Background(s.tokenOf(&k.Secondary)))
					ui.Box().Style(mygostyle.Width(112), mygostyle.Height(12), mygostyle.Radius(rounded), mygostyle.Background(s.tokenAlpha(&k.Secondary, 0.6)))
				})
			})
			return
		}
		s.accountProfile(p, ph.profile)
	})
}

// accountProfile is the Account tab once the profile has loaded.
func (s *Shell) accountProfile(p *prefs, profile *webapi.CurrentUser) {
	k := &s.k
	ui.Column().Style(mygostyle.Gap(24)).Children(func() {
		ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center)).Children(func() {
			// profile.images[0], the picture sign-in warmed (warmAccount),
			// shown once its bytes are in.
			avatar := s.text(func() string { return firstImage(profile.Images) })
			s.art.onScreenAt(avatar)
			ui.DynamicOn(bind(s, func() *ui.Bitmap { return s.art.get(avatar()) }), func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: mygostyle.RGBA(0, 0, 0, 0.3)}))
					return
				}
				ui.Row().Style(mygostyle.Width(64), mygostyle.Height(64), mygostyle.Radius(roundFull), mygostyle.Background(s.tokenOf(&k.Secondary)), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Icon(icon("user")).Style(mygostyle.FontSize(26), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.6)))
				})
			})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
				name := profile.DisplayName
				if name == "" {
					name = profile.ID
				}
				textLG.on(ui.Text(name)).Style(mygostyle.TextColor(s.tokenOf(&k.Foreground)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				if profile.Email != "" {
					textXS.on(ui.Text(profile.Email)).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				}
			})
		})

		ui.Column().Children(func() {
			s.definitionRow("plan", "Plan", planLabel(profile.Product), "")
			s.definitionRow("country", "Country", theme.OrDefault(profile.Country, "—"), "tnum")
			s.definitionRow("user-id", "User ID", profile.ID, "mono")
			own := clientIDSetup(s)
			s.loadClientID()
			ui.DynamicOn(bind(s, func() string { return own.saved }), func(id string) {
				if id == "" {
					s.definitionRow("client-id", "Client ID", "aria.fm's", "")
					return
				}
				s.definitionRow("client-id", "Client ID", id, "mono")
			})
		})

		s.prefsButton("client-id-change", "log-in", "Change Client ID", func() bool { return p.signingOut }).Style(mygostyle.AlignSelf(mygostyle.Start)).OnClick(s.act(s.openClientID))

		signingOut := s.when(func() bool { return p.signingOut })
		label := s.text(func() string {
			if p.signingOut {
				return "Signing out…"
			}
			return "Sign out"
		})
		b := ui.ButtonBase().Key("sign-out").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(rounded)).Label(label)
		s.outlineButton(b, signingOut, 0.4)
		b.OnClick(s.act(func() {
			if p.signingOut {
				return
			}
			p.signingOut = true
			s.prefsSave("SignOut", "Sign out failed", func() { p.signingOut = false }, s.b.SignOut)
		}))
		b.Children(func() {
			textXS.on(ui.Text(label))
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
	ui.Row().Key(key).Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.Align(mygostyle.Start), mygostyle.BorderColor(s.tokenOf(&k.Border)), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text(term)).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
		v := textSM.on(ui.Text(value)).Style(mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.9)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
		switch style {
		case "tnum":
			v.Style(mygostyle.FontFeatures("tnum"))
		case "mono":
			textXS.on(v).Style(mygostyle.Font(fontMono)).Style(mygostyle.MaxWidth(mygostyle.Percent(55)))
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

// aboutNotes is what About is made from: the running version's notes, and
// whether they are shown in place of the tab.
type aboutNotes struct {
	notes *whatsnew.Notes
	shown bool
}

// aboutTab shows version, project links, license and the manual
// self-update control.
func (s *Shell) aboutTab(p *prefs) {
	k := &s.k
	version := s.text(func() string {
		v, _, _ := load(s, "version", func(b Backend) (string, error) { return b.GetVersion(), nil })
		return theme.OrDefault(v, "—")
	})
	managed := s.when(func() bool {
		m, _, _ := load(s, "managed-install", func(b Backend) (bool, error) { return b.IsManagedInstall(), nil })
		return m
	})
	// What's New on-demand entry (aria.fm-7lx1): notes for the running
	// version, shown inline regardless of the auto-show toggle or prior
	// dismissal. None authored (dev builds) means no entry point.
	ui.DynamicOn(bind(s, func() aboutNotes {
		notes, _, _ := load(s, "whats-new", func(b Backend) (*whatsnew.Notes, error) { return b.GetWhatsNew(), nil })
		return aboutNotes{notes: notes, shown: p.showNotes && notes != nil}
	}), func(an aboutNotes) {
		notes := an.notes
		if an.shown {
			ui.Column().Style(mygostyle.Gap(16)).Children(func() {
				b := ui.ButtonBase().Key("notes-back").Style(mygostyle.AlignSelf(mygostyle.Start)).Label("Back")
				b.Style(s.inkHover(s.tokenAlpha(&k.MutedForeground, 0.8), s.tokenOf(&k.Foreground)))
				b.OnClick(s.act(func() {
					p.showNotes = false
				}))
				b.Children(func() {
					textXS.on(ui.Text("← Back"))
				})
				s.whatsNewContent(notes)
			})
			return
		}

		ui.Column().Style(mygostyle.Gap(20)).Children(func() {
			ui.Column().Children(func() {
				textXL.on(ui.Text("aria.fm")).Style(mygostyle.FontWeight(300), mygostyle.TextColor(s.tokenOf(&k.Foreground)))
				textXS.on(ui.Text(version).Style(mygostyle.Margin(2, 0, 0, 0))).Style(mygostyle.Font(fontMono)).
					Style(mygostyle.FontFeatures("tnum"), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.7)))
				if notes != nil {
					// mt-1.5 on a button left inline: its text-xs line sits on
					// the baseline of the body's line around it, which shows 3
					// under it (the 5 above are inside the margin).
					above, below := textBase.holding(textXS)
					b := ui.ButtonBase().Key("show-notes").Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Margin(max(6, above), 0, below, 0)).
						Label("What's new in " + notes.Version)
					b.Style(mygostyle.Hover(mygostyle.Underline(true)))
					b.OnClick(s.act(func() {
						p.showNotes = true
					}))
					b.Children(func() {
						textXS.on(ui.Text("What's new in " + notes.Version)).Style(mygostyle.TextColor(s.tokenOf(&k.Primary)))
					})
				}
			})
			textSM.on(ui.Text("A native Spotify desktop client, built on librespot. MIT licensed.")).Style(mygostyle.LineHeight(1.625), mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.85)))

			ui.Show(managed, func() {
				textXS.on(ui.Text("Updates are managed by your package manager.")).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
			}, func() {
				s.updateControls(p)
			})

			ui.Column().Children(func() {
				s.definitionLink("repository", "Repository", "gitlab.com/cmdly/aria.fm", prefsRepoURL)
				s.definitionRow("license", "License", "MIT", "")
				s.noticesRow()
				s.definitionLink("privacy", "Privacy", "aria.fm/privacy", prefsPrivacyURL)
				s.reportProblemRow()
			})
		})
	})
}

// reportProblemRow is About's way to the bug report (aria.fm-gxdu.5), set
// out as the rows above it are.
func (s *Shell) reportProblemRow() {
	k := &s.k
	ui.Row().Key("report").Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.BorderColor(s.tokenOf(&k.Border)), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text("Something wrong?")).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
		b := ui.ButtonBase().Key("report-problem").Label("Report a problem")
		b.Style(mygostyle.Hover(mygostyle.Underline(true)))
		b.OnClick(s.act(func() {
			s.openReport("")
		}))
		b.Children(func() {
			textSM.on(ui.Text("Report a problem")).Style(mygostyle.TextColor(s.tokenOf(&k.Primary)))
		})
	})
}

func (s *Shell) definitionLink(key, term, label, url string) {
	k := &s.k
	ui.Row().Key(key).Style(mygostyle.Padding(8, 0, 8, 0), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(16), mygostyle.BorderColor(s.tokenOf(&k.Border)), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text(term)).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
		textSM.on(ui.Link(label, url)).Style(mygostyle.TextColor(s.tokenOf(&k.Primary)))
	})
}

// updateControls is About's check-and-apply: the check, what it found, and
// the three ways a found update ends.
func (s *Shell) updateControls(p *prefs) {
	k := &s.k
	upToDate := s.when(func() bool {
		return p.info != nil && !p.info.Available && !p.applied && p.info.Status != updater.StatusNoAsset
	})
	noAsset := s.when(func() bool {
		return p.info != nil && !p.info.Available && !p.applied && p.info.Status == updater.StatusNoAsset
	})
	available := s.when(func() bool { return p.info != nil && p.info.Available && !p.applied })
	infoVersion := func() string {
		if p.info == nil {
			return ""
		}
		return p.info.Version
	}
	ui.Column().Style(mygostyle.Gap(8)).Children(func() {
		ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
			label := s.text(func() string {
				if p.checking {
					return "Checking…"
				}
				return "Check for updates"
			})
			disabled := s.when(func() bool { return p.checking || p.applying })
			b := ui.ButtonBase().Key("check-update").Style(mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(rounded)).Label(label)
			s.outlineButton(b, disabled, 0.4)
			b.OnClick(s.act(func() {
				if !disabled() {
					s.checkForUpdate(p)
				}
			}))
			b.Children(func() {
				textXS.on(ui.Text(label))
			})
			ui.Show(upToDate, func() {
				textXS.on(ui.Text("You're up to date.")).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)))
			})
		})

		ui.Show(noAsset, func() {
			ui.Column().Style(mygostyle.Gap(4)).Children(func() {
				textXS.on(ui.Text(s.text(func() string { return infoVersion() + " is available, but this install can't update itself." }))).Style(mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.9)))
				textXS.on(ui.Link("Download it from the releases page", prefsRepoURL+"/-/releases")).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.8)), mygostyle.Underline(true))
			})
		})

		ui.Show(available, func() {
			ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				textXS.on(ui.Text(s.text(func() string { return infoVersion() + " available" }))).Style(mygostyle.TextColor(s.tokenAlpha(&k.Foreground, 0.9)))
				// The pill's words say whether the download is under way.
				ui.DynamicOn(bind(s, func() bool { return p.applying }), func(applying bool) {
					label := "Download & install"
					if applying {
						label = "Downloading…"
					}
					b := s.primaryButton("apply-update", label, textXS, roundFull, func() bool { return applying })
					b.OnClick(s.act(func() {
						if !p.applying {
							s.applyUpdate(p)
						}
					}))
				})
			})
		})

		ui.Show(s.when(func() bool { return p.applied }), func() {
			ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				textXS.on(ui.Text(s.text(func() string { return appliedUpdateCopy(p.info, s.relaunch != nil) }))).Style(mygostyle.TextColor(s.tokenOf(&k.Success)))
				// On macOS the bundle was replaced under the running
				// process, so only a restart applies the update
				// (aria.fm-qcdr).
				ui.Show(s.when(func() bool { return (p.info == nil || p.info.Method != "installer") && s.relaunch != nil }), func() {
					b := ui.ButtonBase().Key("restart-now").Style(mygostyle.Padding(4, 12, 4, 12), mygostyle.Radius(rounded)).Label("Restart now")
					b.Style(s.themed(func() mygostyle.Attr {
						return mygostyle.Of(mygostyle.Background(k.Primary), mygostyle.TextColor(k.PrimaryFg),
							mygostyle.Hover(mygostyle.Background(theme.WithAlpha(k.Primary, 0.9))))
					}))
					b.OnClick(func() {
						s.relaunch()
					})
					b.Children(func() {
						textXS.on(ui.Text("Restart now"))
					})
				})
			})
		})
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

// playbackLoads is what the Playback tab waits on: the EQ's presets and
// band frequencies, which come from Go.
type playbackLoads struct{ presets, bands bool }

// playbackTab hosts the playback and audio-pipeline knobs, including the
// 10-band parametric EQ (aria.fm-q47y), whose presets and band frequencies
// come from the Go backend. Slider drags persist on a trailing-edge
// debounce: SetEQ writes settings.json on every call.
func (s *Shell) playbackTab(p *prefs) {
	loadPresets := func() ([]eq.Preset, bool) {
		v, done, _ := load(s, "eq-presets", func(b Backend) ([]eq.Preset, error) { return b.GetEQPresets(), nil })
		return v, done
	}
	loadBands := func() ([]float64, bool) {
		v, done, _ := load(s, "eq-bands", func(b Backend) ([]float64, error) { return b.GetEQBands(), nil })
		return v, done
	}
	// "" (follow the account) reads as on, which is what almost every
	// account does; the toggle says what will happen, not what is stored.
	autoplay := func() bool { return p.settings.Playback.Autoplay != "off" }
	// Absent reads as off, the stored default. On maps to "auto" (album
	// gain in an album, track gain otherwise), as the service's own clients
	// do; the album/track split is deliberately not exposed.
	normalization := s.when(func() bool { return theme.OrDefault(p.settings.Playback.Normalisation, "off") != "off" })
	enabled := s.when(func() bool { return p.settings.Audio.EQ.Enabled })

	ui.Column().Style(mygostyle.Gap(16)).Children(func() {
		s.soloistRow()
		s.prefsRow("autoplay", "Autoplay similar songs",
			"When an album, playlist or queue runs out, playback goes on with songs like them.",
			func() {
				s.toggleSwitch("autoplay-toggle", autoplay, "Autoplay similar songs", func() {
					if !p.loaded {
						return
					}
					previous := p.settings.Playback.Autoplay
					next := "on"
					if autoplay() {
						next = "off"
					}
					p.settings.Playback.Autoplay = next
					s.prefsSave("SetAutoplay", "Couldn't save setting",
						func() { p.settings.Playback.Autoplay = previous },
						func() error { return s.b.SetAutoplay(next) })
				})
			})

		s.prefsRule("autoplay-rule")

		s.prefsRow("normalisation", "Volume normalization",
			"Evens out the loudness of different songs.",
			func() {
				s.toggleSwitch("normalisation-toggle", normalization, "Volume normalization", func() {
					if !p.loaded {
						return
					}
					previous := p.settings.Playback.Normalisation
					next := "auto"
					if normalization() {
						next = "off"
					}
					p.settings.Playback.Normalisation = next
					s.prefsSave("SetNormalisation", "Couldn't save setting",
						func() { p.settings.Playback.Normalisation = previous },
						func() error { return s.b.SetNormalisation(next) })
				})
			})

		// The level is where normalization aims, so without normalization
		// it is dimmed and takes no press (aria.fm-0hrx.17).
		ui.Column().Key("volume-level-dim").Style(mygostyle.Opacity(func() float32 { return dim(!normalization(), 0.5) })).Children(func() {
			s.prefsRow("volume-level", "Volume level",
				"Loud for a noisy room, Quiet for a still one. Normal is what most music is mastered for.",
				func() { s.volumeLevels(p, normalization) })
		})

		unshaped := s.when(func() bool {
			st := soloistSetup(s).st
			return st.Stage == app.SoloistReady && !st.Shaped
		})
		ui.Show(unshaped, func() {
			textXS.on(ui.Text("Mono audio and the equalizer don't work with Soloist on this computer.")).Key("soloist-unshaped").
				Style(mygostyle.TextColor(s.tokenAlpha(&s.k.MutedForeground, 0.9)))
		})

		// macOS asks before one app may have another's audio, and this is
		// the only place a no would show (aria.fm-hlxw.9).
		ui.Show(s.when(func() bool { return soloistSetup(s).st.Blocked }), func() {
			ui.Column().Key("soloist-blocked").Style(mygostyle.Gap(8)).Children(func() {
				textXS.on(ui.Text("macOS isn't letting aria.fm shape Soloist's sound, so mono audio and the equalizer do nothing. To allow it, turn on aria.fm under System Audio Recording Only.")).
					Style(mygostyle.LineHeight(1.5), mygostyle.TextColor(s.tokenAlpha(&s.k.MutedForeground, 0.9)))
				s.prefsButton("soloist-blocked-open", "external-link", "Open System Settings", func() bool { return false }).
					Style(mygostyle.AlignSelf(mygostyle.Start)).OnClick(s.act(func() { openLink(audioCaptureSettings) }))
			})
		})

		s.prefsRow("mono", "Mono audio", "Plays the same sound in both ears.", func() {
			s.toggleSwitch("mono-toggle", func() bool { return p.settings.Audio.Mono }, "Mono audio", func() {
				if !p.loaded {
					return
				}
				mono := p.settings.Audio.Mono
				p.settings.Audio.Mono = !mono
				s.prefsSave("SetMonoAudio", "Couldn't save setting",
					func() { p.settings.Audio.Mono = mono },
					func() error { return s.b.SetMonoAudio(!mono) })
			})
		})

		s.prefsRule("normalisation-rule")

		s.prefsRow("equalizer", "Equalizer",
			eqPresetCount+" presets, or your own curve saved by name.", func() {
				s.toggleSwitch("eq-toggle", enabled, "Equalizer", func() {
					if p.loaded {
						s.commitEQ(p, !p.settings.Audio.EQ.Enabled, p.settings.Audio.EQ.Preset, p.gains)
					}
				})
			})

		ui.Show(enabled, func() {
			// The presets and the bands are asked for as the tab is made;
			// what shows them is made again once they land.
			ui.DynamicOn(bind(s, func() playbackLoads {
				_, pd := loadPresets()
				_, bd := loadBands()
				return playbackLoads{pd, bd}
			}), func(playbackLoads) {
				presets, _ := loadPresets()
				bands, _ := loadBands()
				ui.Row().Style(mygostyle.Gap(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
					textSM.on(ui.Text("Preset")).Style(mygostyle.TextColor(s.tokenAlpha(&s.k.Foreground, 0.9)))
					ui.Row().Key("preset-controls").Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
						s.curveControl(p)
						s.presetSelect(p, presets)
					})
				})
				s.curveNameRow(p)
				s.eqStrip(p, bands)
			})
		})

		s.prefsRule("equalizer-rule")

		// Stored as "off" so a file from before the switch plays everything
		// (aria.fm-0hrx.14). The rows on screen follow at once.
		allow := func() bool { return !p.settings.Playback.ExplicitOff }
		s.prefsRow("explicit", "Allow explicit content",
			"Off skips songs marked explicit, and says so when it does.",
			func() {
				s.toggleSwitch("explicit-toggle", allow, "Allow explicit content", func() {
					if !p.loaded {
						return
					}
					next := !allow()
					p.settings.Playback.ExplicitOff = !next
					s.setExplicitOff(!next)
					s.prefsSave("SetAllowExplicit", "Couldn't save setting",
						func() {
							p.settings.Playback.ExplicitOff = next
							s.setExplicitOff(next)
						},
						func() error { return s.b.SetAllowExplicit(next) })
				})
			})

		// Last, so the rows above stand where they stood before it
		// (aria.fm-0hrx.12).
		s.prefsRule("crossfade-rule")
		s.crossfadeRows(p)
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
				l := text10.on(ui.Text(mark).Key(mark)).Style(mygostyle.Font(fontMono)).
					Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.7)))
				switch i {
				case 0:
					l.Style(mygostyle.Margin(-6, 0, 0, 0))
				case 2:
					l.Style(mygostyle.Margin(0, 0, -6, 0))
				}
			}
		})
		// One fader per gain: the count changes only with a settings file
		// that holds another, so the faders are made again then.
		ui.DynamicOn(bind(s, func() int { return len(p.gains) }), func(n int) {
			for i := range n {
				label := bandLabel(bandAt(bands, i))
				ui.Column().Key(i).Style(mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
					s.eqFader(p, i, label)
					text10.on(ui.Text(label)).Style(mygostyle.Font(fontMono)).Style(mygostyle.TextColor(s.tokenAlpha(&k.MutedForeground, 0.7)))
				})
			}
		})
	})
}

// eqFader is one band's fader. Its signal follows p.gains[i], which a
// preset, a revert or a new settings copy replaces whole, and what the
// listener moves it to is written back and saved as the custom curve.
func (s *Shell) eqFader(p *prefs, i int, label string) {
	k := &s.k
	gain := func() float64 { return bandAt(p.gains, i) }
	value := ui.NewSignal(gain())
	ui.Watch(bind(s, gain), func(v, _ float64) { value.Set(v) })
	set := func(v float64) {
		if i >= len(p.gains) || p.gains[i] == v {
			return
		}
		p.gains[i] = v
		s.commitEQ(p, p.settings.Audio.EQ.Enabled, "custom", p.gains)
	}
	ui.Watch(value.Get, func(v, _ float64) {
		if i < len(p.gains) && p.gains[i] != v {
			s.act(func() { set(v) })()
		}
	})
	// cursor: pointer, as .eq-fader gives it.
	sl := ui.SliderBase(value, -12, 12, ui.SliderOptions{Step: 0.5, Orientation: ui.Vertical}).Key("band-"+itoa(i)).Style(mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Width(24), mygostyle.Height(120), mygostyle.Padding(6, 0, 6, 0)).Label(label + " Hz gain").
		Tooltip(func() string { return eqTooltip(label, value.Get()) })
	// The gain and the colors are read as it paints, and it is painted
	// again on every revision.
	sl.Draw(func(pt *ui.Painter, r ui.Rect) {
		// Map dB (-12…+12) to a fraction of the track from the 0 dB midpoint.
		off := float32(gain() / 24)
		from, to := 0.5+min(0, off), 0.5+max(0, off)
		x := r.X + r.W/2
		y0, h := r.Y+6, r.H-12
		pt.Fill(ui.Rect{X: x - 2, Y: y0, W: 4, H: h}, k.Secondary, 2)
		pt.Fill(ui.Rect{X: x - 2, Y: y0 + h*(1-to), W: 4, H: h * (to - from)}, k.Primary, 2)
		pt.Fill(ui.Rect{X: x - 6, Y: y0 + h*(1-to-from) + h/2 - 6, W: 12, H: 12}, k.Foreground, 6)
	})
	s.repaintOn(sl)
	onModifiedArrow(sl, func(d float64) {
		s.act(func() { set(stepSlider(gain(), d, 0.5, -12, 12)) })()
	})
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
func (s *Shell) volumeLevels(p *prefs, live func() bool) {
	k := &s.k
	current := func() string { return volumeLevel(p.settings.Playback.VolumeLevel) }
	ui.Row().Style(mygostyle.NoShrink(true), s.segmentTrack()).Children(func() {
		for _, m := range []struct{ level, label string }{
			{"loud", "Loud"}, {"normal", "Normal"}, {"quiet", "Quiet"},
		} {
			b := ui.ButtonBase().Key("level-"+m.level).Style(mygostyle.Padding(4, 10, 4, 10), mygostyle.Radius(roundMD)).
				Label(m.label).Disabled(bind(s, func() bool { return !live() })).DimDisabled(false)
			// segmentStyle's look, except that an option that takes no
			// press does not brighten under the pointer.
			b.Style(s.themed(func() mygostyle.Attr {
				if current() == m.level {
					return mygostyle.Of(mygostyle.Background(k.Secondary), mygostyle.TextColor(k.Foreground))
				}
				return mygostyle.Of(mygostyle.TextColor(k.MutedForeground), mygostyle.Hover(mygostyle.TextColor(k.Foreground)),
					mygostyle.Disabled(mygostyle.TextColor(k.MutedForeground)))
			}))
			b.OnClick(s.act(func() {
				if !live() || !p.loaded || current() == m.level {
					return
				}
				next, previous := m.level, p.settings.Playback.VolumeLevel
				p.settings.Playback.VolumeLevel = next
				s.prefsSave("SetVolumeLevel", "Couldn't save setting",
					func() { p.settings.Playback.VolumeLevel = previous },
					func() error { return s.b.SetVolumeLevel(next) })
			}))
			b.Children(func() {
				textXS.on(ui.Text(m.label)).Style(mygostyle.NoWrap(true))
			})
		}
	})
}

// eqDebounce is the trailing edge's wait after the last EQ change.
const eqDebounce = 250 * time.Millisecond

// commitEQ shows the change at once and arms the debounce: a timer runs
// flushEQ once the wait after this change is up.
func (s *Shell) commitEQ(p *prefs, enabled bool, preset string, gains []float64) {
	c := ui.Current()
	if !p.loaded {
		return
	}
	p.settings.Audio.EQ.Enabled = enabled
	p.settings.Audio.EQ.Preset = preset
	p.settings.Audio.EQ.Gains = append([]float64(nil), gains...)
	p.eqDue = c.Now().Add(eqDebounce)
	c.After(eqDebounce, s.act(func() { s.flushEQ(p) }))
}

// flushEQ is the trailing edge of the debounce: the timer of the last
// change writes it, whichever tab is shown and whether or not the modal is
// open. A timer of an earlier change, overtaken by a later one, finds the
// wait not yet up and leaves it to that one's.
func (s *Shell) flushEQ(p *prefs) {
	if p.eqDue.IsZero() || p.eqDue.After(ui.Current().Now()) {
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
	value := func() string { return p.settings.Audio.EQ.Preset }
	// The presets, then the curves the listener kept by name
	// (aria.fm-0hrx.19, overlay_preferences_eq.go).
	options := bind(s, func() []string {
		options, _ := eqChoices(value(), presets, p.settings.Audio.EQCurves)
		return options
	})
	presetLabel := func(name string) string { return eqChoiceLabel(p.settings.Audio.EQCurves, name) }
	open := fieldSignal(s, &p.presetOpen)

	ui.Box().Style(mygostyle.NoShrink(true)).Children(func() {
		b := ui.ButtonBase().Key("preset").Style(mygostyle.MinWidth(136), mygostyle.Padding(6, 10, 6, 10), mygostyle.Radius(rounded), mygostyle.Background(s.tokenOf(&k.Card)), mygostyle.BorderWidth(1), mygostyle.Cursor(mygostyle.CursorPointer)).Label("EQ preset")
		b.Style(s.themed(func() mygostyle.Attr {
			return mygostyle.Of(mygostyle.BorderColor(k.Border), mygostyle.Hover(mygostyle.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))))
		}))
		b.OnClick(s.act(func() {
			p.presetOpen = !p.presetOpen
		}))
		b.Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				textXS.on(ui.Text(s.text(func() string { return presetLabel(value()) }))).Style(mygostyle.TextColor(s.tokenOf(&k.Foreground)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				ui.Icon(icon("chevron-down")).Style(mygostyle.FontSize(12), mygostyle.NoShrink(true), mygostyle.Opacity(0.6), mygostyle.TextColor(s.tokenOf(&k.Foreground)),
					mygostyle.Rotate(bind(s, func() float32 { return at(p.presetOpen, 180, 0) })))
			})
		})
		// A press outside closes it, as the 0.8.x app's pointerdown handler
		// did; a press on the trigger toggles it, and one on the list
		// chooses a preset. The presets and an optional "Custom" row fit
		// the modal; the listener's own curves can outgrow it, so the list
		// is as tall as ten rows at most and scrolls past that
		// (aria.fm-0hrx.19). It hangs under the trigger's right edge.
		ui.PopoverBase(b, open, func(panel ui.Element) {
			s.body(ui.ScrollView()).Key("preset-list").
				Style(mygostyle.MinWidth(136), mygostyle.MaxWidth(240), mygostyle.MaxHeight(presetListMax), mygostyle.Padding(6), mygostyle.Radius(roundMD), mygostyle.Background(s.tokenOf(&k.Card)), mygostyle.BorderWidth(1), mygostyle.BorderColor(s.tokenOf(&k.Border)), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.25)})).Children(func() {
				ui.For(options, func(name string) string { return name }, func(name string) {
					selected := s.when(func() bool { return name == value() })
					row := ui.ButtonBase().Key("preset-"+name).Style(mygostyle.Padding(6, 10, 6, 10), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(s.text(func() string { return presetLabel(name) }))
					row.Style(s.themed(func() mygostyle.Attr {
						if selected() {
							// Selected uses a tinted wash, like the rest of
							// the app, not a solid fill.
							return mygostyle.Of(mygostyle.Background(theme.WithAlpha(k.Primary, 0.15)), mygostyle.TextColor(k.Primary))
						}
						return mygostyle.Of(mygostyle.TextColor(k.Foreground), mygostyle.Hover(mygostyle.Background(theme.WithAlpha(k.Foreground, 0.05))))
					}))
					row.OnClick(s.act(func() {
						s.applyPreset(p, presets, name)
						p.presetOpen = false
					}))
					row.Children(func() {
						ui.Row().Style(mygostyle.Grow(1), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
							textXS.on(ui.Text(s.text(func() string { return presetLabel(name) }))).Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
							ui.Show(selected, func() {
								ui.Icon(icon("check")).Style(mygostyle.FontSize(12), mygostyle.NoShrink(true))
							})
						})
					})
				})
			})
		}, ui.Placement{Side: ui.SideBottom, Align: mygostyle.End, Offset: 4})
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
// disabled is read in bindings; the caller's OnClick checks it again.
func (s *Shell) primaryButton(key, label string, size textSize, radius float32, disabled func() bool) ui.Element {
	k := &s.k
	off := s.when(disabled)
	b := ui.ButtonBase().Key(key).Style(mygostyle.Padding(6, 16, 6, 16), mygostyle.Radius(radius)).Label(label).
		Disabled(off).DimDisabled(false)
	b.Style(s.themed(func() mygostyle.Attr {
		look := mygostyle.Of(mygostyle.Background(k.Primary), mygostyle.TextColor(k.PrimaryFg),
			mygostyle.Hover(mygostyle.Background(theme.WithAlpha(k.Primary, 0.9))),
			mygostyle.Disabled(mygostyle.Background(k.Primary)))
		if off() {
			return mygostyle.Of(look, mygostyle.Cursor(mygostyle.CursorNotAllowed))
		}
		return look
	}), ui.LiveOpacity(func() float32 { return dim(off(), 0.3) })).Children(func() {
		size.on(ui.Text(label))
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

// audioCaptureSettings opens the list macOS keeps of who may have other
// apps' audio.
const audioCaptureSettings = "x-apple.systempreferences:com.apple.preference.security?Privacy_AudioCapture"
