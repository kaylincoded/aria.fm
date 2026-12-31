package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
	"aria.fm/internal/updater"
)

func init() { registerOverlay("preferences", (*Shell).preferences) }

// PreferencesModal.tsx: the in-app overlay that hosts the tabbed prefs UI.
// Opens on the General tab.
//
// Re-fetches settings on every open so external edits to the file show up.

// prefsTabs is the rail, in order: the id the pane keys off, its glyph and
// its label, which is also the header's title.
var prefsTabs = []struct{ id, glyph, label string }{
	{"general", "sliders", "General"},
	{"appearance", "palette", "Appearance"},
	{"library", "library", "Library"},
	{"playback", "music", "Playback"},
	{"history", "database", "History"},
	{"connections", "radio", "Connections"},
	{"account", "user", "Account"},
	{"cache", "hard-drive", "Cache"},
	{"about", "info", "About"},
}

const (
	prefsRepoURL    = "https://gitlab.com/cmdly/aria.fm"
	prefsPrivacyURL = "https://aria.fm/privacy.html"
)

// prefs is everything the modal keeps while the app runs. The tab survives a
// close, as the 0.8.x app's did: its component stayed mounted and only its
// `open` prop moved.
type prefs struct {
	tab string
	// reach is how far each row shown reaches from the pane's left edge,
	// its control included, and overran the furthest of them, which the
	// pane scrolls sideways to (prefsPane).
	reach   map[string]float32
	overran float32
	// settings is the local copy every row edits optimistically, seeded
	// from the backend each time the modal opens.
	settings settings.Settings
	loaded   bool
	// mediaControls is that this platform has a bridge to the system's
	// media controls for General's switch to turn (aria.fm-0hrx.22).
	mediaControls bool

	// Cache: the slider is in GiB integers, where 0 is Unlimited; values
	// are persisted in bytes.
	draftGiB        float64
	confirmingClear bool
	busy            bool

	// History: the question before a delete, and that an export or a
	// delete is under way.
	confirmingDelete bool
	historyBusy      bool
	// deleteRange is that the question is of a range of dates, and
	// deleteFrom and deleteTo noon of its first and last days, zero until
	// chosen (aria.fm-wl67.24).
	deleteRange          bool
	deleteFrom, deleteTo time.Time

	// Playback: the EQ's presets and band frequencies come from Go, and a
	// slider drag persists on a trailing-edge debounce, since SetEQ writes
	// settings.json on every call.
	eqDue time.Time
	// eqSaves counts the EQ's saves, so a failure reverts only the newest.
	eqSaves int
	// railShown is the tab the strip below sm last brought into view.
	railShown string
	// gains is the strip's live value while a drag is in flight; the
	// sliders write into it in place.
	gains []float64

	// channel is the update channel as the control shows it, seeded from
	// the backend and edited optimistically like settings.
	channel string

	// About.
	checking, applying, applied bool
	info                        *updater.UpdateInfo
	showNotes                   bool

	// Account.
	signingOut bool

	// presetOpen is PresetSelect's listbox.
	presetOpen bool
	// curveNaming is that the name of a curve to keep is being asked for,
	// and curveName what has been typed (aria.fm-0hrx.19).
	curveNaming bool
	curveName   string

	// copiedUntil is UpdateChannelRow's `copied`: while it is ahead, the
	// switch command's Copy button reads "Copied".
	copiedUntil time.Time
}

func (s *Shell) prefs() *prefs {
	return featureState(s, "preferences", func() *prefs { return &prefs{tab: "general"} })
}

// The helpers every overlay in this group dresses its parts with
// (aria.fm-gt8g). The theme's tokens move while a theme fades in, so a
// color is a binding, never a value read as the view is made.

// inkHover is a control's ink at rest and under the pointer, given on the
// control itself so the text and the glyphs inside inherit it. A disabled
// control keeps its rest ink, as the 0.8.x app's `hover:` under
// `disabled:` did.
func (s *Shell) inkHover(rest, hover func() style.Color) style.Attr {
	return s.themed(func() style.Attr {
		return style.Of(style.TextColor(rest()), style.Hover(style.TextColor(hover())), style.Disabled(style.TextColor(rest())))
	})
}

// fieldSignal is a signal for an editing control or a dialog, kept in step
// with the Shell field it stands for: a write to the field (a handler, a
// draft read in the background, a session ending) shows in the control, and
// the control's edits, Escape or a click outside a dialog included, are
// written back through a revision, so every reader of the field keeps
// working (aria.fm-gt8g).
func fieldSignal[T comparable](s *Shell, field *T) *ui.Signal[T] {
	sig := ui.NewSignal(*field)
	ui.Watch(bind(s, func() T { return *field }), func(v, _ T) { sig.Set(v) })
	ui.Watch(sig.Get, func(v, _ T) {
		if *field != v {
			*field = v
			s.touch()
		}
	})
	return sig
}

