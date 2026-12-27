package window

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
)

// The states App.tsx shows instead of the shell: SignInStage.tsx when the
// listener is signed out (aria.fm-h9f9), plus AccountBlockedPrompt, which
// covers the page rather than the window. Its CredentialStage.tsx, for a
// window with no credential for the aria-server process, has nothing to
// guard in-process (aria.fm-i24e.34).

// The sub sets the Premium expectation before someone spends a captcha and
// an emailed code discovering the block. It deliberately says nothing about
// Connect or devices.
const (
	signInHeadline = "Bring your Spotify here."
	signInSub      = "You'll need a Spotify Premium account."
	signInPrimary  = "Continue with Spotify"
	signInFine     = "Opens in your browser."
	// signInFirst is the fine print until there is a Client ID to use.
	signInFirst = "There's a one-time setup first. It takes a few minutes."
)

// signInStage is one composed surface with no app chrome, since a disabled
// shell reads as a broken app. The brand band matches the Sidebar's geometry
// exactly, so when sign-in lands the sidebar unfolds beneath a mark that has
// not moved. What follows the window's width does so in bindings: the
// gutters pixel by pixel, the headline's lines as their wrap changes
// (aria.fm-gt8g).
func (s *Shell) signInStage() {
	k := &s.k
	px := bind(s, func() float32 { return stageGutter(s.winW) })
	gutters := func(bottom float32) func() style.Edges {
		return func() style.Edges { p := px(); return style.Pad(0, p, bottom, p) }
	}
	col := chWidth(46, textBase.px)
	s.stageRoot().Children(func() {
		s.stageBand()
		mark := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Draw(s.signInMark)
		repaintOnTokens(mark, bind(s, func() [2]style.Color { return [2]style.Color{k.Mark, k.MarkDot} }))
		mark.Children(func() {
			ui.Row().Style(style.Grow(1), style.Padding(gutters(0)), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.MaxWidth(col)).Children(func() {
					// text-[clamp(30px,3.9vw,50px)] leading-[1.04], set a line
					// at a time: MyGo's own line is taller than the leading
					// (setLines). Its lines are made again only when the
					// size, the wrap or the ink changes.
					ui.DynamicOn(s.headlineSetting(col), func(h headlineSet) {
						headline := ui.Span{Style: style.Of(style.Font(fontFor(h.size)), style.FontWeight(300), style.LetterSpacing(-0.028*h.size), style.TextColor(h.ink))}
						textSize{h.size, 1.04 * h.size}.setLines(signInHeadline, h.wrap, headline).Style(style.Margin(0, 0, 18, 0))
					})
					textPx(15).on(ui.Text(signInSub)).Style(style.LineHeight(1.55), style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
						style.MaxWidth(chWidth(44, 15)), style.Margin(0, 0, 30, 0))
					// inline-flex: the button hugs its label rather than
					// taking the column's width.
					busy := s.when(func() bool { return s.conn.busy })
					b := ui.ButtonBase().Key("sign-in").Label(signInPrimary).Disabled(busy).DimDisabled(false)
					b.OnClick(s.act(s.startSignIn))
					b.Style(style.Height(bandH), style.Padding(0, 20, 0, 18), style.Radius(roundFull), style.AlignSelf(style.Start),
						s.chromeFill(func() style.Color { return k.Primary }, func() style.Color { return k.PrimaryHover }),
						style.Opacity(bind(s, func() float32 { return dim(s.conn.busy, 0.4) }))).Children(func() {
						ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Icon(icon("log-in")).Style(style.FontSize(15), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
							textSM.on(ui.Text(signInPrimary)).Style(style.FontWeight(500), style.LetterSpacing(-0.01*textSM.px), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
						})
					})
					textXS.on(ui.Text(s.text(func() string {
						if clientIDSetup(s).saved == "" {
							return signInFirst
						}
						return signInFine
					}))).Style(style.LineHeight(1.5), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })), style.MaxWidth(chWidth(42, textXS.px)), style.Margin(16, 0, 0, 0))
					s.clientIDLink()
					s.signInFault(bind(s, func() float32 { return min(col, s.winW-2*stageGutter(s.winW)) }))
				})
			})
		})
		ui.Row().Style(style.NoShrink(true), style.Padding(gutters(22)), style.Align(style.Center)).Children(func() {
			textPx(11.5).on(ui.Text(s.text(func() string { return s.acct.version }))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.55) })))
		})
	})
}

// stageGutter is the stage's px: clamp(32px, 10vw, 132px).
func stageGutter(w float32) float32 { return clampF(32, 0.10*w, 132) }

