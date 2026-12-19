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
	{"playback", "music", "Playback"},
	{"history", "database", "History"},
	{"account", "user", "Account"},
	{"cache", "hard-drive", "Cache"},
	{"about", "info", "About"},
}

const (
	prefsRepoURL    = "https://gitlab.com/cmdly/aria.fm"
	prefsPrivacyURL = "https://aria.fm/privacy.html"
)

// prefs is everything the modal keeps between frames. The tab survives a
// close, as the 0.8.x app's did: its component stayed mounted and only its
// `open` prop moved.
type prefs struct {
	tab string
	// shownTab is the tab the last frame drew, so that a change of tab,
	// however it was made, is seen (forgetTabState).
	shownTab string
	// overrun is how far the furthest row's control reaches from the
	// pane's left edge in the frame being built, and overran what it came
	// to in the last one, which the pane scrolls sideways to (prefsPane).
	overrun, overran float32
	// settings is the local copy every row edits optimistically, seeded
	// from the backend each time the modal opens.
	settings settings.Settings
	loaded   bool
	wasOpen  bool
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

// preferences draws the modal, and owns the chord that opens it. It runs
// every frame the shell is drawn, open or not.
func (s *Shell) preferences(w float32) {
	c := ui.Current()
	k := &s.k
	p := s.prefs()
	// Cmd/Ctrl+, opens Preferences — Spotify/macOS standard. It toggles,
	// as the 0.8.x app's did.
	// TODO(mygo 1.0): this handler changes s.preferencesOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		s.preferencesOpen = !s.preferencesOpen
	})
	if s.preferencesOpen && !p.wasOpen {
		s.openPreferences(p)
	}
	// The EQ's debounced save belongs to the change, not to the tab it was
	// made on: it runs out here whichever tab is drawn, and a close, however
	// it was asked for, ends the wait (aria.fm-i24e.19.42).
	if !s.preferencesOpen && p.wasOpen {
		s.saveEQ(p)
	}
	s.flushEQ(p)
	p.wasOpen = s.preferencesOpen
	if !s.preferencesOpen {
		return
	}
	if p.tab != p.shownTab {
		p.forgetTabState()
		p.shownTab = p.tab
	}
	s.settleSettings(p)

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	ui.Overlay(func() {
		// The scrim is its own element under the dialog rather than its
		// parent: a background paints over its children here. It blurs the
		// app behind it as the command palette's does, backdrop-blur-sm's
		// 8px (backdropblur.go); PreferencesModal.tsx had the tint alone
		// (aria.fm-owz3).
		scrim := ui.ButtonBase().Key("prefs-scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).
			Label("Close preferences")
		backdropBlur(scrim, 8, theme.WithAlpha(k.Scrim, 0.75), 0)
		scrim.OnClick(func() {
			s.closePreferences()
		})
		// TODO(mygo 1.0): this handler changes p.presetOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		scrim.OverlayShortcut(0, ui.KeyEscape, func() {
			// Escape closes the preset listbox before the modal, as the
			// 0.8.x app captured it there.
			if p.presetOpen {
				p.presetOpen = false
			} else {
				s.closePreferences()
			}
		})
		// PassThrough so a press beside the dialog reaches the scrim under
		// it, which closes.
		s.body(ui.Row()).Key("prefs-center").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
			// Below sm the rail becomes a strip across the top, leaving the
			// content full width on a phone (aria.fm-b0a4).
			stack := ui.Row
			if w < bpSM {
				stack = ui.Column
			}
			stack().Key("prefs").Label("Preferences").Width(min(720, w*0.9)).Height(min(520, h*0.9)).
				AlignItems(style.Stretch).Radius(rounded).Background(k.Card).
				BorderWidth(1).BorderColor(k.Border).
				Shadow(0, 25, 50, -12, style.RGBA(0, 0, 0, 0.25)).Clip().Children(func() {
				s.prefsRail(p, w)
				// MinHeight(0) as well as MinWidth(0): below sm the dialog
				// is a COLUMN, and without it a tall tab (Playback's EQ)
				// overflows and the settings-path footer gets cut off
				// (aria.fm-34hv).
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).Children(func() {
					s.prefsHeader(p, w)
					s.prefsPane(p, w, func() {
						switch p.tab {
						case "general":
							s.generalTab(p)
						case "appearance":
							s.appearanceTab(p, w)
						case "playback":
							s.playbackTab(p)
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
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if path, done, _ := load(s, "settings-path", func(b Backend) (string, error) {
						return b.SettingsPath(), nil
					}); done && path != "" {
						// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.NoShrink(true), style.Padding(8, 20, 8, 20), style.BorderColor(k.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
							// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							text10.on(ui.Text(strings.ToUpper(path)).Style(style.Font(fontMono))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.5)), style.SingleLine(true), style.MinWidth(0))
						})
					}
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
func (s *Shell) prefsRail(p *prefs, w float32) {
	k := &s.k
	sm := w >= bpSM
	// items-center is the strip's only: in the column, stretched tabs
	// share one icon axis and the active fill spans the row (aria.fm-p5no).
	stack := ui.Row
	if sm {
		stack = ui.Column
	}
	rail := stack().Key("rail").Shrink(0).PaddingX(8).
		Background(theme.WithAlpha(k.Secondary, 0.3))
	if sm {
		rail.Width(176).Gap(2).AlignItems(style.Stretch).PaddingY(12).
			BorderWidth(0, 1, 0, 0).BorderColor(k.Border)
	} else {
		rail.Gap(4).AlignItems(style.Center).PaddingY(8).
			BorderWidth(0, 0, 1, 0).BorderColor(k.Border)
	}
	tabs := func() {
		for _, t := range prefsTabs {
			active := p.tab == t.id
			b := ui.ButtonBase().Key("tab-"+t.id).Style(style.Padding(6, 12, 6, 12), style.Radius(rounded)).
				Label(t.label).Tooltip(t.label)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case active:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.Secondary)
				ink = k.Foreground
			case b.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(theme.WithAlpha(k.Secondary, 0.6))
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes p.tab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				p.tab = t.id
			})
			// The strip scrolls: the tab chosen, by a click or from
			// elsewhere (What's New opens About), is brought into view
			// once (aria.fm-i24e.33).
			if active && !sm && p.railShown != t.id {
				// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
				b.ScrollIntoView()
				p.railShown = t.id
			}
			b.Children(func() {
				ui.Row().Style(style.Grow(1), style.Gap(10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon(t.glyph)).Style(style.FontSize(14), style.TextColor(ink))
					// Only the active tab is labeled below sm: five labels
					// don't fit across a phone, and the one label doubles
					// as the pane title.
					if active || sm {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textSM.on(ui.Text(t.label)).Style(style.TextColor(ink))
					}
				})
			})
		}
	}
	rail.Children(func() {
		// The rail's own caption. A horizontal strip is self-evident and
		// the pane's name is already in the header beside it.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sm {
			ui.Row().Style(style.Padding(8, 12, 8, 12), style.Margin(0, 0, 4, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("settings")).Style(style.FontSize(12), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text("PREFERENCES").Style(style.Font(fontMono))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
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
		s.prefsClose("close-strip").OnClick(func() {
			s.closePreferences()
		})
	})
}

// prefsHeader is the pane's title row. Hidden below sm: the active tab
// names itself in the strip, so this would repeat it and cost 44px of a
// phone's height.
func (s *Shell) prefsHeader(p *prefs, w float32) {
	if w < bpSM {
		return
	}
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.NoShrink(true), style.Padding(12, 20, 12, 20), style.Align(style.Center), style.Justify(style.SpaceBetween), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textSM.on(ui.Text(prefsTabTitle(p.tab))).Style(style.FontWeight(500), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
		s.prefsClose("close-header").OnClick(func() {
			s.closePreferences()
		})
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
	return s.glyphPad(key, "x", "Close preferences", 16, 4, theme.WithAlpha(k.MutedForeground, 0.8))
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
// as wide as the furthest control ran in the last frame.
func (s *Shell) prefsPane(p *prefs, w float32, tab func()) {
	c := ui.Current()
	const px = 20
	pane := ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.Grow(1), style.MinHeight(0), style.Padding(16, px, 16, px))
	gutter := s.gutterWhileOverflowing("prefs-pane", pane)
	// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
	pane.PaddingEnd(px + gutter)
	// The pane's content width: the last frame's, or on the first frame
	// what the dialog's classes come to (max-w-[90vw] less its border, and
	// from sm the w-44 rail).
	room := pane.LayoutBounds().W - 2*px - gutter
	if room <= 0 {
		room = min(720, w*0.9) - 2
		if w >= bpSM {
			room -= 176
		}
		room -= 2 * px
	}
	p.overran, p.overrun = p.overrun, 0
	pane.Children(func() {
		// TODO(mygo 1.0): .Width(room) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("tab").Style(style.Width(room)).Children(tab)
		// What overflows a scroller's content box has none of its padding
		// after it: at the end of the scroll the furthest control is flush
		// with the pane's edge, and one that ends inside the right padding
		// scrolls nothing (Chromium, run headless on this markup).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.overran > room+px+0.5 {
			// TODO(mygo 1.0): .Width(p.overran - px) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("overrun").Style(style.Width(p.overran-px), style.Height(0))
		}
	})
	if p.overrun != p.overran {
		// The rows have a new furthest edge (another tab, another zoom):
		// the next frame scrolls to it.
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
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
	row := ui.Row().Key(key).Style(style.Gap(16), style.Align(style.Start), style.Justify(style.SpaceBetween))
	var ctl ui.Element
	row.Children(func() {
		// TODO(mygo 1.0): .MinWidth(prefsLabelFloor(title, desc)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(prefsLabelFloor(title, desc))).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text(title)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(desc)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
		})
		ctl = ui.Row().Style(style.NoShrink(true), style.Margin(2, 0, 0, 0))
		ctl.Children(control)
	})
	// How far the control reaches from the row's left edge, which is the
	// pane's: past the pane's width, it is what the pane scrolls sideways
	// to (prefsPane).
	if at, in := ctl.LayoutBounds(), row.LayoutBounds(); at.W > 0 {
		p := s.prefs()
		p.overrun = max(p.overrun, at.X+at.W-in.X)
	}
}

// prefsLabelFloor is a row label's min-content width: its widest word, the
// name's at text-sm or the sentence's at text-xs. Measured once per label.
func prefsLabelFloor(title, desc string) float32 {
	c := ui.Current()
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
			// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
			w, _ := c.MeasureText(0, ui.Span{Text: word, Style: style.Of(style.Font(fontSans), style.FontSize(part.size), style.LetterSpacing(bodyTracking))})
			floor = max(floor, w)
		}
	}
	prefsLabelFloors[key] = floor
	return floor
}