// preferences draws the modal, and owns the chord that opens it. It is made
// once with the shell; the modal shows while s.preferencesOpen holds.
func (s *Shell) preferences() {
	c := ui.Current()
	k := &s.k
	p := s.prefs()
	// Cmd/Ctrl+, opens Preferences — Spotify/macOS standard. It toggles,
	// as the 0.8.x app's did.
	ui.Shortcut(ui.Cmd, ui.KeyComma, s.act(func() {
		s.preferencesOpen = !s.preferencesOpen
	}))
	// However it was opened, the modal re-reads what it shows; however it
	// was closed, the EQ's debounced save ends its wait: the save belongs
	// to the change, not to the tab it was made on (aria.fm-i24e.19.42).
	ui.Watch(s.when(func() bool { return s.preferencesOpen }), func(open, was bool) {
		switch {
		case open && !was:
			s.openPreferences(p)
			s.touch()
		case !open && was:
			s.saveEQ(p)
		}
	})
	// The local copy is seeded once its fetches land (settleSettings).
	ui.Watch(s.when(func() bool { return s.preferencesOpen && !p.loaded && s.settingsReady() }), func(ready, _ bool) {
		if ready {
			s.settleSettings(p)
			s.touch()
		}
	})

	ui.Show(s.when(func() bool { return s.preferencesOpen }), func() {
		ui.Overlay(func() {
			s.opened(underToasts)
			// Modal: Tab goes round the dialog, the page behind is inert to
			// the pointer and assistive technology, and the focus goes back
			// where it was as it closes (aria.fm-qt5w).
			modal := ui.Box().Key("prefs-modal").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Modal()
			s.modalKeys(modal)
			modal.Children(func() {
				// The scrim is its own element under the dialog rather than its
				// parent: a background paints over its children here. It blurs the
				// app behind it as the command palette's does, backdrop-blur-sm's
				// 8px (backdropblur.go); PreferencesModal.tsx had the tint alone
				// (aria.fm-owz3).
				scrim := ui.ButtonBase().Key("prefs-scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).
					Label("Close preferences").TabStop(false) // the pointer's; Escape is the keyboard's
				backdropBlur(scrim, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
				scrim.OnClick(s.act(s.closePreferences))
				scrim.OverlayShortcut(0, ui.KeyEscape, s.act(func() {
					// Escape closes the preset listbox before the modal, as the
					// 0.8.x app captured it there.
					if p.presetOpen {
						p.presetOpen = false
					} else {
						s.closePreferences()
					}
				}))
				// PassThrough so a press beside the dialog reaches the scrim under
				// it, which closes.
				s.body(ui.Row()).Key("prefs-center").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
					// Below sm the rail becomes a strip across the top, leaving the
					// content full width on a phone (aria.fm-b0a4). Crossing sm
					// makes the dialog anew; a resize within it only resizes.
					ui.DynamicOn(bind(s, func() bool { return s.winW >= bpSM }), func(sm bool) {
						stack := ui.Column
						if sm {
							stack = ui.Row
						}
						keepsPresses(stack().Key("prefs")).Label("Preferences").Style(
							style.Width(bind(s, func() float32 { return min(720, s.winW*0.9) })),
							style.Height(func() float32 { return min(520, c.Size().Get().Height*0.9) }),
							style.Align(style.Stretch), style.Radius(rounded),
							style.Background(s.color(func() style.Color { return k.Card })),
							style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
							style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}),
							style.Overflow(style.Clip)).Children(func() {
							s.prefsRail(p, sm)
							// MinHeight(0) as well as MinWidth(0): below sm the dialog
							// is a COLUMN, and without it a tall tab (Playback's EQ)
							// overflows and the settings-path footer gets cut off
							// (aria.fm-34hv).
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).Children(func() {
								if sm {
									s.prefsHeader(p)
								}
								s.prefsPane(p, sm, func() {
									// A tab is made anew each time it is chosen, and
									// what it kept to itself goes with the last one,
									// as each pane unmounted in the 0.8.x app
									// (forgetTabState).
									ui.DynamicOn(bind(s, func() string { return p.tab }), func(tab string) {
										p.forgetTabState()
										switch tab {
										case "general":
											s.generalTab(p)
										case "appearance":
											s.appearanceTab(p)
										case "library":
											s.libraryPrefsTab(p)
										case "playback":
											s.playbackTab(p)
										case "connections":
											s.connectionsTab(p)
										case "history":
											s.historyTab(p)
										case "account":
											s.accountTab(p)
										case "cache":
											s.cacheTab(p)
										case "about":
											s.aboutTab(p)
										}
									})
								})
								path := s.text(func() string {
									path, done, _ := load(s, "settings-path", func(b Backend) (string, error) {
										return b.SettingsPath(), nil
									})
									if !done {
										return ""
									}
									return path
								})
								ui.Show(func() bool { return path() != "" }, func() {
									ui.Row().Style(style.NoShrink(true), style.Padding(8, 20, 8, 20), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(1, 0, 0, 0)).Children(func() {
										text10.on(ui.Text(func() string { return strings.ToUpper(path()) })).Style(style.Font(fontMono)).Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.5) })), style.SingleLine(true), style.MinWidth(0))
									})
								})
							})
						})
					})
				})
			})
		})
	})
}

// openPreferences is the modal's open effect: every value it shows is
// re-fetched, so an external edit to settings.json appears here, and so
// does the theme the desktop wears now (aria.fm-i24e.19.33).
func (s *Shell) openPreferences(p *prefs) {
	// An EQ change still inside its debounce is written before the re-fetch
	// below can replace the copy it would be written from.
	s.saveEQ(p)
	p.forgetTabState()
	p.railShown = ""
	p.loaded = false
	p.channel = ""
	s.rereadOmarchy()
	for _, key := range []string{"settings", "cache-stats", "settings-path", "update-channel", "install-source"} {
		s.forget(key)
	}
}

// forgetTabState drops what a pane keeps to itself: in the 0.8.x app each
// pane unmounted when another was chosen and when the modal closed, and its
// state went with it. A Clear cache waiting on its confirmation, About's
// inline What's New and an open preset list do not outlive the visit they
// were made on (aria.fm-i24e.19.50).
func (p *prefs) forgetTabState() {
	p.confirmingClear, p.showNotes, p.presetOpen = false, false, false
	p.curveNaming, p.curveName = false, ""
	p.copiedUntil = time.Time{}
}

