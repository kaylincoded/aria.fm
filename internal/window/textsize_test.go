package window

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// near1 is within a half pixel: the 0.8.x app's boxes land on quarter and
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
			t.Errorf("%s is %.2f, the 0.8.x app's is %.2f", what, got, want)
		}
	}
	const bar = 800 - barH // the bar's top, where the sidebar ends

	t.Run("sidebar", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		lib, search := found(t, tt, "Library"), found(t, tt, "Search")
		// Not the 0.8.x app's 32 and 34: the rail's, so no glyph moves as
		// the sidebar is toggled (aria.fm-c9rw).
		check("a nav row, as tall as the rail's:", lib.H, 28)
		check("the nav rows' pitch, the rail's:", search.Y-lib.Y, 30)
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
		// 0.8.x app's nine.
		_, tt, _ = newTestShell(t, 420, 800, false)
		row, next = found(t, tt, fixtureSongs[0].Name), found(t, tt, fixtureSongs[1].Name)
		check("a row below sm, was 48:", row.H, 52)
		check("the rows' pitch below sm, was 50:", next.Y-row.Y, 54)
		// What fits whole between the first row's top and the bar, at that
		// pitch (the rows are 2 apart).
		if whole := int((bar - row.Y + 2) / (next.Y - row.Y)); whole != 9 {
			t.Errorf("%d whole rows at 420 wide, the 0.8.x app shows 9 (this showed 10)", whole)
		}
	})

	t.Run("palette", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { s.openPalette() })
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
		onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
		settleMotion(tt)
		check("the hero's Play (py-2 text-sm), was 34:", found(t, tt, "Play").H, 36)
	})
}

// globals.css sets the body 0.01em tight, which is 0.16px on every text
// whatever its size. Without it a label ran about 1% wide and a name that
// fits its card in the 0.8.x app was cut ("Nothing Lasts Forev..." at 1100
// wide, aria.fm-i24e.19.38).
func TestTextIsTrackedAsTheBody(t *testing.T) {
	plain := func(text string, size float32) float32 {
		w := ui.ShapeText(text, style.Of(style.Font(fontFor(size)), style.FontSize(size)), 0).Width
		return w
	}
	_, tt, _ := newTestShell(t, 1100, 800, false)
	// A line that hugs its text: 125 wide untracked, 120.2 in the 0.8.x app.
	const caption = "Liked Songs · 412 tracks"
	got := found(t, tt, caption).W
	if want := measureSans(caption, textXS.px); !near1(got, want) || got > plain(caption, textXS.px)-2 {
		t.Errorf("%q is %.1f wide: tracked it is %.1f, untracked %.1f", caption, got, want, plain(caption, textXS.px))
	}

	// Cards are cardMin wide or more but for two to a row
	// (aria.fm-0hrx.34): two at 356 wide are about as wide as the 0.8.x
	// app's five at 1100, which cut the name. It was 360 until MyGo
	// beta.15 laid Linux text out unhinted, as GTK 4 does (#4145), and the
	// name untracked came to fit there by 0.3 (aria.fm-8vaj): 356 puts the
	// room back between the name tracked and untracked.
	s, tt, _ := newTestShell(t, 356, 1200, false)
	onShell(s, tt, func() { s.tab = "albums" })
	settleMotion(tt)
	const name = "Nothing Lasts Forever"
	// The card, less its p-2, is the room the name has.
	room := found(t, tt, name).W - 16
	if w := measureSans(name, textSM.px); w > room {
		t.Errorf("%q is %.1f wide in a card's %.1f: cut short where the 0.8.x app fits it", name, w, room)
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
	}
	// Through as many calls as it takes: the 1.0 menu's overlay calls
	// menuOverlay, which calls menuPanel, which calls body (aria.fm-gt8g).
	for grew := true; grew; {
		grew = false
		for _, f := range parsed {
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil && !bodied[fn.Name.Name] && calls(fn.Body, bodied) {
					bodied[fn.Name.Name], grew = true, true
				}
			}
		}
	}
	for _, f := range parsed {
		// In MyGo 1.0 a size is style.FontSize(…), an argument of the
		// element's Style(…), where v0.11 chained .FontSize(…) on the
		// element: the FontSize calls inside the Style of an element that
		// starts at ui.Icon are the icon's (aria.fm-gt8g).
		onIcon := map[*ast.CallExpr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Style" && startsAtIcon(sel.X) {
				for _, arg := range call.Args {
					ast.Inspect(arg, func(n ast.Node) bool {
						if c, ok := n.(*ast.CallExpr); ok {
							onIcon[c] = true
						}
						return true
					})
				}
			}
			return true
		})
		// And 1.0 measures with ui.ShapeText(text, style, …) where v0.11 had
		// c.MeasureText(text, font, size): a size in a style that a function
		// only measures with, and never puts on an element (no Style(…) call
		// takes it), sizes nothing (aria.fm-gt8g).
		measuring := map[*ast.CallExpr]bool{}
		measures := map[string]bool{"ShapeText": true, "ShapeRichText": true, "measureWidth": true, "balancedWidth": true}
		var funcs []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			switch fn := n.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					funcs = append(funcs, fn.Body)
				}
			case *ast.FuncLit:
				funcs = append(funcs, fn.Body)
			}
			return true
		})
		callsMeasure := func(body ast.Node) bool {
			hit := false
			ast.Inspect(body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					switch fn := c.Fun.(type) {
					case *ast.SelectorExpr:
						hit = hit || measures[fn.Sel.Name]
					case *ast.Ident:
						hit = hit || measures[fn.Name]
					}
				}
				return !hit
			})
			return hit
		}
		for _, body := range funcs {
			if !callsMeasure(body) {
				continue
			}
			ast.Inspect(body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok && n != body {
					return false // its own body is judged on its own
				}
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Style" {
					return false // put on an element
				}
				measuring[c] = true
				return true
			})
		}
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
			case sel.Sel.Name == "FontSize" && !startsAtIcon(sel.X) && !onIcon[call] && !measuring[call]:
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