var prefsLabelFloors = map[string]float32{}

// prefsRule is the <hr className="border-border"> between sections.
func (s *Shell) prefsRule(key string) {
	// TODO(mygo 1.0): .Background(s.k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(key).Style(style.Height(1), style.NoShrink(true), style.Background(s.k.Border))
}

// toggleSwitch is Toggle.tsx: a 36×20 pill whose 14px knob slides. It
// stands in for a checkbox anywhere a boolean preference shows up.
//
// The pill's color and the knob move on Tailwind's default transition,
// as the TSX's transition-colors and transition-transform do, and are
// instant while the desktop asks for less motion (motion.go).
func (s *Shell) toggleSwitch(key string, checked bool, label string) bool {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(style.Width(36), style.Height(20), style.NoShrink(true), style.Radius(roundFull)).
		Label(label)
	x, fill := float32(3), k.Secondary
	if checked {
		x, fill = 18, k.Primary
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		b.BorderWidth(1).BorderColor(k.Border)
	}
	if !reduceMotion() {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		x = b.AnimateTo("knob", x, toggleMotion)
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		fill = b.AnimateColor("fill", fill, toggleMotion)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(fill)
	b.Children(func() {
		// TODO(mygo 1.0): .Background(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Left(x), style.Top(3), style.Width(14), style.Height(14), style.Radius(roundFull), style.Background(k.PrimaryFg), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// toggleMotion is Tailwind's default transition: 150ms on
// cubic-bezier(0.4, 0, 0.2, 1).
var toggleMotion = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}

// generalTab hosts app-level preferences: display scale, update checks,
// What's New, and the hotkey-hints mode.
func (s *Shell) generalTab(p *prefs) {
	ui.Column().Style(style.Gap(16)).Children(func() {
		s.displayScaleRow()

		autoCheck := p.settings.Update.AutoCheck
		s.prefsRow("auto-check", "Check for updates on launch",
			"Quietly checks GitLab releases when aria.fm starts. Manual checks in About work either way.", func() {
				if s.toggleSwitch("auto-check-toggle", autoCheck, "Check for updates on launch") && p.loaded {
					p.settings.Update.AutoCheck = !autoCheck
					s.prefsSave("SetAutoCheckUpdates", "Couldn't save setting",
						func() { p.settings.Update.AutoCheck = autoCheck },
						func() error { return s.b.SetAutoCheckUpdates(!autoCheck) })
				}
			})

		s.updateChannelRow(p)

		whatsNewAuto := p.settings.Update.WhatsNewAutoShow
		s.prefsRow("whats-new-auto", "Show What's New after updates",
			"A short summary of what changed, once per version. Always reachable from About.", func() {
				if s.toggleSwitch("whats-new-toggle", whatsNewAuto, "Show What's New after updates") && p.loaded {
					p.settings.Update.WhatsNewAutoShow = !whatsNewAuto
					s.prefsSave("SetWhatsNewAutoShow", "Couldn't save setting",
						func() { p.settings.Update.WhatsNewAutoShow = whatsNewAuto },
						func() error { return s.b.SetWhatsNewAutoShow(!whatsNewAuto) })
				}
			})

		s.mediaControlsRow(p)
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

const betaElsewhere = "Beta builds come as the AppImage, the macOS app and the Windows installer."

// updateChannelRow is the update channel, as the 0.8.x app's Preferences
// shipped it (aria.fm-pekr.3, aria.fm-pekr.4). A self-updating install gets
// Stable / Beta; a package manager's install cannot follow that, so it gets
// who installed it and, where the manager has a beta package, the command
// that swaps it in, to copy and run in a terminal: the app never runs it.
func (s *Shell) updateChannelRow(p *prefs) {
	channel, chDone, _ := load(s, "update-channel", func(b Backend) (string, error) { return b.GetUpdateChannel(), nil })
	src, srcDone, _ := load(s, "install-source", func(b Backend) (updater.InstallSource, error) { return b.GetInstallSource(), nil })
	if !chDone || !srcDone {
		return
	}
	if p.channel == "" {
		p.channel = channel
	}

	if src.Manager != "" {
		s.managedChannelRow(p, src)
		return
	}
	s.prefsRow("update-channel", "Update channel",
		"Beta gets new versions early, while they're still being tested, so you may run into a bug first. Switching back to Stable keeps the version you have until the next regular update.",
		func() { s.channelChoice(p) })
}

// channelChoice is the Stable / Beta segmented control, hintModes' grammar.
func (s *Shell) channelChoice(p *prefs) {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Background, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("update-channel-choice").Style(style.NoShrink(true), style.Padding(2), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border), style.Background(theme.WithAlpha(k.Background, 0.6))).Children(func() {
		for _, ch := range []struct{ value, label string }{{"stable", "Stable"}, {"beta", "Beta"}} {
			b := ui.ButtonBase().Key("channel-"+ch.value).Style(style.Padding(4, 10, 4, 10), style.Radius(roundMD)).
				Label(ch.label)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case p.channel == ch.value:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.Secondary)
				ink = k.Foreground
			case b.Hovered():
				ink = k.Foreground
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && p.channel != ch.value {
				prev, next := p.channel, ch.value
				p.channel = next
				s.prefsSave("SetUpdateChannel", "Couldn't save setting",
					func() { p.channel = prev },
					func() error { return s.b.SetUpdateChannel(next) })
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(ch.label)).Style(style.TextColor(ink), style.NoWrap(true))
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
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Update channel")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(detail)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
		})
		if src.SwitchCommand == "" {
			return
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Background, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(4, 10, 4, 10), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border), style.Background(theme.WithAlpha(k.Background, 0.6))).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(src.SwitchCommand).Style(style.Font(fontMono))).
					Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)), style.MaxLines(1), style.Ellipsis("…"))
			})
			// The button says it was copied, for 1.5s, and nothing else
			// does: `{copied ? "Copied" : "Copy"}`. A failed copy toasted in
			// the 0.8.x app; a native clipboard write cannot fail.
			label := "Copy"
			if left := p.copiedUntil.Sub(c.Now()); left > 0 {
				label = "Copied"
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(left)
			}
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("copy-switch-command").Style(style.Padding(4, 12, 4, 12), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border)).Label(label)
			ink := theme.WithAlpha(k.MutedForeground, 0.9)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes s.pendingClipboard, p.copiedUntil, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				s.pendingClipboard = src.SwitchCommand
				p.copiedUntil = c.Now().Add(copiedFor)
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(label)).Style(style.TextColor(ink), style.NoWrap(true))
			})
		})
	})
}

