package window

import (
	"fmt"
)

// route is types/ui.ts's Route: the two primaries, and the detail pages
// pushed over them.
type route struct {
	kind string // "library" | "search" | "stats" | "album" | "artist" | "playlist" | "station" | "show" | "episode"
	id   string // the entity id; for "station", the seed URI
	// dup counts the copies of this route already below it in the stack,
	// set by navigate: album → artist → the same album is two pages.
	dup int
}

func (r route) primary() bool { return r.kind == "library" || r.kind == "search" || r.kind == "stats" }

// key is routeKey: a page's identity, for its state and its scroll.
func (r route) key() string {
	if r.primary() {
		return r.kind
	}
	return r.kind + ":" + r.id
}

// slot is the page's own identity in the stack: key, told apart from an
// earlier copy of the same route. A card and the state it keeps (its
// scroll handle above all, which MyGo lets one control hold) belong to the
// slot, so two copies of one album never share them — sharing one handle
// between two controls panics.
func (r route) slot() string {
	if r.dup == 0 {
		return r.key()
	}
	return fmt.Sprintf("%s#%d", r.key(), r.dup)
}

// nav is lib/nav.tsx: a stack whose bottom is a primary route and whose
// rest are detail routes. It belongs to the main thread.
type nav struct {
	stack []route
	// dir is the last move, "push" or "pop", for the page stack's motion.
	dir string
	// gen counts the moves: a primary page compares it with the one it
	// last drew at to tell a new visit from a redraw, which is what the
	// 0.8.x app read its `visible` prop for (aria.fm-epux.5).
	gen int
	// left are the slots of the pages that have left the stack and whose
	// state the shell has yet to drop (dropLeftPages).
	left []string
	// ahead are the pages Back has left, the nearest last: Forward opens
	// them again, until a page is opened some other way (aria.fm-0hrx.11).
	ahead []route
	// behind are the stacks a section switch left, the nearest last: Back
	// on a section's top returns to them, as a browser's history does
	// (aria.fm-hjy1). At most navHistory are kept.
	behind [][]route
}

// navHistory is how many section switches Back can undo.
const navHistory = 50

func newNav() nav { return nav{stack: []route{{kind: "library"}}} }

func (n *nav) current() route   { return n.stack[len(n.stack)-1] }
func (n *nav) primary() string  { return n.stack[0].kind }
func (n *nav) canBack() bool    { return len(n.stack) > 1 || len(n.behind) > 0 }
func (n *nav) canForward() bool { return len(n.ahead) > 0 }

// inside is whether a detail page is open over the section: what the
// sidebar's rows read, which canBack no longer says since a section's top
// can go Back too (aria.fm-hjy1).
func (n *nav) inside() bool     { return len(n.stack) > 1 }
func (n *nav) details() []route { return n.stack[1:] }

// navigate pushes r, unless it is the page already in front: clicking the
// playing track's artist while on that artist would otherwise stack a copy
// per click, each needing its own Back (decided over lib/nav.tsx, which
// pushes unconditionally).
func (n *nav) navigate(r route) {
	if len(n.stack) > 0 && n.stack[len(n.stack)-1].key() == r.key() {
		return
	}
	// A page opened by hand is a new way on: the old one is gone, as a
	// browser's is.
	n.ahead = nil
	n.push(r)
}

// push puts r in front of the stack.
func (n *nav) push(r route) {
	n.dir, n.gen = "push", n.gen+1
	r.dup = 0
	for _, below := range n.stack {
		if below.key() == r.key() {
			r.dup++
		}
	}
	n.stack = append(n.stack, r)
}

// back pops the front page, which Forward then opens again. PageStack
// unmounts a popped card, so what the page kept goes with it
// (aria.fm-i24e.19.27): the page Forward opens starts fresh. On a
// section's top, Back returns to the stack the switch left, whose detail
// pages start fresh the same way (aria.fm-hjy1).
func (n *nav) back() {
	if len(n.stack) == 1 && len(n.behind) > 0 {
		n.dir, n.gen = "pop", n.gen+1
		n.ahead = append(n.ahead, n.stack[0])
		n.stack = n.behind[len(n.behind)-1]
		n.behind = n.behind[:len(n.behind)-1]
		return
	}
	if len(n.stack) > 1 {
		n.ahead = append(n.ahead, n.stack[len(n.stack)-1])
	}
	n.drop()
}

