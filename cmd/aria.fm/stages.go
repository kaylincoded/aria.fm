package main

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The states App.tsx shows instead of the shell: SignInStage.tsx when the
// listener is signed out (aria.fm-h9f9) and CredentialStage.tsx when this
// window holds no credential for aria.fm's service (aria.fm-hl3n.6), plus
// AccountBlockedPrompt, which covers the page rather than the window.

// stage draws the signed-out or credential-less window and reports that it
// took it. Toasts live above App, so the caller still draws them.
func (s *shell) stage(c *ui.Context, w float32) bool {
	switch {
	case s.conn.unauthorized:
		s.credentialStage(c, w)
	case !s.acct.signedIn:
		s.signInStage(c, w)
	default:
		return false
	}
	return true
}

// The sub sets the Premium expectation before someone spends a captcha and
// an emailed code discovering the block. It deliberately says nothing about
// Connect or devices.
const (
	signInHeadline = "Bring your Spotify here."
	signInSub      = "You'll need a Spotify Premium account."
	signInPrimary  = "Continue with Spotify"
	signInFine     = "Opens in your browser."
)

// signInStage is one composed surface with no app chrome, since a disabled
// shell reads as a broken app. The brand band matches the Sidebar's geometry
// exactly, so when sign-in lands the sidebar unfolds beneath a mark that has
// not moved.
func (s *shell) signInStage(c *ui.Context, w float32) {
	k := &s.k
	px := clampF(32, 0.10*w, 132)
	s.stageRoot(c).Children(func() {
		s.stageBand(c)
		ui.Column(c).Grow(1).MinHeight(0).Clip().Draw(s.signInMark).Children(func() {
			ui.Row(c).Grow(1).PaddingX(px).AlignItems(ui.Center).Children(func() {
				col := chWidth(c, 46, textBase.px)
				ui.Column(c).MaxWidth(col).Children(func() {
					// text-[clamp(30px,3.9vw,50px)] leading-[1.04], set a line
					// at a time: MyGo's own line is taller than the leading
					// (setLines).
					size := clampF(30, 0.039*w, 50)
					headline := ui.Span{Font: fontSans, Weight: 300, LetterSpacing: -0.028 * size, Color: k.foreground}
					measured := headline
					measured.Text, measured.Size = signInHeadline, size
					// text-balance: wrapped, the lines come out near equal.
					balanced := balancedWidth(c, min(col, w-2*px), measured)
					textSize{size, 1.04 * size}.setLines(c, signInHeadline, balanced, headline).Margin(0, 0, 18, 0)
					textPx(15).on(ui.Text(c, signInSub)).LineHeight(1.55).TextColor(k.mutedForeground).
						MaxWidth(chWidth(c, 44, 15)).Margin(0, 0, 30, 0)
					// inline-flex: the button hugs its label rather than
					// taking the column's width.
					b := ui.ButtonBase(c.Key("sign-in")).Height(bandH).Padding(0, 20, 0, 18).Radius(roundFull).
						AlignSelf(ui.Start).Label(signInPrimary).Disabled(s.conn.busy)
					bg := k.primary
					if b.Hovered() {
						bg = k.primaryHover
					}
					if b.Clicked() {
						s.signIn()
					}
					b.Background(bg).Opacity(dim(s.conn.busy, 0.4)).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icon("log-in")).FontSize(15).TextColor(k.primaryFg)
							textSM.on(ui.Text(c, signInPrimary)).FontWeight(500).
								LetterSpacing(-0.01 * textSM.px).TextColor(k.primaryFg)
						})
					})
					textXS.on(ui.Text(c, signInFine)).LineHeight(1.5).
						TextColor(withAlpha(k.mutedForeground, 0.7)).MaxWidth(chWidth(c, 42, textXS.px)).Margin(16, 0, 0, 0)
				})
			})
		})
		ui.Row(c).Shrink(0).Padding(0, px, 22, px).AlignItems(ui.Center).Children(func() {
			textPx(11.5).on(ui.Text(c, s.acct.version)).TextColor(withAlpha(k.mutedForeground, 0.55))
		})
	})
}