// hintModes is the hotkey-hints segmented control, the same track-and-thumb
// grammar as the Toggle above; loose text options would read as a tab
// strip.
func (s *Shell) hintModes(p *prefs) {
	k := &s.k
	current := hintMode(p.settings.UI.HotkeyHints)
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Background, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.NoShrink(true), style.Padding(2), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border), style.Background(theme.WithAlpha(k.Background, 0.6))).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, m := range []struct{ mode, label string }{
			{"always", "Always"},
			{"hold", "While holding " + modKeyName()},
			{"never", "Never"},
		} {
			b := ui.ButtonBase().Key("hint-"+m.mode).Style(style.Padding(4, 10, 4, 10), style.Radius(roundMD)).
				Label(m.label)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case current == m.mode:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.Secondary)
				ink = k.Foreground
			case b.Hovered():
				ink = k.Foreground
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && p.loaded && current != m.mode {
				next := m.mode
				p.settings.UI.HotkeyHints = next
				s.setHintMode(next) // live — every KeyCaps reacts at once
				s.prefsSave("SetHotkeyHints", "Couldn't save setting",
					func() { p.settings.UI.HotkeyHints = current; s.setHintMode(current) },
					func() error { return s.b.SetHotkeyHints(next) })
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(m.label)).Style(style.TextColor(ink), style.NoWrap(true))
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
				if z.factor == defaultZoom {
					return
				}
				b := ui.ButtonBase().Key("zoom-reset").Label("Reset")
				ink := k.MutedForeground
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					ink = k.Foreground
				}
				b.OnClick(func() {
					s.zoomReset(c.Now())
				})
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("Reset")).Style(style.TextColor(ink))
				})
			})
			// Same recessed track as the hotkey-hint segmented control,
			// holding a stepper instead of options: minus, the live value,
			// plus.
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Background, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(2), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border), style.Background(theme.WithAlpha(k.Background, 0.6)), style.Align(style.Center)).Children(func() {
				s.zoomStepButton("zoom-out", "minus", "Decrease display scale", -1, z.factor <= zoomSteps[0])
				// Tabular width so the buttons don't re-center on every step.
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(zoomLabel(z.factor)).Style(style.Width(44), style.TextAlign(style.Center))).
					Style(style.FontFeatures("tnum"), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				s.zoomStepButton("zoom-in", "plus", "Increase display scale", 1, z.factor >= zoomSteps[len(zoomSteps)-1])
			})
		})
	})
}