// headlineSet is what the headline's lines are set from: its size, the
// width it wraps at and its ink.
type headlineSet struct {
	size, wrap float32
	ink        style.Color
}

// headlineSetting follows the window's width and the theme into the headline's
// setting, measuring the balanced wrap only when the width or the column
// changes, not on every revision.
func (s *Shell) headlineSetting(col float32) func() headlineSet {
	var lastW float32 = -1
	var last headlineSet
	return bind(s, func() headlineSet {
		w := s.winW
		if w != lastW {
			lastW = w
			size := clampF(30, 0.039*w, 50)
			measured := ui.Span{Text: signInHeadline, Style: style.Of(style.Font(fontFor(size)), style.FontSize(size), style.FontWeight(300), style.LetterSpacing(-0.028*size))}
			// text-balance: wrapped, the lines come out near equal.
			last.size, last.wrap = size, balancedWidth(min(col, w-2*stageGutter(w)), measured)
		}
		last.ink = s.k.Foreground
		return last
	})
}

// repaintOnTokens repaints el, whose Draw paints in the tokens, when the
// colors key reads change: a Draw reads them as it paints and follows
// nothing.
func repaintOnTokens[K comparable](el ui.Element, key func() K) {
	made := false
	ui.Watch(key, func(K, K) {
		if made {
			el.Repaint()
		}
		made = true
	})
}

// stageBand is the Sidebar's exact band geometry, darwin inset included,
// minus its bottom border, which here would draw a rule across the whole
// window.
func (s *Shell) stageBand() {
	k := &s.k
	s.brandBand(ui.Row().Style(style.NoShrink(true), style.Align(style.Center)), 16, func() bool { return true }).Children(func() {
		ui.Row().Children(func() {
			textXL.on(ui.Text("aria")).Style(style.Font(fontWordmark), style.LetterSpacing(-0.5))
			textXL.on(ui.Text(".fm")).Style(style.Font(fontWordmark), style.LetterSpacing(-0.5), style.TextColor(s.color(func() style.Color { return k.Primary })))
		})
	})
}

// stageRoot is the stage's own window: the background, and .signin-light
// painted into it.
//
// The light is a decoration the pointer passes through, which Draw gives —
// it paints after the background and before the children, and makes no
// target of its own, as CSS's pointer-events: none does.
func (s *Shell) stageRoot() ui.Element {
	k := &s.k
	root := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip),
		style.Background(s.color(func() style.Color { return k.Background })), style.TextColor(s.color(func() style.Color { return k.Foreground }))).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Image(signInLightMap(k, r.W, r.H), r, ui.FillBox)
		})
	repaintOnTokens(root, bind(s, func() [2]style.Color { return [2]style.Color{k.Background, k.Primary} }))
	return root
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
func signInLightMap(k *theme.Tokens, w, h float32) *ui.Bitmap {
	// The palette is part of the key: the layers are painted in its
	// background and primary, so another theme at the same size is another
	// bitmap (aria.fm-i24e.19.30).
	bg, glow := k.Background, k.Primary
	key := fmt.Sprintf("%d-%d-%02x%02x%02x%02x-%02x%02x%02x%02x", int(w), int(h),
		bg.R, bg.G, bg.B, bg.A, glow.R, glow.G, glow.B, glow.A)
	if key == signInLightKey {
		return signInLight
	}
	layers := []lightLayer{
		// The vignette is the bottom layer, as CSS paints a
		// background-image list back to front: transparent out to 26%,
		// then the background closing in, under both glows.
		{0.42, 0.46, 1100, 860, k.Background, 0, 0.86, 0.26, 1},
		{0.16, 0.74, 760, 520, k.Primary, 0.04, 0, 0, 0.74},
		{0.60, 0.62, 620, 480, k.Primary, 0.08, 0, 0, 0.68},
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
	color            style.Color
	alphaFrom, alpha float32
	from, to         float32
}

// signInMark places the monogram as ground, not a second object, and as
// another decoration the pointer passes through. Transform percentages
// resolve against its OWN box: X, dotShift moves ink but not the SVG box
// (95 × 0.264630 = 25.14 of a 256 viewBox = 9.82% of the rendered width);
// Y is anchored to the bottom so the crop holds at every aspect ratio.
func (s *Shell) signInMark(p *ui.Painter, r ui.Rect) {
	size := min(0.56*r.W, 690)
	p.Image(monogram(s.k.Mark, s.k.MarkDot, 95), ui.Rect{
		X: r.X + r.W - 0.01*r.W + 0.0982*size - size,
		Y: r.Y + r.H + 0.31*size - size,
		W: size, H: size,
	}, ui.FillBox)
}

// The three things the root can be.
const (
	stageSignIn     = "sign-in"
	stageTurnedAway = "turned-away"
	stageApp        = "app"
)

func (s *Shell) stage() string {
	switch {
	case !s.acct.signedIn:
		return stageSignIn
	case s.acct.session == sessionNotRegistered:
		return stageTurnedAway
	}
	return stageApp
}

// turnedAwayStage is for an account the Client ID in use doesn't let in
// (aria.fm-gq6v). The service has said yes to the sign-in and then no to
// everything else, so to the listener they aren't signed in: it is the
// sign-in stage's ground, with the setup and another account as the ways on
// and nothing to sign out of.
func (s *Shell) turnedAwayStage() {
	s.loadClientID()
	s.stageRoot().Children(func() {
		s.stageBand()
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			// Whose registration turned the account away decides what to do
			// about it.
			ui.DynamicOn(bind(s, func() bool { return clientIDSetup(s).saved != "" }), func(own bool) {
				title, hint := "One more step before you can sign in",
					"Spotify lets only a few accounts use aria.fm's own registration, and this isn't one of them. You can register aria.fm yourself in a few minutes. It's free with Premium."
				if own {
					title, hint = "This account isn't on your Client ID",
						"Your Client ID belongs to a different Spotify account. Sign in with the account that made it, or add this one to your app in Spotify's dashboard, under User Management."
				}
				s.stagePrompt(title, hint, func() {
					no := func() bool { return false }
					s.primaryButton("turned-away-setup", "Set it up", textSM, roundFull, no).OnClick(s.act(s.openClientID))
					b := ui.ButtonBase().Key("turned-away-other").Style(style.Padding(6, 12, 6, 12)).Label("Use a different account").Disabled(s.when(func() bool { return s.conn.busy }))
					b.Style(s.inkHover(func() style.Color { return theme.WithAlpha(s.k.MutedForeground, 0.9) }, func() style.Color { return s.k.Foreground }))
					b.OnClick(s.act(s.signOut)).Children(func() { textSM.on(ui.Text("Use a different account")) })
				})
			})
		})
	})
}

