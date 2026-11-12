package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// near1 is within a half pixel: the frontend's boxes land on quarter and
// half pixels, and so do these.
func near1(got, want float32) bool { return math.Abs(float64(got-want)) <= 0.5 }

func found(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("nothing shows %q", label)
	}
	return r
}

// The heights and pitches the QA sweep measured in Chromium, which came
// out a few pixels tight here while a text size was a font size alone and
// MyGo's boxes hugged the glyphs (aria.fm-i24e.19.38). Each is Tailwind's
// line box for the class the element wears, read off the TSX's own DOM on
// the same fixture; "was" is what this window drew before.
func TestLineBoxesMatchTheFrontend(t *testing.T) {
	check := func(what string, got, want float32) {
		t.Helper()
		if !near1(got, want) {
			t.Errorf("%s is %.2f, the frontend's is %.2f", what, got, want)
		}
	}
	const bar = 800 - barH // the bar's top, where the sidebar ends

	t.Run("sidebar", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		lib, search := found(t, tt, "Library"), found(t, tt, "Search")
		check("a nav row (py-1.5 text-sm), was 30:", lib.H, 32)
		check("the nav rows' pitch, was 32:", search.Y-lib.Y, 34)
		auth := found(t, tt, "AUTH:OK · READY")
		check("a footer diagnostic line (text-[10px] in the body's 1.5), was 13:", auth.H, 15)
		// py-3 under a 1px rule: the footer starts 13 above its first line.
		check("the footer, expanded, was 109:", bar-(auth.Y-13), 126)
		prefs := found(t, tt, "Preferences ("+modKeyName()+"+,)")
		check("the Preferences button (.press in the body's line, p-1), was 21:", prefs.H, 32)

		_, tt, _ = newTestShell(t, 622, 800, false)
		out := found(t, tt, "Sign out")
		check("the rail's sign-out button (p-1 around a 12px glyph), was 12:", out.H, 20)
		check("the footer as a rail, was 74:", bar-(out.Y-13), 85)
	})

	t.Run("library", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		tab := found(t, tt, "Songs")
		check("a tab pill (py-1 text-xs), was 23:", tab.H, 24)
		in := found(t, tt, "Filter library")
		check("the filter's line (text-[13px] in the body's 1.5), was 17:", in.H, 19.5)
		// The field is that line in py-1.5 and a border, 33.5, and the tabs
		// are centered on it.
		check("the tabs against the 33.5px filter field, which was 30:", tab.Y-(in.Y-7), (33.5-24)/2)
		check("a filter key cap (text-[10px] and its border), was 15:", found(t, tt, "/").H, 17)
		check("Shuffle (py-2 text-sm), was 34:", found(t, tt, "Shuffle").H, 36)
		// A row whose title links to the album: the title's button in the
		// body's line and the artists under it are 40, over a 40px cover.
		row, next := found(t, tt, fixtureSongs[0].Name), found(t, tt, fixtureSongs[1].Name)
		check("a row", row.H, 52)
		check("the rows' pitch", next.Y-row.Y, 54)
		artist := found(t, tt, fixtureSongs[0].Artists[0].Name)
		check("the title's line to the artists' in a row (22 between their tops), was 18:", artist.Y-row.Y-6, 2+22)

		// Below sm the cover is 36 and the text still 40: the row was 48
		// and the pitch 50, so the window showed ten rows for the
		// frontend's nine.
		_, tt, _ = newTestShell(t, 420, 800, false)
		row, next = found(t, tt, fixtureSongs[0].Name), found(t, tt, fixtureSongs[1].Name)
		check("a row below sm, was 48:", row.H, 52)
		check("the rows' pitch below sm, was 50:", next.Y-row.Y, 54)
		// What fits whole between the first row's top and the bar, at that
		// pitch (the rows are 2 apart).
		if whole := int((bar - row.Y + 2) / (next.Y - row.Y)); whole != 9 {
			t.Errorf("%d whole rows at 420 wide, the frontend shows 9 (this showed 10)", whole)
		}
	})

	t.Run("palette", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.openPalette()
		settleMotion(tt)
		panel := found(t, tt, "Command palette")
		check("a command row (py-2.5 text-sm), was 38:", found(t, tt, "Go to Library").H, 40)
		// The list's p-2 is under the input band and the panel's border
		// over it.
		check("the input band (py-3.5 text-sm and its rule), was 47:", found(t, tt, "COMMANDS").Y-panel.Y-1-8, 49)
	})

	t.Run("preferences", func(t *testing.T) {
		_, tt, _ := openPrefs(t, 1280, 800)
		check("the tabs' pitch, was 32:", found(t, tt, "Appearance").Y-found(t, tt, "General").Y, 34)
		check("the rows' pitch (text-sm over two lines of text-xs), was 64:",
			found(t, tt, "Check for updates on launch").Y-found(t, tt, "Display scale").Y, 68)
		// The stepper's track is this in p-0.5 and a border: 38, was 27.
		check("a display-scale stepper button (.press in the body's line, py-1), was 21:", found(t, tt, "Decrease display scale").H, 32)
		check("the header's PREFERENCES (text-[10px] in the body's 1.5), was 13:", found(t, tt, "PREFERENCES").H, 15)
	})

	t.Run("album", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.navigate(route{kind: "album", id: "al-1"})
		settleMotion(tt)
		check("the hero's Play (py-2 text-sm), was 34:", found(t, tt, "Play").H, 36)
	})
}