// settingsReady is that the fetches settleSettings seeds from have landed,
// asking for them until they have.
func (s *Shell) settingsReady() bool {
	_, done, _ := load(s, "settings", func(b Backend) (settings.Settings, error) {
		return b.GetSettings(), nil
	})
	_, bridgeDone, _ := load(s, "media-controls", func(b Backend) (bool, error) { return b.HasMediaControls(), nil })
	return done && bridgeDone
}

// settleSettings seeds the local copy once the fetch lands. Every row edits
// that copy and calls the backend; a failure puts the old value back.
func (s *Shell) settleSettings(p *prefs) {
	if p.loaded {
		return
	}
	cfg, done, _ := load(s, "settings", func(b Backend) (settings.Settings, error) {
		return b.GetSettings(), nil
	})
	bridge, bridgeDone, _ := load(s, "media-controls", func(b Backend) (bool, error) { return b.HasMediaControls(), nil })
	if !done || !bridgeDone {
		return
	}
	p.loaded = true
	p.mediaControls = bridge
	p.settings = cfg
	p.gains = eqGains(cfg.Audio.EQ.Gains)
	p.draftGiB = bytesToGiB(cfg.Cache.AudioLimitBytes)
}

// prefsSave is the shape every row in here has: the change shows at once,
// the backend hears about it beside the main thread, and a failure puts the
// old value back with a toast.
func (s *Shell) prefsSave(name, failMsg string, revert func(), call func() error) {
	epoch := s.epoch
	background(func() {
		if err := call(); err != nil {
			s.update(func() {
				// A failure answered after the session that made the
				// call has ended is nobody's: no toast over the sign-in
				// stage or the next account (aria.fm-i24e.33).
				if s.epoch != epoch {
					return
				}
				revert()
				s.toast(formatError(err, failMsg), toastError, "")
			})
		}
	})
}

// prefsRail is the tab rail: a column at sm and up, a strip across the top
// of the dialog below it.
func (s *Shell) prefsRail(p *prefs, sm bool) {
	k := &s.k
	// items-center is the strip's only: in the column, stretched tabs
	// share one icon axis and the active fill spans the row (aria.fm-p5no).
	stack := ui.Row
	if sm {
		stack = ui.Column
	}
	rail := stack().Key("rail").Style(style.NoShrink(true), style.Padding(0, 8, 0, 8),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.3) })),
		style.BorderColor(s.color(func() style.Color { return k.Border })))
	if sm {
		rail.Style(style.Width(176), style.Gap(2), style.Align(style.Stretch), style.Padding(12, 8, 12, 8), style.BorderWidth(0, 1, 0, 0))
	} else {
		rail.Style(style.Gap(4), style.Align(style.Center), style.Padding(8, 8, 8, 8), style.BorderWidth(0, 0, 1, 0))
	}
	tabs := func() {
		for _, t := range prefsTabs {
			active := s.when(func() bool { return p.tab == t.id })
			b := ui.ButtonBase().Key("tab-"+t.id).Style(style.Padding(6, 12, 6, 12), style.Radius(rounded)).
				Label(t.label).Tooltip(t.label)
			// The chosen tab is filled; the others brighten and take a
			// fainter fill under the pointer. The glyph and the label inherit
			// the ink.
			b.Style(s.themed(func() style.Attr {
				if p.tab == t.id {
					return style.Of(style.Background(k.Secondary), style.TextColor(k.Foreground))
				}
				return style.Of(style.TextColor(k.MutedForeground),
					style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.6)), style.TextColor(k.Foreground)))
			}))
			b.OnClick(s.act(func() {
				p.tab = t.id
			}))
			// The strip scrolls: the tab chosen, by a click or from
			// elsewhere (What's New opens About), is brought into view
			// once (aria.fm-i24e.33).
			if !sm {
				ui.Watch(active, func(on, _ bool) {
					if on && p.railShown != t.id {
						b.ScrollIntoView(ui.ScrollIntoViewOptions{})
						p.railShown = t.id
					}
				})
			}
			b.Children(func() {
				ui.Row().Style(style.Grow(1), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Icon(icon(t.glyph)).Style(style.FontSize(14))
					// Only the active tab is labeled below sm: five labels
					// don't fit across a phone, and the one label doubles
					// as the pane title.
					label := func() { textSM.on(ui.Text(t.label)) }
					if sm {
						label()
					} else {
						ui.Show(active, label)
					}
				})
			})
		}
	}
	rail.Children(func() {
		// The rail's own caption. A horizontal strip is self-evident and
		// the pane's name is already in the header beside it.
		if sm {
			ui.Row().Style(style.Padding(8, 12, 8, 12), style.Margin(0, 0, 4, 0), style.Gap(8), style.Align(style.Center),
				style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) }))).Children(func() {
				ui.Icon(icon("settings")).Style(style.FontSize(12))
				text10.on(ui.Text("PREFERENCES")).Style(style.Font(fontMono)).Style(style.LetterSpacing(1))
			})
			tabs()
			return
		}
		// Below sm the tabs scroll across, as the pane scrolls down: in a
		// narrow or zoomed window the TSX's `overflow-hidden` dialog cut
		// Account, Cache and About off with no way to reach them
		// (aria.fm-i24e.33, PARITY.md). The strip is the modal's top row,
		// so close lives here, outside the scroller; at sm+ the header
		// carries it.
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Gap(4), style.Align(style.Center)).Key("rail-tabs").Children(tabs)
		s.prefsClose("close-strip").OnClick(s.act(s.closePreferences))
	})
}