// stagePrompt is EmptyState.tsx's geometry: what stopped, why, and what to
// do about it.
func (s *Shell) stagePrompt(title, hint string, actions func()) {
	k := &s.k
	ui.Column().Style(style.Padding(64, 24, 64, 24), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Icon(thinIcon("alert-triangle", 1.25)).Style(style.FontSize(48), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
		textSM.on(ui.Text(title)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) })), style.TextAlign(style.Center))
		textXS.on(ui.Text(hint)).Style(style.LineHeight(1.625), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })), style.MaxWidth(384), style.TextAlign(style.Center))
		actions()
	})
}

// accountBlocked is App.tsx's AccountBlockedPrompt for a Free account, which
// librespot can't play for, and for a Client ID whose owner has no Premium
// (aria.fm-gwa7): the full-pane terminal state from the pre-flight gate, with
// another try for who has since upgraded, and sign out. Its other case, an
// account the Client ID doesn't let in, is turnedAwayStage.
func (s *Shell) accountBlocked() {
	k := &s.k
	// App.tsx's hint says "so aria can't stream"; the product is aria.fm in
	// everything a listener reads (aria.fm-i24e.19.50).
	const title = "aria.fm needs Spotify Premium"
	const free = "This Spotify account is on the Free plan. Playback runs through Spotify's device protocol, which is Premium-only — so aria.fm can't stream on a Free account. Sign in with a Premium account to continue."
	const owner = "Spotify is turning aria.fm away, because the account that made your Client ID doesn't have Premium. If you just upgraded, it can take Spotify a few hours to notice."
	hint := free
	if s.acct.session == sessionOwnerNotPremium {
		hint = owner
	}
	// Centered in the pane it covers.
	ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(s.color(func() style.Color { return k.Background })), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		s.stagePrompt(title, hint, func() {
			s.primaryButton("blocked-again", "Try again", textSM, roundMD, func() bool { return s.conn.busy }).OnClick(s.act(s.retryConnect))
			b := ui.ButtonBase().Key("blocked-sign-out").Label("Sign out").Disabled(s.when(func() bool { return s.conn.busy })).DimDisabled(false)
			b.OnClick(s.act(func() {
				s.confirmSignOut = true
			}))
			b.Style(style.Padding(8, 16, 8, 16), style.Radius(roundMD), style.Margin(4, 0, 0, 0),
				s.chromeFill(func() style.Color { return k.Secondary }, func() style.Color { return theme.WithAlpha(k.Secondary, 0.8) }),
				style.Opacity(bind(s, func() float32 { return dim(s.conn.busy, 0.4) }))).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Icon(icon("log-out")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return k.Foreground })))
					textSM.on(ui.Text("Sign out")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
				})
			})
		})
	})
}