// credentialStage is shown instead of everything else when this window has
// no valid credential for aria.fm's background service: every call would be
// refused, so the sign-in button couldn't work. No button — nothing in this
// window can fix it.
func (s *shell) credentialStage(c *ui.Context, w float32) {
	k := &s.k
	const px, col = 48, 576 // px-12, max-w-xl
	s.stageRoot(c).Children(func() {
		s.stageBand(c)
		ui.Column(c).Grow(1).PaddingX(px).Justify(ui.Center).Children(func() {
			ui.Column(c).MaxWidth(col).Children(func() {
				// text-3xl is 30 in a 36px line, a pixel under MyGo's own
				// (setLines).
				text3XL.setLines(c, "This window isn't connected to aria.fm.", min(col, w-2*px),
					ui.Span{Font: fontSans, Weight: 400, LetterSpacing: -0.025 * text3XL.px, Color: k.foreground})
				textBase.on(ui.Text(c, "Open aria.fm from the app. If you started its server yourself, use the link it printed.")).TextColor(k.mutedForeground).Margin(16, 0, 0, 0)
			})
		})
	})
}

// stageBand is the Sidebar's exact band geometry, darwin inset included,
// minus its bottom border, which here would draw a rule across the whole
// window.
func (s *shell) stageBand(c *ui.Context) {
	k := &s.k
	s.brandBand(ui.Row(c).Shrink(0).AlignItems(ui.Center), 16, true).Children(func() {
		ui.Row(c).Children(func() {
			textXL.on(ui.Text(c, "aria").Font(fontWordmark)).LetterSpacing(-0.5)
			textXL.on(ui.Text(c, ".fm").Font(fontWordmark)).LetterSpacing(-0.5).TextColor(k.primary)
		})
	})
}

// stageRoot is the stage's own window: the background, and .signin-light
// painted into it. Both stages share it.
//
// The light is a decoration the pointer passes through, which Draw gives —
// it paints after the background and before the children, and makes no
// target of its own, as CSS's pointer-events: none does.
func (s *shell) stageRoot(c *ui.Context) ui.Element {
	k := &s.k
	return ui.Column(c).Grow(1).MinHeight(0).Clip().Background(k.background).TextColor(k.foreground).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Image(signInLightMap(k, r.W, r.H), r, ui.FillBox)
		})
}

