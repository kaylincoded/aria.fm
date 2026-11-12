package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// route is types/ui.ts's Route: the two primaries, and the detail pages
// pushed over them.
type route struct {
	kind string // "library" | "search" | "album" | "artist" | "playlist" | "station" | "show" | "episode"
	id   string // the entity id; for "station", the seed URI
	// dup counts the copies of this route already below it in the stack,
	// set by navigate: album → artist → the same album is two pages.
	dup int
}

func (r route) primary() bool { return r.kind == "library" || r.kind == "search" }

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
	// frontend reads its `visible` prop for (aria.fm-epux.5).
	gen int
}

func newNav() nav { return nav{stack: []route{{kind: "library"}}} }

func (n *nav) current() route   { return n.stack[len(n.stack)-1] }
func (n *nav) primary() string  { return n.stack[0].kind }
func (n *nav) canBack() bool    { return len(n.stack) > 1 }
func (n *nav) details() []route { return n.stack[1:] }

// navigate pushes r, unless it is the page already in front: clicking the
// playing track's artist while on that artist would otherwise stack a copy
// per click, each needing its own Back (decided over lib/nav.tsx, which
// pushes unconditionally).
func (n *nav) navigate(r route) {
	if len(n.stack) > 0 && n.stack[len(n.stack)-1].key() == r.key() {
		return
	}
	n.dir, n.gen = "push", n.gen+1
	r.dup = 0
	for _, below := range n.stack {
		if below.key() == r.key() {
			r.dup++
		}
	}
	n.stack = append(n.stack, r)
}

func (n *nav) back() {
	n.dir, n.gen = "pop", n.gen+1
	if len(n.stack) > 1 {
		n.stack = n.stack[:len(n.stack)-1]
	}
}

// reset returns to a primary route, dropping every detail page.
func (n *nav) reset(kind string) {
	n.dir, n.gen = "pop", n.gen+1
	if len(n.stack) == 1 && n.stack[0].kind == kind {
		return
	}
	n.stack = []route{{kind: kind}}
}

// pageFunc draws a route's page into the content area. w is the window's
// width, which the frontend's breakpoints read.
type pageFunc func(s *shell, c *ui.Context, r route, w float32)

// pages maps a route kind to the page drawing it. Each page's file
// registers itself in init, so a page is one new file and no edit elsewhere.
var pages = map[string]pageFunc{}

func registerPage(kind string, fn pageFunc) { pages[kind] = fn }

// pageState returns the state a page keeps between frames, made by mk the
// first time the route shows. It lives as long as the shell, as the
// frontend's mounted PageStack cards and entity caches do.
func pageState[T any](s *shell, r route, mk func() *T) *T {
	if v, ok := s.pageStates[r.slot()].(*T); ok {
		return v
	}
	v := mk()
	s.pageStates[r.slot()] = v
	return v
}

// featureState is pageState for state that belongs to no route: a dialog,
// a panel, a tab. name is the feature's own, as "palette".
func featureState[T any](s *shell, name string, mk func() *T) *T {
	return pageState(s, route{kind: "feature:" + name}, mk)
}