// The terminal account states the pre-flight gate reports (aria.fm-i31,
// aria.fm-089, aria.fm-gwa7); reconnecting by itself can't fix any.
const (
	sessionPremiumRequired = "premium-required"
	sessionNotRegistered   = "not-registered"
	sessionOwnerNotPremium = "owner-not-premium"
)

// blockedState is App.tsx's: the narrowed session state the prompt covers
// the pane for, or "" when nothing does.
func (s *Shell) blockedState() string {
	switch s.acct.session {
	case sessionPremiumRequired, sessionNotRegistered, sessionOwnerNotPremium:
		return s.acct.session
	}
	return ""
}

// signIn and signOut are App.tsx's handleSignIn and handleSignOut.
//
// A sign-in that fails says why on the stage it was asked from, not in a
// toast over it (aria.fm-0hrx.23): the line stands until the next sign-in
// starts.
// startSignIn is Continue with Spotify. Almost no account can use aria.fm's
// own registration, so without a Client ID it starts at the setup: signing in
// first meant two consents to be turned away, and the same two again after
// (aria.fm-gq6v).
func (s *Shell) startSignIn() {
	if clientIDSetup(s).saved != "" {
		s.signIn()
		return
	}
	// Or none that the stage has heard of yet.
	background(func() {
		id := s.b.OwnClientID()
		s.update(func() {
			clientIDSetup(s).saved = id
			switch {
			case s.conn.busy:
			case id == "":
				s.openClientID()
			default:
				s.signIn()
			}
		})
	})
}

// signIn signs in with the Client ID in use.
func (s *Shell) signIn() {
	s.conn.busy, s.conn.signInFault = true, nil
	clientIDSetup(s).done = 0
	epoch := s.epoch
	background(func() {
		err := s.b.SignIn()
		if err != nil {
			logQuiet("sign-in", err)
		}
		s.update(func() {
			s.conn.busy = false
			switch {
			case err == nil:
				s.acct.signedIn = true
			case errors.Is(err, app.ErrSignInCanceled):
			case errors.Is(err, app.ErrNotRegistered), errors.Is(err, app.ErrNeedsPremium):
				s.openClientID()
				clientIDSetup(s).fault = err
			case s.epoch == epoch:
				s.conn.signInFault = err
			}
		})
	})
}

func (s *Shell) signOut() {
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
func monogram(letter, dot style.Color, dotShift float32) *ui.SVG {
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
func chWidth(n int, size float32) float32 {
	return ui.ShapeText(strings.Repeat("0", n), style.Of(style.Font(fontFor(size)), style.FontSize(size)), 0).Width
}

// clampF is CSS's clamp().
func clampF(lo, v, hi float32) float32 { return min(max(v, lo), hi) }

// balancedWidth is CSS's text-wrap: balance for text set as spans in avail
// DIPs: the narrowest width that wraps it into no more lines than avail
// does, so the lines come out near equal rather than a full one and an
// orphan. Text that fits on one line keeps avail. The spans carry their
// own font and size.
//
// Whether it fits is its own measure against avail, as CSS decides it. The
// engine's line breaker allows a line a little past its measure (a 460.86
// headline still sets on one line at 459.5), so asking it at avail would
// call a headline that is a pixel too wide a fit (aria.fm-i24e.19.50).
func balancedWidth(avail float32, spans ...ui.Span) float32 {
	measure := func(width float32) (w, h float32) {
		l := ui.ShapeRichText(spans, style.Of(), width)
		return l.Width, l.Height
	}
	natural, one := measure(0)
	if natural <= avail {
		return avail
	}
	// The height it wraps to at avail: asked a little under, until the
	// breaker agrees that it wraps.
	wrapAt := avail
	_, h := measure(wrapAt)
	for i := 0; h <= one && i < 16; i++ {
		wrapAt -= 0.5
		_, h = measure(wrapAt)
	}
	if h <= one {
		return avail
	}
	lo, hi := float32(0), wrapAt
	for hi-lo > 0.5 {
		mid := (lo + hi) / 2
		if _, mh := measure(mid); mh <= h {
			hi = mid
		} else {
			lo = mid
		}
	}
	return min(avail, hi+1)
}