// globals.css sets the body 0.01em tight, which is 0.16px on every text
// whatever its size. Without it a label ran about 1% wide and a name that
// fits its card in the frontend was cut ("Nothing Lasts Forev..." at 1100
// wide, aria.fm-i24e.19.38).
func TestTextIsTrackedAsTheBody(t *testing.T) {
	plain := func(text string, size float32) float32 {
		var w float32
		tt := ui.NewTester(func(c *ui.Context) {
			w, _ = c.MeasureText(0, ui.Span{Text: text, Font: fontSans, Size: size})
		}, 100, 100)
		tt.Frame()
		return w
	}
	_, tt, _ := newTestShell(t, 1100, 800, false)
	// A line that hugs its text: 125 wide untracked, 120.2 in the frontend.
	const caption = "Liked Songs · 412 tracks"
	got := found(t, tt, caption).W
	if want := measureSans(caption, textXS.px); !near1(got, want) || got > plain(caption, textXS.px)-2 {
		t.Errorf("%q is %.1f wide: tracked it is %.1f, untracked %.1f", caption, got, want, plain(caption, textXS.px))
	}

	s, tt, _ := newTestShell(t, 1100, 800, false)
	s.tab = "albums"
	settleMotion(tt)
	const name = "Nothing Lasts Forever"
	// The card, less its p-2, is the room the name has.
	room := found(t, tt, name).W - 16
	if w := measureSans(name, textSM.px); w > room {
		t.Errorf("%q is %.1f wide in a card's %.1f: cut short where the frontend fits it", name, w, room)
	}
	if w := plain(name, textSM.px); w <= room {
		t.Errorf("%q untracked is %.1f in a card's %.1f: this no longer tells the tracking from none", name, w, room)
	}
}

// A text size is put on through textSize.on, which carries the class's
// line height with it, and what is outside the root takes the body's text
// through shell.body. Neither can be forgotten quietly: a FontSize call
// anywhere else in the package, on anything but an icon, fails here, and so
// does an overlay or a dialog that doesn't call body.
func TestTextIsSizedThroughTextSize(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var parsed []*ast.File
	// The functions that put the body's text on what they build, which an
	// overlay may call instead of body itself (the menu's card is one,
	// built by menuPanel for the menu and its submenu both).
	bodied := map[string]bool{"body": true}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "textsize.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil && calls(fn.Body, map[string]bool{"body": true}) {
				bodied[fn.Name.Name] = true
			}
		}
	}
	for _, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch {
			case sel.Sel.Name == "FontSize" && !startsAtIcon(sel.X):
				t.Errorf("%s: FontSize on something that is not an icon: a text size goes on with textSize.on (textXS.on(…), textPx(11).on(…)), which carries its line height",
					fset.Position(call.Pos()))
			case isUI(sel, "Overlay", "DialogBase") && !callsAny(call, bodied):
				t.Errorf("%s: ui.%s builds outside the shell's root and doesn't call s.body: its text has no line height, no tracking and the theme's face",
					fset.Position(call.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

// startsAtIcon reports whether a call chain begins at ui.Icon(…), whose
// FontSize is the glyph's size and has no line.
func startsAtIcon(x ast.Expr) bool {
	for {
		call, ok := x.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if isUI(sel, "Icon") {
			return true
		}
		x = sel.X
	}
}

func isUI(sel *ast.SelectorExpr, names ...string) bool {
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "ui" {
		return false
	}
	for _, n := range names {
		if sel.Sel.Name == n {
			return true
		}
	}
	return false
}

// callsAny reports whether a call's arguments, its builder closure among
// them, call a function or method with one of the names.
func callsAny(call *ast.CallExpr, names map[string]bool) bool {
	for _, arg := range call.Args {
		if calls(arg, names) {
			return true
		}
	}
	return false
}

func calls(n ast.Node, names map[string]bool) bool {
	hit := false
	ast.Inspect(n, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && names[sel.Sel.Name] {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

// The two line helpers, against the three places they were read from in
// Chromium: the Preferences glyph (13px, 4 over it and 7 under in a 24px
// line), a linked row title (a text-sm button 2 inside the body's line each
// way) and About's "What's new" link (text-xs: 5 over, 3 under).
func TestInlineBoxesSitOnTheLinesBaseline(t *testing.T) {
	for _, c := range []struct {
		what               string
		above, below       float32
		wantAbove, wantBlw float32
	}{
		{"a 13px glyph standing in the body's line", first(textBase.standing(13)), second(textBase.standing(13)), 4, 7},
		{"a 16px glyph standing in the body's line", first(textBase.standing(16)), second(textBase.standing(16)), 1, 7},
		{"a text-sm button in the body's line", first(textBase.holding(textSM)), second(textBase.holding(textSM)), 2, 2},
		{"a text-xs button in the body's line", first(textBase.holding(textXS)), second(textBase.holding(textXS)), 5, 3},
	} {
		if c.above != c.wantAbove || c.below != c.wantBlw {
			t.Errorf("%s has %v above and %v below, Chromium %v and %v", c.what, c.above, c.below, c.wantAbove, c.wantBlw)
		}
	}
}

func first(a, _ float32) float32  { return a }
func second(_, b float32) float32 { return b }
