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
	// until is when it leaves, on the window's clock: the step after a
	// toast is pushed starts its countdown, so the end is told by the clock
	// it was set from (aria.fm-i24e.26). Zero before that step, for a
	// sticky one, which stays until it is dismissed, and while held.
	until time.Time
	// held is whether the pointer is on the toast or the focus in it; left
	// is what its countdown had to go when it was taken hold of, given back
	// when it is let go (aria.fm-lyq1, WCAG 2.2.1).
	held bool
	left time.Duration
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
	// reach is each toast's first button, its action or else its Dismiss,
	// for F6 to take the focus to: the stack is a layer of its own, which
	// Tab does not go into (aria.fm-lyq1).
	reach map[int]ui.Element
}

// focusToast takes the focus to the newest toast's first button, so a
// keyboard user can reach its action, or dismiss it, before it goes; the
// focus in it holds it there. It reports whether there was one.
func (s *Shell) focusToast() bool {
	for i := len(s.toasts.items) - 1; i >= 0; i-- {
		if el, ok := s.toasts.reach[s.toasts.items[i].id]; ok {
			el.Focus(ui.FocusOptions{FocusVisible: true})
			return true
		}
	}
	return false
}

// toast pushes a message, as toast.push does; an identical one already
// showing stands for it instead of stacking. It returns the toast's id, for
// dismissToast.
func (s *Shell) toast(msg string, kind toastKind, icon string) int {
	return s.addToast(msg, kind, icon, false)
}

// toastSticky is pushSticky: it stays until the listener dismisses it.
// Toast.tsx armed an 8s countdown at the first keypress, so a notice could
// leave unread; sticky means sticky (aria.fm-lyq1).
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
			t.action, t.act, t.until, t.left = action, act, time.Time{}, 0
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
// place: v0.11 clicked a toast's x from inside the loop that drew the list,
// which would otherwise read on through entries shifted under it and build
// one toast twice (aria.fm-i24e.19.50); a fresh slice also keeps the list
// the stack last read whole.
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

// stepToasts starts each new toast's countdown and expires those whose
// time is up; a sticky toast and one held have none. It reports whether
// the list changed, and when the next toast leaves, zero for none.
func (s *Shell) stepToasts(now time.Time) (changed bool, soonest time.Time) {
	live := s.toasts.items[:0]
	for _, t := range s.toasts.items {
		if !t.sticky && !t.held && t.left == 0 && t.until.IsZero() {
			t.until = now.Add(toastTTL)
			if t.act != nil {
				t.until = now.Add(toastStickyTTL)
			}
			changed = true
		}
		if !t.until.IsZero() && !now.Before(t.until) {
			changed = true
			continue
		}
		if !t.until.IsZero() && (soonest.IsZero() || t.until.Before(soonest)) {
			soonest = t.until
		}
		live = append(live, t)
	}
	s.toasts.items = live
	return changed, soonest
}

// toastShown is what a toast's element is made from: a toast that takes a
// new action is made anew.
type toastShown struct {
	id           int
	msg          string
	kind         toastKind
	icon, action string
	acts         bool
}

// toastStack is the toast stack: top right, newest last. The shell calls it
// once; it keeps the countdowns, which move as the list does, as a modifier
// is pressed, and at the time the next toast leaves (aria.fm-gt8g), and
// returns what draws the stack in its layer, which layers.go opens and
// opens again to keep it in its place among the overlays.
func (s *Shell) toastStack() (draw func()) {
	c := ui.Current()
	due := ui.NewSignal(0)
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	type toastStep struct {
		rev uint64
		due int
	}
	ui.Watch(func() toastStep {
		s.follow()
		return toastStep{s.rev.Peek(), due.Get()}
	}, func(st, _ toastStep) {
		now := c.Now()
		changed, soonest := s.stepToasts(now)
		cancel()
		cancel = func() {}
		if !soonest.IsZero() {
			cancel = c.After(soonest.Sub(now), func() { due.Update(func(n int) int { return n + 1 }) })
		}
		for _, t := range s.toasts.items {
			s.rig.toast(t.msg)
		}
		if changed {
			s.touch()
		}
	})
	shown := bind(s, func() []toastShown {
		out := make([]toastShown, len(s.toasts.items))
		for i, t := range s.toasts.items {
			out[i] = toastShown{t.id, t.msg, t.kind, t.icon, t.action, t.act != nil}
		}
		return out
	})
	size := c.Size()
	return func() {
		// The layer is open with no toast in it too, so that a toast
		// arriving opens no layer above the overlays already up
		// (layers.go, aria.fm-gt8g.18). An empty stack takes no room, and
		// the pointer goes through the layer where nothing is.
		ui.Overlay(func() {
			// max-w-sm: 384 is the most the stack takes, not what it takes.
			// It is as wide as its widest toast, and from right-4 it has the
			// rest of the window to be that in (aria.fm-i24e.19.32).
			s.body(ui.Column()).Style(style.Position(style.Absolute), style.Top(16), style.Right(16),
				style.MaxWidth(func() float32 { return min(384, size.Get().Width-16) }), style.Gap(8)).Children(func() {
				ui.For(shown, func(t toastShown) int { return t.id }, func(t toastShown) {
					s.toastBox(t)
				})
			})
		})
	}
}