// signInLightMap is globals.css's .signin-light: the stage's one light
// source. A low, wide ellipse behind the invitation plus a faint
// counter-light at the lower left, then a vignette that closes the corners
// so the emptiness reads as depth rather than as unfinished layout.
// Deliberately weak: any brighter and it stops being light and becomes a
// pink gradient wash.
//
// MyGo draws no radial gradient, let alone an elliptical one, so the three
// layers are composited once into a bitmap the size of the stage
// (aria.fm-epux.8).
//
// The light is worked out on a grid an eighth as fine, where a wash this
// smooth loses nothing, and over the stage's own opaque ground: the
// vignette is the ground's color under the glows, and painted over the
// ground it is the ground again, exactly. Each pixel of the bitmap is then
// read off that grid and dithered on its own, as a browser dithers a
// gradient: the glows peak at 8% alpha, some twenty 8-bit levels across the
// whole stage, which ring undithered. Dithered on the coarse grid and
// stretched, as this was, every dither cell is 8 pixels across and shows
// as a mottle on a ground that isn't black (aria.fm-i24e.23).
func signInLightMap(k *tokens, w, h float32) *ui.Bitmap {
	// The palette is part of the key: the layers are painted in its
	// background and primary, so another theme at the same size is another
	// bitmap (aria.fm-i24e.19.30).
	bg, glow := k.background, k.primary
	key := fmt.Sprintf("%d-%d-%02x%02x%02x%02x-%02x%02x%02x%02x", int(w), int(h),
		bg.R, bg.G, bg.B, bg.A, glow.R, glow.G, glow.B, glow.A)
	if key == signInLightKey {
		return signInLight
	}
	layers := []lightLayer{
		// The vignette is the bottom layer, as CSS paints a
		// background-image list back to front: transparent out to 26%,
		// then the background closing in, under both glows.
		{0.42, 0.46, 1100, 860, k.background, 0, 0.86, 0.26, 1},
		{0.16, 0.74, 760, 520, k.primary, 0.04, 0, 0, 0.74},
		{0.60, 0.62, 620, 480, k.primary, 0.08, 0, 0, 0.68},
	}
	// The light at the grid's nodes, every cell-th CSS pixel and one row
	// and column past the stage's edge, in 8-bit levels not yet rounded.
	const cell = 8
	nx, ny := max(int(w), 1), max(int(h), 1)
	gx, gy := nx/cell+2, ny/cell+2
	grid := make([][3]float32, gx*gy)
	for j := range gy {
		for i := range gx {
			x, y := float32(i*cell), float32(j*cell)
			at := [3]float32{float32(bg.R), float32(bg.G), float32(bg.B)}
			for _, l := range layers {
				t := float32(math.Hypot(float64((x-l.cx*w)/l.rx), float64((y-l.cy*h)/l.ry)))
				a := l.alphaFrom + (l.alpha-l.alphaFrom)*clampF(0, (t-l.from)/(l.to-l.from), 1)
				if a <= 0 {
					continue
				}
				// Source over an opaque destination, as a step from one
				// toward the other: a layer of the ground's own color
				// leaves it what it was to the last bit.
				for ch, v := range [3]float32{float32(l.color.R), float32(l.color.G), float32(l.color.B)} {
					at[ch] += (v - at[ch]) * a
				}
			}
			grid[j*gx+i] = at
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, nx, ny))
	// A pixel row is read between the two rows of nodes it lies in, and
	// then each of its pixels between two of those. The rows share
	// nothing, so they are split among the processors: the map is made
	// again for every size a resize passes through, and a large window is
	// millions of pixels.
	rows := func(from, to int) {
		row := make([][3]float32, gx)
		for py := from; py < to; py++ {
			fy := (float32(py) + 0.5) / cell
			j := int(fy)
			ty := fy - float32(j)
			above, below := grid[j*gx:(j+1)*gx], grid[(j+1)*gx:(j+2)*gx]
			for i := range row {
				for ch := range 3 {
					row[i][ch] = above[i][ch] + (below[i][ch]-above[i][ch])*ty
				}
			}
			out := img.Pix[py*img.Stride : py*img.Stride+nx*4]
			for px := range nx {
				fx := (float32(px) + 0.5) / cell
				i := int(fx)
				tx := fx - float32(i)
				left, right := &row[i], &row[i+1]
				// Ordered dither, a pixel to a cell.
				n := bayer4[py&3][px&3]
				o := out[px*4 : px*4+4 : px*4+4]
				for ch := range 3 {
					o[ch] = uint8(min(max(left[ch]+(right[ch]-left[ch])*tx, 0), 255) + n)
				}
				o[3] = 255
			}
		}
	}
	bands := min(runtime.GOMAXPROCS(0), 8, ny)
	var wg sync.WaitGroup
	for b := range bands {
		wg.Go(func() { rows(ny*b/bands, ny*(b+1)/bands) })
	}
	wg.Wait()
	signInLight, signInLightKey = ui.NewBitmap(img), key
	return signInLight
}

// One stage shows at a time, so one bitmap is kept rather than a map that
// would grow with every width a drag-resize passes through.
var (
	signInLight    *ui.Bitmap
	signInLightKey string
)

// bayer4 is the 4×4 ordered-dither threshold matrix, as fractions of a
// level: the middles of sixteen equal steps, so that a value already on a
// level stays on it.
var bayer4 = [4][4]float32{
	{0.03125, 0.53125, 0.15625, 0.65625},
	{0.78125, 0.28125, 0.90625, 0.40625},
	{0.21875, 0.71875, 0.09375, 0.59375},
	{0.96875, 0.46875, 0.84375, 0.34375},
}

// lightLayer is one background-image layer of .signin-light: an ellipse of
// radii rx and ry about a point given in fractions of the stage, its color
// running from alphaFrom at from to alpha at to along the normalized
// elliptical distance, as CSS interpolates between two stops.
type lightLayer struct {
	cx, cy, rx, ry   float32
	color            ui.Color
	alphaFrom, alpha float32
	from, to         float32
}