// prefsHeader is the pane's title row. The dialog draws it at sm and up
// only: below sm the active tab names itself in the strip, so this would
// repeat it and cost 44px of a phone's height.
func (s *Shell) prefsHeader(p *prefs) {
	k := &s.k
	ui.Row().Style(style.NoShrink(true), style.Padding(12, 20, 12, 20), style.Align(style.Center), style.Justify(style.SpaceBetween), style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		textSM.on(ui.Text(s.text(func() string { return prefsTabTitle(p.tab) }))).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
		s.prefsClose("close-header").OnClick(s.act(s.closePreferences))
	})
}

func prefsTabTitle(id string) string {
	for _, t := range prefsTabs {
		if t.id == id {
			return t.label
		}
	}
	return ""
}

func (s *Shell) prefsClose(key string) ui.Element {
	k := &s.k
	return s.glyphPad(key, "x", "Close preferences", 16, 4, s.tokenAlpha(&k.MutedForeground, 0.8))
}

// prefsPane is the tab's scroller: `flex-1 min-h-0 overflow-y-auto px-5
// py-4`. overflow-y: auto makes overflow-x auto as well, so the pane also
// scrolls sideways, as far as the control of a row that has run past its
// edge (prefsRow): in the minimum window zoomed in that is how the
// display-scale stepper's + is reached (aria.fm-i24e.23).
//
// MyGo's two-way scroller lays its children out as wide as they like, which
// would unwrap every sentence in the pane. So the tab is built in a column
// of the pane's own width, and what scrolls sideways is a strut beside it,
// as wide as the furthest control reaches, which each row reports as its
// control is laid out.
func (s *Shell) prefsPane(p *prefs, sm bool, tab func()) {
	const px = 20
	pane := ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.Grow(1), style.MinHeight(0), style.Padding(16, px, 16, px))
	// The gutter a tab's overflow brought is let go with the tab: another
	// tab is other content in a pane of the same size (aria.fm-gt8g).
	gutter := s.gutterWhileOverflowing("prefs-pane", pane, bind(s, func() any { return p.tab }))
	pane.Style(style.PaddingEnd(func() float32 { return px + gutter() }))
	// The pane's content width: as laid out, or before it is what the
	// dialog's classes come to (max-w-[90vw] less its border, and from sm
	// the w-44 rail).
	size := pane.Size()
	room := bind(s, func() float32 {
		if r := size.Get().Width - 2*px - gutter(); r > 0 {
			return r
		}
		r := min(720, s.winW*0.9) - 2
		if sm {
			r -= 176
		}
		return r - 2*px
	})
	pane.Children(func() {
		ui.Column().Key("tab").Style(style.Width(room)).Children(tab)
		// What overflows a scroller's content box has none of its padding
		// after it: at the end of the scroll the furthest control is flush
		// with the pane's edge, and one that ends inside the right padding
		// scrolls nothing (Chromium, run headless on this markup).
		ui.Show(s.when(func() bool { return p.overran > room()+px+0.5 }), func() {
			ui.Box().Key("overrun").Style(style.Width(bind(s, func() float32 { return p.overran - px })), style.Height(0))
		})
	})
}

// prefsRow is the shape of a preference: its name and a sentence under it
// on the left, its control on the right.
//
// The label is a flex item with min-width: auto, never narrower than its
// longest word: a row short of room (the minimum window, zoomed in) keeps
// its words whole and lets the control run past the pane's edge, where a
// label squeezed to nothing set one letter a line (aria.fm-i24e.19.50).
func (s *Shell) prefsRow(key, title, desc string, control func()) {
	k := &s.k
	floor := prefsLabelFloor(title, desc)
	row := ui.Row().Key(key).Style(style.Gap(16), style.Align(style.Start), style.Justify(style.SpaceBetween))
	var ctl ui.Element
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(floor)).Children(func() {
			textSM.on(ui.Text(title)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			textXS.on(ui.Text(desc)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
		})
		ctl = ui.Row().Style(style.NoShrink(true), style.Margin(2, 0, 0, 0))
		ctl.Children(control)
	})
	// How far the control reaches from the row's left edge, which is the
	// pane's: the label at its floor, the gap and the control. Past the
	// pane's width, it is what the pane scrolls sideways to (prefsPane).
	p := s.prefs()
	size := ctl.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) {
		if p.reach == nil {
			p.reach = map[string]float32{}
		}
		if w > 0 {
			p.reach[key] = floor + 16 + w
		} else {
			delete(p.reach, key)
		}
		if p.settleReach() {
			s.touch()
		}
	})
	ui.OnCleanup(func() {
		delete(p.reach, key)
		p.settleReach()
	})
}

// settleReach puts the furthest reach of the rows shown in overran, and says
// whether it moved.
func (p *prefs) settleReach() bool {
	var far float32
	for _, r := range p.reach {
		far = max(far, r)
	}
	if far == p.overran {
		return false
	}
	p.overran = far
	return true
}

// prefsLabelFloor is a row label's min-content width: its widest word, the
// name's at text-sm or the sentence's at text-xs. Measured once per label.
func prefsLabelFloor(title, desc string) float32 {
	key := title + "\x00" + desc
	if w, ok := prefsLabelFloors[key]; ok {
		return w
	}
	var floor float32
	for _, part := range []struct {
		text string
		size float32
	}{{title, textSM.px}, {desc, textXS.px}} {
		for _, word := range strings.Fields(part.text) {
			l := ui.ShapeText(word, style.Of(style.Font(fontFor(part.size)), style.FontSize(part.size), style.LetterSpacing(bodyTracking)), 0)
			floor = max(floor, l.Width)
		}
	}
	prefsLabelFloors[key] = floor
	return floor
}

