package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// toastKind is Toast.tsx's ToastKind.
type toastKind string

const (
	toastError toastKind = "error"
	toastWarn  toastKind = "warn"
	toastInfo  toastKind = "info"
)

const (
	toastTTL       = 5 * time.Second
	toastStickyTTL = 8 * time.Second
)

// toastItem is one toast on screen; icon is one of Toast.tsx's ToastIcon
// names, "" for the kind's default.
type toastItem struct {
	id     int
	msg    string
	kind   toastKind
	icon   string
	sticky bool
	// until is when it leaves, on the frame clock: the frame that first
	// draws a toast starts its countdown, so the end is told by the clock it
	// was set from (aria.fm-i24e.26). Zero before that frame, and while a
	// sticky one waits for the listener.
	until time.Time
	// action and act are the one thing a toast may offer to do about what
	// it says, as a word after the message: pressed, it runs act and the
	// toast leaves (toastAction). The explicit toast's way to Preferences
	// (aria.fm-0hrx.14) and a removal's Undo (aria.fm-0hrx.21) are both
	// this. "" and nil are no button.
	action string
	act    func()
}

// toasts is the ToastProvider's list. It belongs to the main thread.
type toasts struct {
	items []toastItem
	next  int
}

// toast pushes a message, as toast.push does; an identical one already
// showing stands for it instead of stacking. It returns the toast's id, for
// dismissToast.
func (s *Shell) toast(msg string, kind toastKind, icon string) int {
	return s.addToast(msg, kind, icon, false)
}

// toastSticky is pushSticky: it waits for a sign of the listener before its
// countdown starts.
func (s *Shell) toastSticky(msg string, kind toastKind, icon string) int {
	return s.addToast(msg, kind, icon, true)
}

// toastAction is toast with one action after the message: a word, and
// what pressing it does. The toast stays as long as a sticky one counts,
// since it has to be read and then reached. One already showing takes the
// new action and counts again from now.
func (s *Shell) toastAction(msg string, kind toastKind, icon, action string, act func()) int {
	id := s.addToast(msg, kind, icon, false)
	for i := range s.toasts.items {
		if t := &s.toasts.items[i]; t.id == id {
			t.action, t.act, t.until = action, act, time.Time{}
		}
	}
	return id
}

func (s *Shell) addToast(msg string, kind toastKind, icon string, sticky bool) int {
	if msg == "" {
		return 0
	}
	if icon == "" {
		icon = map[toastKind]string{toastError: "error", toastWarn: "warn", toastInfo: "check"}[kind]
	}
	for i := range s.toasts.items {
		// Toast.tsx's add: the duplicate's handle, and its countdown left
		// alone, so an error re-fired every 2s still leaves at 5s rather
		// than staying for as long as it repeats.
		if t := &s.toasts.items[i]; t.msg == msg && t.kind == kind {
			return t.id
		}
	}
	s.toasts.next++
	s.toasts.items = append(s.toasts.items, toastItem{id: s.toasts.next, msg: msg, kind: kind, icon: icon, sticky: sticky})
	return s.toasts.next
}

// dismissToast takes a toast off the list. Into a list of its own, not in
// place: a toast's x is clicked from inside the loop that draws the list,
// which would otherwise read on through entries shifted under it and build
// one toast twice (aria.fm-i24e.19.50).
func (s *Shell) dismissToast(id int) {
	out := make([]toastItem, 0, len(s.toasts.items))
	for _, t := range s.toasts.items {
		if t.id != id {
			out = append(out, t)
		}
	}
	s.toasts.items = out
}

// toastGlyphs maps ToastIcon to its lucide glyph and color.
func (s *Shell) toastGlyph(icon string) (string, style.Color) {
	k := &s.k
	switch icon {
	case "check":
		return "check", k.Success
	case "queue":
		return "list-plus", theme.WithAlpha(k.Foreground, 0.7)
	case "link":
		return "link-2", theme.WithAlpha(k.Foreground, 0.7)
	case "trash":
		return "trash-2", theme.WithAlpha(k.Foreground, 0.7)
	case "cache":
		return "database", theme.WithAlpha(k.Foreground, 0.7)
	case "download":
		return "download", theme.WithAlpha(k.Foreground, 0.7)
	case "spinner":
		return "loader-2", theme.WithAlpha(k.Foreground, 0.7)
	case "warn":
		return "alert-triangle", k.Warning
	}
	return "x-circle", k.Destructive
}