// signInMark places the monogram as ground, not a second object, and as
// another decoration the pointer passes through. Transform percentages
// resolve against its OWN box: X, dotShift moves ink but not the SVG box
// (95 × 0.264630 = 25.14 of a 256 viewBox = 9.82% of the rendered width);
// Y is anchored to the bottom so the crop holds at every aspect ratio.
func (s *shell) signInMark(p *ui.Painter, r ui.Rect) {
	size := min(0.56*r.W, 690)
	p.Image(monogram(s.k.mark, s.k.markDot, 95), ui.Rect{
		X: r.X + r.W - 0.01*r.W + 0.0982*size - size,
		Y: r.Y + r.H + 0.31*size - size,
		W: size, H: size,
	}, ui.FillBox)
}

// accountBlocked is App.tsx's AccountBlockedPrompt: the full-pane terminal
// state from the pre-flight gate, a Free account (librespot needs Premium)
// or one missing from the Spotify app allowlist. Sign out is the only way
// forward.
func (s *shell) accountBlocked(c *ui.Context, state string) {
	k := &s.k
	// App.tsx's hint says "so aria can't stream"; the product is aria.fm in
	// everything a listener reads (aria.fm-i24e.19.50).
	title, hint := "aria.fm needs Spotify Premium",
		"This Spotify account is on the Free plan. Playback runs through Spotify's device protocol, which is Premium-only — so aria.fm can't stream on a Free account. Sign in with a Premium account to continue."
	if state != string(sessionPremiumRequired) {
		title, hint = "This account isn't set up for aria.fm yet",
			"aria.fm is in Spotify's limited-access mode, so each account has to be added to its allowlist first. Ask the maintainer to add your Spotify account, then sign in again."
	}
	// EmptyState.tsx's geometry, centered in the pane it covers.
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(k.background).
		Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Padding(64, 24, 64, 24).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, thinIcon("alert-triangle", 1.25)).FontSize(48).TextColor(withAlpha(k.mutedForeground, 0.4))
			textSM.on(ui.Text(c, title)).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
			textXS.on(ui.Text(c, hint)).LineHeight(1.625).TextColor(withAlpha(k.mutedForeground, 0.6)).
				MaxWidth(384).TextAlign(ui.Center)
			b := ui.ButtonBase(c.Key("blocked-sign-out")).PaddingX(16).PaddingY(8).Radius(roundMD).
				Label("Sign out").Disabled(s.conn.busy).Margin(4, 0, 0, 0)
			bg := k.secondary
			if b.Hovered() {
				bg = withAlpha(k.secondary, 0.8)
			}
			if b.Clicked() {
				s.confirmSignOut = true
			}
			b.Background(bg).Opacity(dim(s.conn.busy, 0.4)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon("log-out")).FontSize(14).TextColor(k.foreground)
					textSM.on(ui.Text(c, "Sign out")).TextColor(k.foreground)
				})
			})
		})
	})
}

// The two terminal account states the pre-flight gate reports
// (aria.fm-i31, aria.fm-089); reconnecting can't fix either.
const (
	sessionPremiumRequired = "premium-required"
	sessionNotRegistered   = "not-registered"
)

// blockedState is App.tsx's: the narrowed session state the prompt covers
// the pane for, or "" when nothing does.
func (s *shell) blockedState() string {
	switch s.acct.session {
	case sessionPremiumRequired, sessionNotRegistered:
		return s.acct.session
	}
	return ""
}

// signIn and signOut are App.tsx's handleSignIn and handleSignOut.
func (s *shell) signIn() {
	s.runBusy("sign-in", func() error {
		err := s.b.SignIn()
		if err == nil {
			s.update(func() { s.acct.signedIn = true })
		}
		return err
	})
}

func (s *shell) signOut() {
	s.runBusy("sign-out", func() error {
		err := s.b.SignOut()
		if err == nil {
			s.update(func() {
				s.acct.signedIn = false
				s.st = nowPlaying{volume: s.st.volume}
			})
		}
		return err
	})
}