var prefsLabelFloors = map[string]float32{}

// prefsRule is the <hr className="border-border"> between sections.
func (s *Shell) prefsRule(key string) {
	k := &s.k
	ui.Box().Key(key).Style(style.Height(1), style.NoShrink(true), style.Background(s.color(func() style.Color { return k.Border })))
}

// toggleSwitch is Toggle.tsx: a 36×20 pill whose 14px knob slides. It
// stands in for a checkbox anywhere a boolean preference shows up. checked
// is read in bindings, so the pill follows it; a press runs toggle as a
// handler that changes Shell state (s.act).
//
// The pill's color and the knob move on Tailwind's default transition,
// as the TSX's transition-colors and transition-transform do, and are
// instant while the desktop asks for less motion (motion.go).
func (s *Shell) toggleSwitch(key string, checked func() bool, label string, toggle func()) ui.Element {
	k := &s.k
	on := s.when(checked)
	b := ui.ButtonBase().Key(key).Style(style.Width(36), style.Height(20), style.NoShrink(true), style.Radius(roundFull)).
		Label(label)
	// Off, the pill has a hairline; on, none.
	b.Style(style.BorderWidth(func() float32 { return at(on(), 0, 1) }), style.BorderColor(s.color(func() style.Color { return k.Border })))
	fill := s.color(func() style.Color {
		if on() {
			return k.Primary
		}
		return k.Secondary
	})
	// Whether the desktop asks for less motion is asked at each change,
	// not once as the switch mounts: turned on while the switch shows, the
	// next press is instant (aria.fm-gt8g).
	c := ui.Current()
	still := func() bool { return ui.Untrack(c.Preferences).ReduceMotion }
	place := func() float32 { return at(on(), 18, 3) }
	knob := ui.NewAnimated(ui.Untrack(place), toggleMotion)
	ui.Watch(place, func(x, _ float32) {
		if still() {
			knob.Jump(x)
			return
		}
		knob.Animate(x, toggleMotion)
	})
	pill := ui.NewAnimatedColor(ui.Untrack(fill), toggleMotion)
	ui.Watch(fill, func(col, _ style.Color) {
		if still() {
			pill.Jump(col)
			return
		}
		pill.Animate(col, toggleMotion)
	})
	b.Style(style.Background(pill.Get))
	b.OnClick(s.act(toggle))
	b.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(knob.Get), style.Top(3), style.Width(14), style.Height(14), style.Radius(roundFull), style.Background(s.color(func() style.Color { return k.PrimaryFg })), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}))
	})
	return b
}

// toggleMotion is Tailwind's default transition: 150ms on
// cubic-bezier(0.4, 0, 0.2, 1).
var toggleMotion = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}

// generalTab hosts app-level preferences: display scale, update checks,
// What's New, and the hotkey-hints mode.
func (s *Shell) generalTab(p *prefs) {
	ui.Column().Style(style.Gap(16)).Children(func() {
		s.displayScaleRow()

		s.prefsRow("auto-check", "Check for updates on launch",
			"Quietly checks GitLab releases when aria.fm starts. Manual checks in About work either way.", func() {
				s.toggleSwitch("auto-check-toggle", func() bool { return p.settings.Update.AutoCheck }, "Check for updates on launch", func() {
					if !p.loaded {
						return
					}
					autoCheck := p.settings.Update.AutoCheck
					p.settings.Update.AutoCheck = !autoCheck
					s.prefsSave("SetAutoCheckUpdates", "Couldn't save setting",
						func() { p.settings.Update.AutoCheck = autoCheck },
						func() error { return s.b.SetAutoCheckUpdates(!autoCheck) })
				})
			})

		s.updateChannelRow(p)

		s.prefsRow("whats-new-auto", "Show What's New after updates",
			"A short summary of what changed, once per version. Always reachable from About.", func() {
				s.toggleSwitch("whats-new-toggle", func() bool { return p.settings.Update.WhatsNewAutoShow }, "Show What's New after updates", func() {
					if !p.loaded {
						return
					}
					whatsNewAuto := p.settings.Update.WhatsNewAutoShow
					p.settings.Update.WhatsNewAutoShow = !whatsNewAuto
					s.prefsSave("SetWhatsNewAutoShow", "Couldn't save setting",
						func() { p.settings.Update.WhatsNewAutoShow = whatsNewAuto },
						func() error { return s.b.SetWhatsNewAutoShow(!whatsNewAuto) })
				})
			})

		// The bridge is known once the settings have loaded, which the tab
		// may be made before (settleSettings).
		ui.DynamicOn(bind(s, func() bool { return p.mediaControls }), func(bool) { s.mediaControlsRow(p) })
		// Above the hotkey hints, which stay the tab's last row.
		s.openNowPlayingRow()

		s.prefsRow("hotkey-hints", "Hotkey hints",
			"The key caps next to Library and Search, and in the command palette.", func() {
				s.hintModes(p)
			})
	})
}

// installedBy names each package manager in "Installed …" (aria.fm-pekr.4).
var installedBy = map[string]string{
	"aur":      "from the AUR",
	"copr":     "from COPR",
	"apt":      "with apt",
	"flatpak":  "as a Flatpak",
	"homebrew": "with Homebrew",
}

// copiedFor is how long the Copy button reads "Copied".
const copiedFor = 1500 * time.Millisecond

// copyFor copies text and has its button say so until *until, when c's timer
// moves the clock the label reads.
func (s *Shell) copyFor(c *ui.Context, text string, until *time.Time) {
	s.pendingClipboard, *until = text, s.now.Add(copiedFor)
	c.After(copiedFor, s.act(func() {}))
}

