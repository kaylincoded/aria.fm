package window

import (
	"github.com/egoist/mygo/ui"
)

// Scroll anchoring (aria.fm-gt8g.2): a page scrolled down and resized in
// width only keeps what the listener was looking at where it was, as a
// browser's scroll anchoring does. Without it the content above reflows
// to other heights while the scroll offset stays, and the page slides: a
// Stats row at the top of the view landed 700 DIPs lower in a window
// narrowed from 1280 to 900.
//
// MyGo has neither scroll anchoring nor a way to walk an element's
// children, so the parts a listener reads by register themselves as
// anchors (anchorable): rows, cards and section headings. As the page's
// width changes, holdAnchor takes the first of them showing at the top of
// the page's view, by the layout the listener saw, and once the new width
// is laid out scrolls by as far as it moved.

// anchors are the elements a page's scroll can be held by, while drawn,
// each under a key that names what it shows: a part made anew in a new
// layout (a section built again past a breakpoint) is found again by it.
type anchors struct {
	next int
	els  map[int]anchorEntry
	// held is the last anchor a page's scroll was held by, and where it
	// stood: what the tests check stays put.
	held     anchorEntry
	heldID   int
	heldWas  float32
	heldOpen bool
}

type anchorEntry struct {
	key string
	el  ui.Element
	// depth is how many detail pages were open as it was made: the page
	// it is on. A section stays laid out, hidden, under the detail pages
	// over it, in the same place, so the page a part is on is told by
	// when it was made, not where it stands.
	depth int
}

// pageDepth is how many detail pages are open: 0 on a section.
func (s *Shell) pageDepth() int { return len(s.nav.details()) }

// anchorable registers el, showing what key names, as something a page's
// scroll can be held by, for as long as it is drawn, and returns it.
func (s *Shell) anchorable(key string, el ui.Element) ui.Element {
	a := &s.anchors
	if a.els == nil {
		a.els = map[int]anchorEntry{}
	}
	a.next++
	id := a.next
	a.els[id] = anchorEntry{key, el, s.pageDepth()}
	ui.OnCleanup(func() { delete(a.els, id) })
	return el
}

// anchorRect is el's box in the window, as the last frame laid it out.
func anchorRect(el ui.Element) (ui.Rect, bool) {
	b := el.Bounds()
	if b.W <= 0 || b.H <= 0 {
		return ui.Rect{}, false
	}
	x, y := el.LocalToWindow(0, 0)
	return ui.Rect{X: x, Y: y, W: b.W, H: b.H}, true
}

// pickAnchor is the anchor nearest the top of view: of those whose middle
// is across view and which reach below its top, the one whose top is
// highest, the one the view's top cuts included. right is where the page
// is covered from, a side panel lying over it. It returns the anchor's id
// and its top, false for none.
func (s *Shell) pickAnchor(view ui.Rect, right float32, depth int) (int, float32, bool) {
	best, top, found := 0, float32(0), false
	for id, e := range s.anchors.els {
		if e.depth != depth {
			continue
		}
		r, ok := anchorRect(e.el)
		if !ok {
			continue
		}
		mid := r.X + r.W/2
		if mid < view.X || mid > view.X+view.W || mid > right {
			continue
		}
		if r.Y+r.H <= view.Y+1 || r.Y >= view.Y+view.H {
			continue
		}
		if !found || r.Y < top || r.Y == top && id < best {
			best, top, found = id, r.Y, true
		}
	}
	return best, top, found
}

// anchorNow is where the anchor id, showing key, stands now: itself if it
// is still drawn, else the one drawn under the same key nearest to near.
func (s *Shell) anchorNow(id int, key string, near float32, depth int) (ui.Rect, bool) {
	if e, ok := s.anchors.els[id]; ok {
		if r, ok := anchorRect(e.el); ok {
			return r, true
		}
	}
	var best ui.Rect
	found := false
	for _, e := range s.anchors.els {
		if e.key != key || e.depth != depth {
			continue
		}
		r, ok := anchorRect(e.el)
		if ok && (!found || abs32(r.Y-near) < abs32(best.Y-near)) {
			best, found = r, true
		}
	}
	return best, found
}

// anchorFrames is how many frames after a change of width the anchor is
// held for: a page can take more than one to settle, as a section made
// anew for the narrower layout lands a frame after the width does. It
// stops sooner once the anchor has stood still for a frame.
const anchorFrames = 8

// holdAnchor keeps the content of view, a page's scroll container scrolled
// through st, where the listener had it as the page's width changes. The
// page's width, not the window's: a panel docking narrows it too.
func (s *Shell) holdAnchor(view ui.Element, st *ui.ScrollState) {
	// The page this scroll is on, which holds only while it is in front.
	depth := s.pageDepth()
	var (
		frames int // left to hold for, 0 for none
		id     int
		key    string
		was    float32
		set    float32 // the offset last asked for, -1 for none
	)
	ui.Watch(bind(s, func() float32 { return s.pageWidth() }), func(w, before float32) {
		if before == 0 || w == before || st.Y() <= 0 || s.pageDepth() != depth {
			return
		}
		if frames > 0 {
			// Another step of the same resize: the anchor taken holds.
			frames = anchorFrames
			return
		}
		r, ok := anchorRect(view)
		if !ok {
			return
		}
		// What a side panel lying over the page covers is not in view. By
		// the old layout, as the view is: s.winW is the new width already.
		right := r.X + r.W
		if s.openPanel() != "" && !s.docked() {
			right -= panelW
		}
		if got, top, ok := s.pickAnchor(r, right, depth); ok {
			frames, id, key, was, set = anchorFrames, got, s.anchors.els[got].key, top, -1
			a := &s.anchors
			a.held, a.heldID, a.heldWas, a.heldOpen = a.els[got], got, top, true
		}
	})
	ui.AfterFrame(func() {
		if frames == 0 {
			return
		}
		frames--
		// The listener scrolled meanwhile: what they look at is theirs.
		if set >= 0 && abs32(st.Y()-set) > 1 && !st.Scrolling() {
			frames = 0
			return
		}
		r, ok := s.anchorNow(id, key, was, depth)
		if !ok {
			frames = 0
			return
		}
		moved := r.Y - was
		if abs32(moved) < 0.5 {
			if set >= 0 {
				frames = 0
			}
			return
		}
		set = max(0, st.Y()+moved)
		st.ScrollTo(0, set)
	})
}