// drawToasts is the toast stack: top right, newest last.
func (s *Shell) drawToasts() {
	c := ui.Current()
	k := &s.k
	now := c.Now()
	// Start each new toast's countdown, expire, and arm sticky toasts at the
	// first sign of the listener.
	live := s.toasts.items[:0]
	var soonest time.Time
	for _, t := range s.toasts.items {
		if !t.sticky && t.until.IsZero() {
			t.until = now.Add(toastTTL)
			if t.act != nil {
				t.until = now.Add(toastStickyTTL)
			}
		}
		if t.sticky && t.until.IsZero() && c.Modifiers() != 0 {
			t.until = now.Add(toastStickyTTL)
		}
		if !t.until.IsZero() && !now.Before(t.until) {
			continue
		}
		if !t.until.IsZero() && (soonest.IsZero() || t.until.Before(soonest)) {
			soonest = t.until
		}
		live = append(live, t)
	}
	s.toasts.items = live
	if len(live) == 0 {
		return
	}
	if !soonest.IsZero() {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(soonest.Sub(now))
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	ui.Overlay(func() {
		// max-w-sm: 384 is the most the stack takes, not what it takes. It
		// is as wide as its widest toast, and from right-4 it has the rest
		// of the window to be that in (aria.fm-i24e.19.32).
		// TODO(mygo 1.0): .MaxWidth(min(384, w-16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(ui.Column()).Style(style.Position(style.Absolute), style.Top(16), style.Right(16), style.MaxWidth(min(384, w-16)), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, t := range live {
				s.rig.toast(t.msg)
				border, ink := k.Border, k.Foreground
				switch t.kind {
				case toastError:
					border, ink = theme.WithAlpha(k.Destructive, 0.6), k.Destructive
				case toastWarn:
					border = theme.WithAlpha(k.Warning, 0.5)
				}
				id := t.id
				// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .BorderColor(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				box := ui.Row().Key(id).Style(style.Padding(8, 12, 8, 12), style.Radius(roundMD), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Gap(8), style.Align(style.Start))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if t.sticky && t.until.IsZero() && box.Hovered() {
					s.armToast(id, now)
				}
				box.Children(func() {
					glyph, color := s.toastGlyph(t.icon)
					toastGlyphEl(glyph, color).Style(style.Margin(2, 0, 0, 0))
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(t.msg)).Style(style.TextColor(ink), style.Grow(1), style.Basis(0), style.MinWidth(0))
					if act := t.act; act != nil && t.action != "" {
						a := ui.ButtonBase().Key("action").Style(style.NoShrink(true)).Label(t.action)
						a.OnClick(func() {
							s.dismissToast(id)
							act()
						})
						a.Children(func() {
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textXS.on(ui.Text(t.action)).Style(style.TextColor(ink), style.FontWeight(500), style.Underline(true))
						})
					}
					x := ui.ButtonBase().Key("dismiss").Style(style.Padding(2), style.Margin(-2)).Label("Dismiss")
					op := float32(0.7)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if x.Hovered() {
						op = 1
					}
					x.OnClick(func() {
						s.dismissToast(id)
					})
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					x.Style(ui.LiveOpacity(op)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("x")).Style(style.FontSize(12), style.TextColor(ink))
					})
				})
			}
		})
	})
}

func (s *Shell) armToast(id int, now time.Time) {
	for i := range s.toasts.items {
		if t := &s.toasts.items[i]; t.id == id && t.until.IsZero() {
			t.until = now.Add(toastStickyTTL)
		}
	}
}

// toastGlyphEl is the toast's leading glyph; the spinner icon spins
// (animate-spin), the rest stand still.
func toastGlyphEl(glyph string, ink style.Color) ui.Element {
	if glyph == "loader-2" {
		return loaderSpin(13, ink)
	}
	return ui.Icon(icon(glyph)).Style(style.FontSize(13), style.TextColor(ink), style.NoShrink(true))
}