const betaElsewhere = "Beta builds come as the AppImage, the macOS app and the Windows installer."

// channelSource is what the update channel row is made from: nothing until
// both fetches land, then the install it describes.
type channelSource struct {
	ready bool
	src   updater.InstallSource
}

// updateChannelRow is the update channel, as the 0.8.x app's Preferences
// shipped it (aria.fm-pekr.3, aria.fm-pekr.4). A self-updating install gets
// Stable / Beta; a package manager's install cannot follow that, so it gets
// who installed it and, where the manager has a beta package, the command
// that swaps it in, to copy and run in a terminal: the app never runs it.
func (s *Shell) updateChannelRow(p *prefs) {
	ui.DynamicOn(bind(s, func() channelSource {
		_, chDone, _ := load(s, "update-channel", func(b Backend) (string, error) { return b.GetUpdateChannel(), nil })
		src, srcDone, _ := load(s, "install-source", func(b Backend) (updater.InstallSource, error) { return b.GetInstallSource(), nil })
		if !chDone || !srcDone {
			return channelSource{}
		}
		return channelSource{ready: true, src: src}
	}), func(cs channelSource) {
		if !cs.ready {
			return
		}
		if p.channel == "" {
			channel, _, _ := load(s, "update-channel", func(b Backend) (string, error) { return b.GetUpdateChannel(), nil })
			p.channel = channel
		}
		if cs.src.Manager != "" {
			s.managedChannelRow(p, cs.src)
			return
		}
		s.prefsRow("update-channel", "Update channel",
			"Beta gets new versions early, while they're still being tested, so you may run into a bug first. Switching back to Stable keeps the version you have until the next regular update.",
			func() { s.channelChoice(p) })
	})
}

// segmentStyle is a segmented control's option: the chosen one filled and
// bright, the rest muted and brightening under the pointer.
func (s *Shell) segmentStyle(chosen func() bool) style.Attr {
	k := &s.k
	return s.themed(func() style.Attr {
		if chosen() {
			return style.Of(style.Background(k.Secondary), style.TextColor(k.Foreground))
		}
		return style.Of(style.TextColor(k.MutedForeground), style.Hover(style.TextColor(k.Foreground)))
	})
}

// segmentTrack is the recessed track a segmented control's options sit in.
func (s *Shell) segmentTrack() style.Attr {
	k := &s.k
	return style.Of(style.Padding(2), style.Radius(rounded), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Background, 0.6) })))
}

// channelChoice is the Stable / Beta segmented control, hintModes' grammar.
func (s *Shell) channelChoice(p *prefs) {
	ui.Row().Key("update-channel-choice").Style(style.NoShrink(true), s.segmentTrack()).Children(func() {
		for _, ch := range []struct{ value, label string }{{"stable", "Stable"}, {"beta", "Beta"}} {
			b := ui.ButtonBase().Key("channel-"+ch.value).Style(style.Padding(4, 10, 4, 10), style.Radius(roundMD)).
				Label(ch.label)
			b.Style(s.segmentStyle(func() bool { return p.channel == ch.value }))
			b.OnClick(s.act(func() {
				if p.channel == ch.value {
					return
				}
				prev, next := p.channel, ch.value
				p.channel = next
				s.prefsSave("SetUpdateChannel", "Couldn't save setting",
					func() { p.channel = prev },
					func() error { return s.b.SetUpdateChannel(next) })
			}))
			b.Children(func() {
				textXS.on(ui.Text(ch.label)).Style(style.NoWrap(true))
			})
		}
	})
}

// managedChannelRow is the row for a package manager's install.
func (s *Shell) managedChannelRow(p *prefs, src updater.InstallSource) {
	c := ui.Current()
	k := &s.k
	by := installedBy[src.Manager]
	onBeta := src.Channel == updater.ChannelBeta
	var detail string
	switch {
	case src.OtherPackage != "" && src.SwitchCommand != "" && onBeta:
		detail = "Installed " + by + " as " + src.Package + ", the beta. To go back to stable, run:"
	case src.OtherPackage != "" && src.SwitchCommand != "":
		detail = "Installed " + by + " as " + src.Package + ". To get beta builds, run:"
	case src.OtherPackage != "" && onBeta:
		detail = "Installed " + by + " as " + src.Package + ", the beta. Install " + src.OtherPackage + " to go back to stable."
	case src.OtherPackage != "":
		detail = "Installed " + by + " as " + src.Package + ". Install " + src.OtherPackage + " to get beta builds."
	case by != "":
		detail = "Installed " + by + ", which has no beta builds yet. " + betaElsewhere
	default:
		detail = "Installed by your package manager, which updates it. " + betaElsewhere
	}
	ui.Column().Key("update-channel").Style(style.Gap(6)).Children(func() {
		// Title and description as prefsRow sets them, with no gap between.
		ui.Column().Children(func() {
			textSM.on(ui.Text("Update channel")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			textXS.on(ui.Text(detail)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
		})
		if src.SwitchCommand == "" {
			return
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 10, 4, 10), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Background, 0.6) }))).Children(func() {
				textXS.on(ui.Text(src.SwitchCommand)).Style(style.Font(fontMono)).
					Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })), style.MaxLines(1), style.Ellipsis("…"))
			})
			// The button says it was copied, for 1.5s, and nothing else
			// does: `{copied ? "Copied" : "Copy"}`. A failed copy toasted in
			// the 0.8.x app; a native clipboard write cannot fail. The
			// clock the label reads is the Shell's, which every handler
			// moves, and a timer moves it again when the 1.5s are up.
			label := s.text(func() string {
				if p.copiedUntil.After(s.now) {
					return "Copied"
				}
				return "Copy"
			})
			b := ui.ButtonBase().Key("copy-switch-command").Style(style.Padding(4, 12, 4, 12), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).Label(label)
			b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) }, func() style.Color { return k.Foreground }))
			b.OnClick(s.act(func() {
				s.copyFor(c, src.SwitchCommand, &p.copiedUntil)
			}))
			b.Children(func() {
				textXS.on(ui.Text(label)).Style(style.NoWrap(true))
			})
		})
	})
}