// toastBox is one toast.
func (s *Shell) toastBox(t toastShown) {
	k := &s.k
	id := t.id
	border := s.color(func() style.Color {
		switch t.kind {
		case toastError:
			return theme.WithAlpha(k.Destructive, 0.6)
		case toastWarn:
			return theme.WithAlpha(k.Warning, 0.5)
		}
		return k.Border
	})
	// The glyph and the border say it is an error; the words stay in the
	// foreground, as the destructive red on the card was 3.87:1 (aria.fm-
	// lyq1, WCAG 1.4.3).
	ink := s.color(func() style.Color { return k.Foreground })
	box := ui.Row().Key(id).Style(style.Padding(8, 12, 8, 12), style.Radius(roundMD), style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.Gap(8), style.Align(style.Start))
	// The pointer on a toast or the focus in it holds it: its countdown
	// stops while it is read or reached, and goes on from where it was
	// once let go (aria.fm-lyq1).
	hovered := ui.NewSignal(false)
	box.OnHover(func(in bool) { hovered.Set(in) })
	ui.Watch(func() bool { return hovered.Get() || box.FocusWithin() }, func(held, was bool) {
		if held != was {
			s.act(func() { s.holdToast(id, held, s.now) })()
		}
	})
	box.Children(func() {
		glyph, _ := s.toastGlyph(t.icon)
		toastGlyphEl(glyph, s.color(func() style.Color { _, c := s.toastGlyph(t.icon); return c })).Style(style.Margin(2, 0, 0, 0))
		textXS.on(ui.Text(t.msg)).Style(style.TextColor(ink), style.Grow(1), style.Basis(0), style.MinWidth(0))
		if t.acts && t.action != "" {
			a := ui.ButtonBase().Key("action").Style(style.NoShrink(true)).Label(t.action)
			a.OnClick(s.act(func() {
				var act func()
				for _, it := range s.toasts.items {
					if it.id == id {
						act = it.act
					}
				}
				s.dismissToast(id)
				if act != nil {
					act()
				}
			}))
			a.Children(func() {
				textXS.on(ui.Text(t.action)).Style(style.TextColor(ink), style.FontWeight(500), style.Underline(true))
			})
			s.reachToast(id, a)
		}
		x := ui.ButtonBase().Key("dismiss").Style(style.Padding(2), style.Margin(-2), style.Opacity(0.7), style.Hover(style.Opacity(1))).Label("Dismiss").Tooltip("Dismiss")
		x.OnClick(s.act(func() {
			s.dismissToast(id)
		}))
		x.Children(func() {
			ui.Icon(icon("x")).Style(style.FontSize(12), style.TextColor(ink))
		})
		if !t.acts || t.action == "" {
			s.reachToast(id, x)
		}
	})
}

// reachToast keeps el as the button F6 takes the focus to in toast id,
// for as long as it is drawn.
func (s *Shell) reachToast(id int, el ui.Element) {
	if s.toasts.reach == nil {
		s.toasts.reach = map[int]ui.Element{}
	}
	s.toasts.reach[id] = el
	ui.OnCleanup(func() {
		if s.toasts.reach[id] == el {
			delete(s.toasts.reach, id)
		}
	})
}

// toastResumeMin is the least a toast let go has left: one whose time was
// nearly up when the pointer came to it is not snatched away as it leaves.
const toastResumeMin = 2 * time.Second

// holdToast takes hold of a toast's countdown, or lets it go on.
func (s *Shell) holdToast(id int, held bool, now time.Time) {
	for i := range s.toasts.items {
		t := &s.toasts.items[i]
		if t.id != id || t.held == held {
			continue
		}
		t.held = held
		switch {
		case held && !t.until.IsZero():
			t.left, t.until = max(t.until.Sub(now), 0), time.Time{}
		case !held && t.left > 0:
			t.until, t.left = now.Add(max(t.left, toastResumeMin)), 0
		}
	}
}

// toastGlyphEl is the toast's leading glyph; the spinner icon spins
// (animate-spin), the rest stand still. ink is a color binding; the
// spinner takes its color as it is made.
func toastGlyphEl(glyph string, ink func() style.Color) ui.Element {
	if glyph == "loader-2" {
		return loaderSpin(13, ui.Untrack(ink))
	}
	return ui.Icon(icon(glyph)).Style(style.FontSize(13), style.TextColor(ink), style.NoShrink(true))
}
