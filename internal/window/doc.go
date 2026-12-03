// Package window is aria.fm's whole interface, drawn with MyGo's native ui
// package over the player service, app.App (aria.fm-supe.8).
//
// One type is at the center: Shell, the window's state, declared by owner
// in shellparts.go. Everything else is a method on it, so the package is
// one Go package, organized by file role (aria.fm-supe.8.3):
//
//	open.go, shell.go, nav.go  the core: the startup steps bootstrap runs,
//	frame.go, window.go,       the frame, routing, the front window, what
//	load.go, live.go, ...      loads and when
//	listeners.go               App's events, one listener per event type
//	page_*.go                  a page: a route the nav stack shows
//	                           (page_album.go, page_library.go, ...)
//	panel_*.go                 a panel beside the pages (panel_queue.go)
//	overlay_*.go               drawn over everything: the palette,
//	                           Preferences, dialogs, What's New
//	component_*.go             what pages and overlays are built from:
//	                           the bar, track rows, cards, menus, toasts
//	fixture_*.go               the canned backend for -fixture and the tests
//	                           (Laravel's factories and seeders)
//	art*.go, frost.go, ...     artwork: decode, cache, palettes, the frost
//	theme*.go, omarchy.go      picking and applying a theme (the engine is
//	                           internal/theme)
//
// A page, panel or overlay registers itself in its own file's init
// (registerPage, registerPanel, registerOverlay), so adding one is one new
// file and no edit elsewhere.
//
// The tests draw real frames through harness_test.go (newTestShell,
// settle, shot); PORTING.md is how the interface was ported and the rules
// a change follows, and PARITY.md the ledger against the interface it
// replaced.
package window