// monogram is Monogram.tsx: the app icon's "a." (electron/build/
// aria-monogram.svg), inlined so it takes theme colors and needs no fetch.
// Painter.Image colors an SVG's currentColor from the theme rather than
// from the element, so both colors are baked in here instead. dotShift tracks the dot in by that many glyph units for
// large renderings (aria.fm-h9f9): optical spacing doesn't scale, and the
// gap that reads as a period at 20px reads as two objects at 600px.
func monogram(letter, dot ui.Color, dotShift float32) *ui.SVG {
	key := fmt.Sprintf("%02x%02x%02x-%02x%02x%02x@%g", letter.R, letter.G, letter.B, dot.R, dot.G, dot.B, dotShift)
	if svg, ok := monograms[key]; ok {
		return svg
	}
	shift := ""
	if dotShift != 0 {
		shift = fmt.Sprintf(` transform="translate(%g 0)"`, -dotShift)
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">` +
		`<g transform="translate(23.667 190.982) scale(0.264630)">` +
		fmt.Sprintf(`<path fill="#%02x%02x%02x" d="`, letter.R, letter.G, letter.B) + monogramLetter + `"/>` +
		fmt.Sprintf(`<path fill="#%02x%02x%02x"%s d="`, dot.R, dot.G, dot.B, shift) + monogramDot + `"/>` +
		`</g></svg>`))
	monograms[key] = svg
	return svg
}

var monograms = map[string]*ui.SVG{}

const (
	monogramLetter = "M283 -480Q381 -480 440 -399Q440 -398 441 -396Q441 -396 441 -396Q441 -415 441 -474Q442 -474 443 -476Q459 -476 510 -476Q510 -475 512 -474Q512 -356 512 -1Q511 -1 510 0Q493 0 443 0Q442 0 441 -1Q441 -21 441 -79Q441 -79 441 -79Q387 4 278 4Q278 4 278 4Q278 4 277 4Q180 4 107 -73Q46 -147 46 -235Q46 -237 46 -240Q46 -335 113 -408Q184 -480 283 -480ZM116 -240Q116 -239 116 -237Q116 -153 183 -99Q225 -66 276 -66Q385 -66 427 -172Q437 -204 437 -235Q437 -238 437 -245Q437 -289 410 -336Q363 -409 284 -409Q179 -409 131 -309Q116 -273 116 -240Z"
	monogramDot    = "M691.52 -100Q691.52 -100 692.52 -100Q714.52 -100 730.52 -83Q742.52 -68 742.52 -52Q742.52 -51 742.52 -49Q742.52 -28 723.52 -12Q709.52 0 691.52 0Q672.52 0 657.52 -14Q642.52 -30 642.52 -48Q642.52 -49 642.52 -52Q642.52 -71 658.52 -87Q673.52 -100 691.52 -100Z"
)

// chWidth is CSS's ch unit: n times the advance of "0" in the app's sans at
// that size, which the stage's max-w-[46ch] and its siblings measure with.
func chWidth(c *ui.Context, n int, size float32) float32 {
	w, _ := c.MeasureText(0, ui.Span{Text: strings.Repeat("0", n), Font: fontSans, Size: size})
	return w
}

// clampF is CSS's clamp().
func clampF(lo, v, hi float32) float32 { return min(max(v, lo), hi) }

// balancedWidth is CSS's text-wrap: balance for text set as spans in avail
// DIPs: the narrowest width that wraps it into no more lines than avail
// does, so the lines come out near equal rather than a full one and an
// orphan. Text that fits on one line keeps avail.
//
// Whether it fits is its own measure against avail, as CSS decides it. The
// engine's line breaker allows a line a little past its measure (a 460.86
// headline still sets on one line at 459.5), so asking it at avail would
// call a headline that is a pixel too wide a fit (aria.fm-i24e.19.50).
func balancedWidth(c *ui.Context, avail float32, spans ...ui.Span) float32 {
	natural, one := c.MeasureText(0, spans...)
	if natural <= avail {
		return avail
	}
	// The height it wraps to at avail: asked a little under, until the
	// breaker agrees that it wraps.
	wrapAt := avail
	_, h := c.MeasureText(wrapAt, spans...)
	for i := 0; h <= one && i < 16; i++ {
		wrapAt -= 0.5
		_, h = c.MeasureText(wrapAt, spans...)
	}
	if h <= one {
		return avail
	}
	lo, hi := float32(0), wrapAt
	for hi-lo > 0.5 {
		mid := (lo + hi) / 2
		if _, mh := c.MeasureText(mid, spans...); mh <= h {
			hi = mid
		} else {
			lo = mid
		}
	}
	return min(avail, hi+1)
}