// hintModes is the hotkey-hints segmented control, the same track-and-thumb
// grammar as the Toggle above; loose text options would read as a tab
// strip.
func (s *Shell) hintModes(p *prefs) {
	ui.Row().Style(style.NoShrink(true), s.segmentTrack()).Children(func() {
		for _, m := range []struct{ mode, label string }{
			{"always", "Always"},
			{"hold", "While holding " + modKeyName()},
			{"never", "Never"},
		} {
			b := ui.ButtonBase().Key("hint-"+m.mode).Style(style.Padding(4, 10, 4, 10), style.Radius(roundMD)).
				Label(m.label)
			b.Style(s.segmentStyle(func() bool { return hintMode(p.settings.UI.HotkeyHints) == m.mode }))
			b.OnClick(s.act(func() {
				current := hintMode(p.settings.UI.HotkeyHints)
				if !p.loaded || current == m.mode {
					return
				}
				next := m.mode
				p.settings.UI.HotkeyHints = next
				s.setHintMode(next) // live — every KeyCaps reacts at once
				s.prefsSave("SetHotkeyHints", "Couldn't save setting",
					func() { p.settings.UI.HotkeyHints = current; s.setHintMode(current) },
					func() error { return s.b.SetHotkeyHints(next) })
			}))
			b.Children(func() {
				textXS.on(ui.Text(m.label)).Style(style.NoWrap(true))
			})
		}
	})
}

// hintMode reads the stored value the way lib/hintPrefs does: anything
// unknown, including the empty default, is "hold".
func hintMode(raw string) string {
	switch raw {
	case "always", "hold", "never":
		return raw
	}
	return "hold"
}

// modKeyName is the modifier the hints and the zoom chords name: ⌘ on
// macOS, Ctrl elsewhere, as v0.8.2's isDarwinShell chose it.
func modKeyName() string {
	if ui.Cmd == ui.Super {
		return "⌘"
	}
	return "Ctrl"
}

// displayScaleRow is the discoverable half of the mod +/-/0 chords
// (aria.fm-js84).
//
// Reset sits in a fixed-width slot so the stepper doesn't jump when it
// appears, and shows only off-default.
func (s *Shell) displayScaleRow() {
	c := ui.Current()
	k := &s.k
	z := s.zoom()
	mod := modKeyName()
	desc := "Everything grows together — text, art and controls. " + mod + " + and " + mod + " − anywhere in the app."
	s.prefsRow("display-scale", "Display scale", desc, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Width(56), style.Justify(style.End)).Children(func() {
				ui.Show(s.when(func() bool { return z.factor != defaultZoom }), func() {
					b := ui.ButtonBase().Key("zoom-reset").Label("Reset")
					b.Style(s.inkHover(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
					b.OnClick(s.act(func() {
						s.zoomReset(c.Now())
					}))
					b.Children(func() {
						textXS.on(ui.Text("Reset"))
					})
				})
			})
			// Same recessed track as the hotkey-hint segmented control,
			// holding a stepper instead of options: minus, the live value,
			// plus.
			ui.Row().Style(s.segmentTrack(), style.Align(style.Center)).Children(func() {
				s.zoomStepButton("zoom-out", "minus", "Decrease display scale", -1, func() bool { return z.factor <= zoomSteps[0] })
				// Tabular width so the buttons don't re-center on every step.
				textXS.on(ui.Text(s.text(func() string { return zoomLabel(z.factor) })).Style(style.Width(44), style.TextAlign(style.Center))).
					Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
				s.zoomStepButton("zoom-in", "plus", "Increase display scale", 1, func() bool { return z.factor >= zoomSteps[len(zoomSteps)-1] })
			})
		})
	})
}

func (s *Shell) zoomStepButton(key, glyph, label string, direction int, atEnd func() bool) {
	c := ui.Current()
	s.stepButton(key, glyph, label, atEnd, func() { s.zoomStep(direction, c.Now()) })
}