func (s *Shell) zoomStepButton(key, glyph, label string, direction int, atEnd bool) {
	c := ui.Current()
	k := &s.k
	disabled := atEnd
	// px-2 py-1 around `.press`, which stands on the baseline of the
	// button's line: 24 and the padding tall, not the 13px glyph's 21.
	above, below := textBase.standing(13)
	// TODO(mygo 1.0): .Padding(4 + above) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Padding(4+above, 8, 4+below, 8), style.Radius(roundMD)).Label(label).
		Disabled(disabled)
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !disabled {
		ink = k.Foreground
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && !disabled {
		s.zoomStep(direction, c.Now())
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	b.Style(ui.LiveOpacity(dim(disabled, 0.3))).Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(glyph)).Style(style.FontSize(13), style.TextColor(ink))
	})
}

// appearanceTab is Preferences ▸ Appearance (aria.fm-dxxs).
//
// The list: aria.fm first, then the built-ins, then anything the user
// authored, then Omarchy only when a desktop theme was detected
// (docs/theming.md). Selecting applies immediately, with no Save button.
func (s *Shell) appearanceTab(p *prefs, w float32) {
	k := &s.k
	t := s.theme()
	current := p.settings.UI.Theme
	if current == "" {
		current = nativeTheme
	}
	ui.Column().Style(style.Gap(16)).Children(func() {
		ui.Column().Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("Theme")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Pick the vibe that matches your personality (or desktop theme).")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
		})
		// A stored theme this build cannot resolve already fell back at
		// startup. Say so here rather than leaving the list looking like
		// nothing is selected.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.fallback != "" {
			// TODO(mygo 1.0): .BorderColor(theme.WithAlpha(k.Warning, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Warning, 0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(8, 12, 8, 12), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(theme.WithAlpha(k.Warning, 0.5)), style.Background(theme.WithAlpha(k.Warning, 0.1))).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(t.fallback)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.Grow(1), style.MinWidth(0))
			})
		}
		// A grid of tiles, each a miniature aria.fm (aria.fm-gqjo): the
		// ground carrying text and the rose tells palettes apart, where the
		// near-invisible surface ramp didn't.
		columns := 2
		if w >= bpSM {
			columns = 3
		}
		ui.Box().Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.Gap(12)).Children(func() {
			for _, choice := range themeChoices(t.ctx) {
				s.themeTile(p, choice, choice.ref == current)
			}
		})
	})
}