// drop pops the front page for good: a page whose subject is gone, as a
// deleted playlist's, is not one to go forward to.
func (n *nav) drop() {
	n.dir, n.gen = "pop", n.gen+1
	if len(n.stack) > 1 {
		n.left = append(n.left, n.stack[len(n.stack)-1].slot())
		n.stack = n.stack[:len(n.stack)-1]
	}
}

// forward opens the page Back last left.
func (n *nav) forward() {
	if len(n.ahead) == 0 {
		return
	}
	r := n.ahead[len(n.ahead)-1]
	n.ahead = n.ahead[:len(n.ahead)-1]
	if r.primary() {
		n.switchTo(r.kind)
		n.dir = "push"
		return
	}
	n.push(r)
}

// reset returns to a primary route, dropping every detail page.
func (n *nav) reset(kind string) {
	n.dir, n.gen = "pop", n.gen+1
	if len(n.stack) == 1 && n.stack[0].kind == kind {
		return
	}
	// Another section, or its top from a page inside it, is a new way on,
	// and a step Back can undo (aria.fm-hjy1).
	n.ahead = nil
	n.switchTo(kind)
}

// switchTo puts the section kind alone on the stack, keeping the stack it
// leaves for Back. The detail pages leave as Back's do: their state goes,
// and they start fresh if Back brings them again.
func (n *nav) switchTo(kind string) {
	n.dir, n.gen = "pop", n.gen+1
	for _, r := range n.stack[1:] {
		n.left = append(n.left, r.slot())
	}
	n.behind = append(n.behind, n.stack)
	if len(n.behind) > navHistory {
		n.behind = n.behind[len(n.behind)-navHistory:]
	}
	n.stack = []route{{kind: kind}}
}

// pageFunc makes a route's page in the content area, once, when its card
// mounts. The window's width is s.winW, read in bindings (bpXS…bpLG,
// PORTING-1.0.md).
type pageFunc func(s *Shell, r route)

// pages maps a route kind to the page drawing it. Each page's file
// registers itself in init, so a page is one new file and no edit elsewhere.
var pages = map[string]pageFunc{}

func registerPage(kind string, fn pageFunc) { pages[kind] = fn }

// pageState returns the state a page keeps between frames, made by mk the
// first time the route shows. A detail page's lives as long as its route is
// in the stack, as a PageStack card's state lives while the card is
// mounted: a page opened again after Back starts fresh, at the top, aiming
// at the playing track again, with its Show all toggles closed. The two
// primaries and the features are never unmounted, and keep theirs for the
// session.
func pageState[T any](s *Shell, r route, mk func() *T) *T {
	s.dropLeftPages()
	if v, ok := s.pageStates[r.slot()].(*T); ok {
		return v
	}
	v := mk()
	s.pageStates[r.slot()] = v
	return v
}

// dropLeftPages drops the state of the pages that have left the stack. The
// nav records them as they go, so a page popped and pushed again inside one
// frame still starts fresh; every reader of a page's state comes through
// pageState, which calls this first.
func (s *Shell) dropLeftPages() {
	for _, slot := range s.nav.left {
		delete(s.pageStates, slot)
	}
	s.nav.left = s.nav.left[:0]
}

// featureState is pageState for state that belongs to no route: a dialog,
// a panel, a tab. name is the feature's own, as "palette".
func featureState[T any](s *Shell, name string, mk func() *T) *T {
	return pageState(s, route{kind: "feature:" + name}, mk)
}

// peekFeature is featureState's state when it is held, and nil when it is
// not: for a reader that must not make it, as one that runs after a
// session's end (aria.fm-gt8g).
func peekFeature[T any](s *Shell, name string) *T {
	v, _ := s.pageStates[route{kind: "feature:" + name}.slot()].(*T)
	return v
}
