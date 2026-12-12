package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// scrollAnchor keeps what the user is looking at where it is on screen as
// the window resizes, as browsers' CSS scroll anchoring does
// (aria.fm-gt8g.1). A width-only resize reflows what is above the view:
// square covers get shorter, rows wrap, the calendar's days resize. A
// ScrollView keeps its pixel offset, so the page would slide under the
// user; the anchor scrolls it by as much as its anchor moved.
//
// The anchor is picked the way browsers pick it: of the candidates the
// page marks, the first whose box crosses or follows the view's top,
// which for boxes that follow one another or nest is the one whose bottom
// is nearest below the top (the innermost of those crossing it). Its
// offset from the view's top is kept. Nothing is anchored at the very top
// (Y 0 stays 0), while a ScrollTo glides, or while the user scrolls or a
// fling runs (Y moved by other than a resize in the last anchorQuiet).
// The end of the content clamps as a ScrollView always does. The offset
// is from the view's top, not the window's: where the header above the
// view wraps to another line, what the user looks at moves down with the
// view's top, as it does in a browser's scroller.
//
// The correction lands in the frame that lays out the new width, before
// it paints: the anchor's hook is a zero-size element with a Placer,
// whose Place mygo runs inside the frame's layout (engine.layout's rounds,
// before tracks.sync and paint). On a resize the hook asks to be placed
// again (Relayout, which mygo's Placer contract places in another round of
// the same layout), then once more, so the round that corrects comes
// after every box is where the new width puts it; there it reads where
// the anchor went and scrolls the view (Element.ScrollTo, at once). The
// frame then paints the corrected place: no frame shows the page slid.
//
// A page uses one per scrolling view, made once outside what is made
// anew, and marks its candidates as it makes them:
//
//	anchor := newScrollAnchor(scroll)
//	view := ui.ScrollView().TrackScroll(scroll).Style(style.Padding(top, ...))
//	view.Children(func() {
//		content := ui.Column().Children(func() {
//			anchor.Mark(ui.Row().Children(heading))
//			for i := range rows {
//				anchor.Mark(row(i))
//			}
//		})
//		anchor.Bind(view, content, top)
//	})
//
// Bind is called inside the view's Children, after its one child, the
// content, with the view's top padding. Mark candidates fine enough that
// one is always near the top: headings, each line of a list, each row of
// cards, each card of charts, the rows of anything tall. A candidate
// leaves the anchor as the branch that made it goes.
type scrollAnchor struct {
	c       *ui.Context
	state   *ui.ScrollState
	view    ui.Element
	content ui.Element
	hook    ui.Element
	padTop  float32
	marks   map[*anchorMark]struct{}

	// The pick: the anchor and its offset from the view's top, as the
	// last frame before the resize showed it. pending is that the next
	// layout corrects for it, laid in the round after the hook's first
	// Place (late).
	pending, late bool
	at            ui.Element
	off           float32
	// resized is when the window last resized, moved when the user last
	// scrolled, and picked when the anchor was picked.
	resized, moved, picked time.Time

	// corrections counts the scrolls the anchor made, for the tests.
	corrections int
}

// anchorQuiet is how long after the user last scrolled the anchor stays
// out of the way, and how long after a resize a change of Y is taken for
// the resize's own (a clamp at the end, or the anchor's correction).
const anchorQuiet = 120 * time.Millisecond

type anchorMark struct{ el ui.Element }

// newScrollAnchor returns the anchor of the view scroll tracks. It is
// made where the window's size can be read, outside what is made anew,
// and watches the size and the scroll for as long as that lasts.
func newScrollAnchor(scroll *ui.ScrollState) *scrollAnchor {
	a := &scrollAnchor{c: ui.Current(), state: scroll, marks: map[*anchorMark]struct{}{}}
	size := a.c.Size()
	ui.Watch(size.Get, func(_, prev ui.Size) {
		if prev != (ui.Size{}) {
			a.resized = a.c.Now()
			a.pick()
		}
	})
	ui.Watch(scroll.Y, func(_, _ float32) {
		now := a.c.Now()
		if now.Sub(a.resized) > anchorQuiet {
			a.moved = now
		}
	})
	return a
}