// stepButton is one end of a stepper (display scale, crossfade): a glyph
// that steps the value, dimmed and taking no press at the end of its range.
func (s *Shell) stepButton(key, glyph, label string, atEnd func() bool, step func()) {
	k := &s.k
	disabled := s.when(atEnd)
	// px-2 py-1 around `.press`, which stands on the baseline of the
	// button's line: 24 and the padding tall, not the 13px glyph's 21.
	above, below := textBase.standing(13)
	b := ui.ButtonBase().Key(key).Style(style.Padding(4+above, 8, 4+below, 8), style.Radius(roundMD)).Label(label).Tooltip(label).
		Disabled(disabled).DimDisabled(false)
	b.Style(s.inkHover(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
	b.OnClick(s.act(func() {
		if !atEnd() {
			step()
		}
	}))
	b.Style(ui.LiveOpacity(func() float32 { return dim(disabled(), 0.3) })).Children(func() {
		ui.Icon(icon(glyph)).Style(style.FontSize(13))
	})
}

// appearanceTab is Preferences ▸ Appearance (aria.fm-dxxs).
//
// The list: aria.fm first, then the built-ins, then anything the user
// authored, then Omarchy only when a desktop theme was detected
// (docs/theming.md). Selecting applies immediately, with no Save button.
func (s *Shell) appearanceTab(p *prefs) {
	k := &s.k
	t := s.theme()
	current := func() string {
		if p.settings.UI.Theme == "" {
			return nativeTheme
		}
		return p.settings.UI.Theme
	}
	ui.Column().Style(style.Gap(16)).Children(func() {
		s.coverColorRow(p)
		ui.Column().Children(func() {
			textSM.on(ui.Text("Theme")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			textXS.on(ui.Text("Pick the vibe that matches your personality (or desktop theme).")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
		})
		// A stored theme this build cannot resolve already fell back at
		// startup. Say so here rather than leaving the list looking like
		// nothing is selected.
		ui.Show(s.when(func() bool { return t.fallback != "" }), func() {
			ui.Row().Style(style.Padding(8, 12, 8, 12), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return theme.WithAlpha(k.Warning, 0.5) })), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Warning, 0.1) }))).Children(func() {
				textXS.on(ui.Text(s.text(func() string { return t.fallback }))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) })), style.Grow(1), style.MinWidth(0))
			})
		})
		// A grid of tiles, each a miniature aria.fm (aria.fm-gqjo): the
		// ground carrying text and the rose tells palettes apart, where the
		// near-invisible surface ramp didn't.
		columns := bind(s, func() style.TrackList {
			if s.winW >= bpSM {
				return style.Repeat(3, style.Fr(1))
			}
			return style.Repeat(2, style.Fr(1))
		})
		ui.Box().Style(style.Columns(columns), style.Gap(12)).Children(func() {
			// Keyed by the whole choice, so a desktop theme whose colors
			// changed is drawn again.
			ui.For(bind(s, func() []themeChoice { return themeChoices(t.ctx) }), func(c themeChoice) themeChoice { return c }, func(choice themeChoice) {
				s.themeTile(p, choice, func() bool { return choice.ref == current() })
			})
		})
	})
}

func (s *Shell) themeTile(p *prefs, choice themeChoice, active func() bool) {
	k := &s.k
	on := s.when(active)
	b := ui.ButtonBase().Key("theme-" + choice.ref).Label(choice.name).Group()
	b.OnClick(s.act(func() {
		s.chooseTheme(p, choice.ref)
	}))
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// flex h-[74px]: the sidebar and the page both run the tile's
			// height. The 74 is inside the 1px border of the span around
			// it, so the border box is 76 (aria.fm-i24e.23).
			tile := ui.Row().Style(style.Height(74+2), style.Align(style.Stretch), style.Radius(rounded), style.Overflow(style.Clip), style.BorderWidth(1), style.Background(choice.preview.background))
			tile.Style(s.themed(func() style.Attr {
				if on() {
					// border-primary ring-1 ring-primary: the ring is a 1px
					// shadow outside the border, which takes no room.
					return style.Of(style.BorderColor(k.Primary), style.Shadow(style.BoxShadow{Spread: 1, Color: k.Primary}))
				}
				return style.Of(style.BorderColor(k.Border), style.GroupHover(style.BorderColor(k.BorderHover)))
			}))
			tile.Children(func() {
				// the sidebar
				ui.Column().Style(style.Width(style.Percent(30)), style.Gap(6), style.Padding(8), style.Background(choice.preview.card), style.BorderColor(choice.preview.border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
					ui.Box().Style(style.Width(32), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.foreground, 0.85)))
					ui.Box().Style(style.Width(24), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, 0.6)))
					ui.Box().Style(style.Width(28), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, 0.35)))
				})
				// the page
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Padding(8)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Box().Style(style.Width(40), style.Height(6), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.foreground, 0.9)))
						// the rose is in every tile, because it is in every theme
						ui.Box().Style(style.Width(28), style.Height(10), style.Radius(roundFull), style.Background(choice.preview.primary))
					})
					ui.Column().Style(style.Margin(2, 0, 0, 0), style.Gap(4)).Children(func() {
						for i, o := range []float32{0.8, 0.55, 0.4} {
							ui.Row().Key(i).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Width(8), style.Height(8), style.Radius(2), style.Background(choice.preview.secondary))
								ui.Box().Style(style.Height(4), style.Width(style.Percent(float32(72-i*14))), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, o)))
							})
						}
					})
				})
			})
			ui.Row().Style(style.Margin(6, 0, 0, 0), style.Gap(6), style.Align(style.Center)).Children(func() {
				textXS.on(ui.Text(choice.name)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })), style.SingleLine(true), style.MinWidth(0))
				if choice.mode == "light" {
					textPx(9).on(ui.Text("LIGHT")).Style(style.LetterSpacing(0.9), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
				}
				ui.Show(on, func() {
					ui.Spacer()
					ui.Icon(icon("check")).Style(style.FontSize(12), style.NoShrink(true), style.TextColor(s.color(func() style.Color { return k.Primary })))
				})
			})
		})
	})
}

// chooseTheme applies a theme at once and persists it; a failure puts the
// previous one back, palette and all.
func (s *Shell) chooseTheme(p *prefs, ref string) {
	previous := p.settings.UI.Theme
	if previous == "" {
		previous = nativeTheme
	}
	if !p.loaded || ref == previous {
		return
	}
	p.settings.UI.Theme = ref
	s.fadeTheme(ref)
	s.prefsSave("SetTheme", "Couldn't save theme", func() {
		p.settings.UI.Theme = previous
		s.fadeTheme(previous)
	}, func() error { return s.b.SetTheme(ref) })
}

// closePreferences is the modal's onClose: Apply and Clear cache both
// change the sidebar's readout, so it is read again.
func (s *Shell) closePreferences() {
	s.preferencesOpen = false
	s.refreshCache()
}