// The sign-in headline stands in the 0.8.x app's lines (setLines), where
// MyGo's own line was the font's ascent plus descent: 60 a line for the
// headline's 52 (leading-[1.04] at 50px), so the second line and
// everything under it sat low (aria.fm-i24e.28).
//
// The baseline is read off the frame: the lowest row of ink under a letter
// with a flat foot. Where it must be, and where the lines break, is what
// Chromium 153 draws for the same markup and stylesheet in each of these
// windows: the top of the line rounded to a pixel, then the half-leading
// and the ascent (textSize.baseline). Zoomed, that is worked out at the
// zoomed size; on a scaled display it is the unscaled row times the scale.
func TestStageHeadlinesStandInTheFrontendsLines(t *testing.T) {
	type window struct {
		w, h  int
		scale float32 // the display's
		zoom  float32 // the app's own: 1, or 1.1 after one mod+=
		lines []string
	}
	// The sign-in headline breaks after "Bring your"; the rest is its second line.
	signInTwo := []string{"Bring your", strings.TrimPrefix(signInHeadline, "Bring your ")}
	stages := []struct {
		stage    int // of stageCases
		text     string
		size     func(w float32) textSize
		weight   int
		tracking float32 // em
		windows  []window
	}{
		{0, signInHeadline, func(w float32) textSize {
			px := clampF(30, 0.039*w, 50)
			return textSize{px, 1.04 * px}
		}, 300, -0.028, []window{
			{1600, 900, 1, 1, signInTwo}, {1280, 800, 1, 1, signInTwo}, {1100, 760, 1, 1, nil}, {800, 700, 1, 1, nil},
			{622, 685, 1, 1, nil}, {420, 760, 1, 1, nil}, {360, 480, 1, 1, nil},
			{1280, 800, 2, 1, signInTwo}, {1600, 900, 1.5, 1, signInTwo}, {1600, 900, 1, 1.1, signInTwo},
		}},
	}
	halfUp := func(v float32) float32 { return float32(math.Floor(float64(v) + 0.5)) }
	for _, st := range stages {
		sc := stageCases[st.stage]
		for _, win := range st.windows {
			lines := win.lines
			if lines == nil {
				lines = []string{st.text}
			}
			t.Run(fmt.Sprintf("%s-%dx%d@%vx-zoom%v", sc.name, win.w, win.h, win.scale, win.zoom), func(t *testing.T) {
				s, tt := shellOverBackend(t, newFixture(), win.w, win.h, sc.enter)
				if win.scale != 1 {
					tt.SetScale(win.scale)
				}
				if win.zoom != 1 {
					tt.Key(ui.Cmd, ui.KeyEqual)
				}
				settle(tt)
				if got := s.zoom().applied; got != win.zoom {
					t.Fatalf("the window is zoomed %v, not %v", got, win.zoom)
				}
				shot(t, tt, fmt.Sprintf("headline-%s-%d@%vx-zoom%v", sc.name, win.w, win.scale, win.zoom))
				// The class in the page's own pixels, and the page's as the
				// tester's Find gives them: zoomed.
				css := st.size(float32(win.w) / win.zoom)
				z := textSize{css.px * win.zoom, css.line * win.zoom}
				box := found(t, tt, st.text)
				if want := float32(len(lines)) * z.line; math.Abs(float64(box.H-want)) > 0.05 {
					t.Errorf("the headline is %.2f tall: %d lines of %.2f are %.2f", box.H, len(lines), z.line, want)
				}
				width := func(text string) float32 {
					w := ui.ShapeText(text, style.Of(style.Font(fontSans), style.FontSize(css.px), style.FontWeight(style.Weight(st.weight)), style.LetterSpacing(st.tracking*css.px)), 0).Width
					return w * win.zoom
				}
				lum := func(c style.Color) float32 { return 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B) }
				ground := lum(s.k.Background)
				ink := (lum(s.k.Foreground) - ground) / 2
				img := tt.Image()
				var baselines []int
				for i, line := range lines {
					at := strings.IndexAny(line, "BTHhnm")
					if at < 0 {
						t.Fatalf("no letter with a flat foot in %q", line)
					}
					x0 := (box.X + width(line[:at])) * win.scale
					x1 := x0 + (width(line[:at+1])-width(line[:at]))*win.scale
					top := halfUp(box.Y + float32(i)*z.line)
					want := int(halfUp((top + z.baseline()) * win.scale))
					foot := -1
					for y := int(top * win.scale); y < int((top+z.line)*win.scale)+4 && y < img.Bounds().Dy(); y++ {
						for x := int(x0) + 1; x < int(x1); x++ {
							px := img.RGBAAt(x, y)
							if lum(style.Color{R: px.R, G: px.G, B: px.B})-ground > ink {
								foot = y
								break
							}
						}
					}
					if foot < 0 {
						t.Fatalf("line %d: no %q where %q would start a line at %.0f,%.0f: the headline doesn't break there", i+1, line[at:at+1], line, x0, top*win.scale)
					}
					if foot+1 != want {
						t.Errorf("line %d (%q): its baseline is on row %d, the 0.8.x app's on %d (%v under the line's top at %v)",
							i+1, line, foot+1, want, z.baseline(), top)
					}
					baselines = append(baselines, foot+1)
				}
				if len(baselines) == 2 {
					want := int(halfUp((halfUp(box.Y+z.line)+z.baseline())*win.scale) - halfUp((halfUp(box.Y)+z.baseline())*win.scale))
					if pitch := baselines[1] - baselines[0]; pitch != want {
						t.Errorf("the lines are %d apart, the 0.8.x app's %d (a line height of %.2f)", pitch, want, z.line*win.scale)
					}
				}
			})
		}
	}
}