// Mark makes el a candidate for the anchor, for as long as the branch
// making it lasts, and returns it.
func (a *scrollAnchor) Mark(el ui.Element) ui.Element {
	if a == nil {
		return el
	}
	m := &anchorMark{el}
	a.marks[m] = struct{}{}
	ui.OnCleanup(func() { delete(a.marks, m) })
	return el
}

// Bind ties the anchor to view, the ScrollView, whose one child is
// content and whose top padding is padTop, and makes its hook. It is
// called inside view's Children, after content.
func (a *scrollAnchor) Bind(view, content ui.Element, padTop float32) {
	a.view, a.content, a.padTop = view, content, padTop
	a.pending = false
	a.hook = ui.Box().Key("scroll-anchor").Style(style.Position(style.Absolute), style.Width(0), style.Height(0)).Placer(anchorHook{a})
}

// anchorHook is the anchor's Placer: mygo runs its Place in the frame's
// layout, before the frame paints.
type anchorHook struct{ a *scrollAnchor }

func (anchorHook) ContentSize() (float32, float32) { return 0, 0 }

func (h anchorHook) Place(_, _ float32) { h.a.place() }

// pick chooses the anchor from where the last frame laid the boxes out:
// a resize is heard before the frame lays the new width out.
func (a *scrollAnchor) pick() {
	if a.pending && a.c.Now().Sub(a.picked) < anchorQuiet {
		return // resized twice before a frame: the boxes are where they were
	}
	if ui.Untrack(a.state.Y) <= 0 || ui.Untrack(a.state.Scrolling) || a.c.Now().Sub(a.moved) < anchorQuiet {
		return
	}
	best, br, ok := a.choose()
	if !ok {
		return
	}
	a.at, a.off = best, br.Y-a.view.LayoutBounds().Y
	a.pending, a.late, a.picked = true, false, a.c.Now()
	a.hook.Relayout()
}

// choose returns the candidate the anchor would be, from where the last
// frame laid the boxes out, and its box: the one crossing or following
// the view's top whose bottom is nearest below it, the shorter of equals,
// then the one at the left.
func (a *scrollAnchor) choose() (ui.Element, ui.Rect, bool) {
	view := a.view.LayoutBounds()
	if view.H <= 0 {
		return ui.Element{}, ui.Rect{}, false
	}
	top := view.Y
	found := false
	var best ui.Element
	var br ui.Rect
	for m := range a.marks {
		r := m.el.LayoutBounds()
		bottom := r.Y + r.H
		if r.W <= 0 || r.H <= 0 || bottom <= top {
			continue // gone, not laid out yet, or above the view
		}
		bb := br.Y + br.H
		if !found || bottom < bb || bottom == bb && (r.H < br.H || r.H == br.H && r.X < br.X) {
			best, br, found = m.el, r, true
		}
	}
	return best, br, found
}

// place runs in the frame's layout. The first Place after a pick asks for
// another round, in which every box is laid out at the new width; that
// one scrolls the view so the anchor is as far from its top as it was.
func (a *scrollAnchor) place() {
	if !a.pending {
		return
	}
	if !a.late {
		a.late = true
		a.hook.Relayout()
		return
	}
	a.pending = false
	view, content, r := a.view.LayoutBounds(), a.content.LayoutBounds(), a.at.LayoutBounds()
	if view.H <= 0 || r.H <= 0 {
		return // the view or the anchor went
	}
	y := view.Y + a.padTop - content.Y // where the view is scrolled now
	to := y + (r.Y - view.Y) - a.off
	if d := to - y; d > -0.01 && d < 0.01 {
		return
	}
	a.view.ScrollTo(0, max(to, 0))
	a.corrections++
}