func (s *Shell) themeTile(p *prefs, choice themeChoice, active bool) {
	k := &s.k
	b := ui.ButtonBase().Key("theme-" + choice.ref).Label(choice.name)
	b.OnClick(func() {
		s.chooseTheme(p, choice.ref)
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// flex h-[74px]: the sidebar and the page both run the tile's
			// height. The 74 is inside the 1px border of the span around
			// it, so the border box is 76 (aria.fm-i24e.23).
			// TODO(mygo 1.0): .Background(choice.preview.background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tile := ui.Row().Style(style.Height(74+2), style.Align(style.Stretch), style.Radius(rounded), style.Overflow(style.Clip), style.BorderWidth(1), style.Background(choice.preview.background))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case active:
				// border-primary ring-1 ring-primary: the ring is a 1px
				// shadow outside the border, which takes no room.
				// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				tile.BorderColor(k.Primary).Shadow(0, 0, 0, 1, k.Primary)
			case b.Hovered():
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				tile.BorderColor(k.BorderHover)
			default:
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				tile.BorderColor(k.Border)
			}
			tile.Children(func() {
				// the sidebar
				// TODO(mygo 1.0): .Background(choice.preview.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .BorderColor(choice.preview.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Percent(30)), style.Gap(6), style.Padding(8), style.Background(choice.preview.card), style.BorderColor(choice.preview.border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
					// TODO(mygo 1.0): .Background(theme.WithAlpha(choice.preview.foreground, 0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(32), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.foreground, 0.85)))
					// TODO(mygo 1.0): .Background(theme.WithAlpha(choice.preview.mutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(24), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, 0.6)))
					// TODO(mygo 1.0): .Background(theme.WithAlpha(choice.preview.mutedForeground, 0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(28), style.Height(4), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, 0.35)))
				})
				// the page
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Padding(8)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						// TODO(mygo 1.0): .Background(theme.WithAlpha(choice.preview.foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(40), style.Height(6), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.foreground, 0.9)))
						// the rose is in every tile, because it is in every theme
						// TODO(mygo 1.0): .Background(choice.preview.primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(28), style.Height(10), style.Radius(roundFull), style.Background(choice.preview.primary))
					})
					ui.Column().Style(style.Margin(2, 0, 0, 0), style.Gap(4)).Children(func() {
						for i, o := range []float32{0.8, 0.55, 0.4} {
							ui.Row().Key(i).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): .Background(choice.preview.secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(8), style.Height(8), style.Radius(2), style.Background(choice.preview.secondary))
								// TODO(mygo 1.0): .WidthPercent(float32(72 - i*14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(theme.WithAlpha(choice.preview.mutedForeground, o)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Height(4), style.Width(style.Percent(float32(72-i*14))), style.Radius(roundFull), style.Background(theme.WithAlpha(choice.preview.mutedForeground, o)))
							})
						}
					})
				})
			})
			ui.Row().Style(style.Margin(6, 0, 0, 0), style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(choice.name)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)), style.SingleLine(true), style.MinWidth(0))
				if choice.mode == "light" {
					textPx(9).on(ui.Text("LIGHT")).LetterSpacing(0.9).TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
				}
				if active {
					ui.Spacer()
					// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("check")).Style(style.FontSize(12), style.NoShrink(true), style.TextColor(k.Primary))
				}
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
