# Porting frontend/src to MyGo native UI

Epic aria.fm-epux. This package (`internal/window`, `cmd/aria.fm` until aria.fm-supe.8.2; in the root module, Go
1.27) draws aria.fm's whole UI with MyGo's native `ui` package
(github.com/egoist/mygo/ui): no Electron, no webview, `app.App` in-process.

The TSX this file and the comments in this package cite is the 0.8.x app's
React frontend, which is not in this tree: it is `frontend/src` at tag
`v0.8.2` (`git show v0.8.2:frontend/src/components/TrackRow.tsx`), and the
Electron shell beside it is `electron/` there.

## The one rule

**Port, don't design.** Every surface reproduces its TSX component 1:1:
geometry, spacing, colors, type sizes, breakpoints, copy, states (loading,
empty, error, disabled, hover), keyboard, right-click menus and every link.
Read the component *and* the classes it uses in `frontend/src/globals.css`
before writing a line. Where MyGo can't do what the CSS does, get as close as
it allows and write down what differs in PARITY.md — never fill a gap with
a design of your own, never drop a feature quietly.

## Reading the TSX as DIPs

- Tailwind spacing: 1 unit = 4 DIPs (`p-3` = 12, `gap-1.5` = 6).
- Text: a `text-*` class is a size **and its line height**, and the two go
  on together with `textSize.on` (`textsize.go`), never with `FontSize`:
  `textSM.on(ui.Text(c, "…"))`. Size/line in DIPs: `xs` 12/16, `sm` 14/20,
  `base` 16/24, `lg` 18/28, `xl` 20/28, `2xl` 24/32, `3xl` 30/36, `4xl`
  36/40, `6xl` 60/60. MyGo hugs the glyphs otherwise (14px text is 18
  tall), and everything stacked comes out a few pixels tight.
  `TestTextIsSizedThroughTextSize` fails on a `FontSize` anywhere else
  (an icon's is its size and stays).
  - The line is a ratio and inherits as one, in MyGo as in CSS. So
    `text-[10px]` is `text10.on(…)` / `textPx(n).on(…)`, the size alone:
    15 tall under the body's 1.5, 14.3 under a `text-sm` ancestor. Put the
    class on the element the TSX puts it on (the button, the list's body),
    not on each text inside it, or what inherits from it gets the wrong
    line.
  - `leading-*` is a `.LineHeight(ratio)` after `on` (`leading-tight`
    1.25, `snug` 1.375, `relaxed` 1.625, `leading-4` 16/size). MyGo won't
    draw a line shorter than the font's ascent plus descent, about 1.2 ×
    the size: for `leading-none`, give the line a box of its own height
    and center the text in it (the bar's RADIO label, What's New's emoji).
    The same floor is under a run in a fallback font: the line is as
    tall as the tallest run's font, so a CJK name raises a `text-sm` line
    from 20 to 22 and a `text-xs` one from 16 to 18 (a browser keeps the
    line the class gives). It is one `max` in MyGo's
    `internal/text/layout.go` (`line.Height = max(m.lineHeight,
    line.Ascent+line.Descent)`, still there in v0.8.3) and nothing an app
    can set lifts it (aria.fm-i24e.23).
    One known text is set around it: the sign-in headline
    (`leading-[1.04]`) goes through `textSize.setLines`, which breaks the
    text where the engine does and paints each line in a box of the
    class's line height, the baseline where Chromium puts it
    (aria.fm-i24e.28). It is for that headline, not a way to size text.
  - `body { letter-spacing: -0.01em }` is 0.16 DIPs on every text whatever
    its size (`bodyTracking`), inherited from the root. A `tracking-*`
    class replaces it: `.LetterSpacing(em × size)`. A `MeasureText` span
    takes `LetterSpacing: bodyTracking` to measure what is drawn.
  - The root has all of this through `s.body(…)`. An overlay
    (`ui.Overlay`, `ui.DialogBase`) is built outside the root, so its
    first element takes `s.body(…)` too.
  - Inline boxes sit in a line. A `<button>` or `.press` left inline in a
    block (no `flex` on the parent) stands on the baseline of the parent's
    line, and the line shows around it: an icon-only `.icon-press` button
    is 24 and its padding tall (`glyphInLine`, `textBase.standing(h)`), a
    `text-sm` link in a plain `<div>` has 2 above and below
    (`textBase.holding(textSM)`). A flex or grid parent has no such line.
- Radius: the theme sets `--radius: 1rem`, so **`rounded` and `rounded-lg`
  are 16**, `rounded-md` 12, `rounded-sm` 8, `rounded-xl` 20,
  `rounded-full` a pill (`rounded`, `roundMD`, `roundSM`, `roundXL`,
  `roundFull`).
- Breakpoints compare the **window** width `w`: xs 520, sm 640, md 768,
  lg 1024 (`bpXS`…`bpLG`). `md:hidden` is `if w < bpMD`.
- Colors: `s.k` holds every token (`theme.go`); `text-muted-foreground/80`
  is `withAlpha(k.mutedForeground, 0.8)`.
- Fonts: Creato Display is inherited from the root; `font-mono` is
  `.Font(fontMono)`; `tabular-nums` is `.FontFeatures("tnum")`;
  `font-light` 300, `font-medium` 500, `font-semibold`/`font-bold` 700
  (globals.css maps 600–700 to Creato's Bold cut).
- Cursor: Tailwind v4's preflight leaves a `<button>` the arrow, so a
  button or link gets **no** `Cursor(ui.CursorPointer)`. Only what the TSX
  or globals.css gives `cursor-pointer` / `cursor: pointer` shows the hand.
- `uppercase tracking-widest` = `strings.ToUpper` + `.LetterSpacing(0.1 × size)`
  (`0.1 * text10.px`).
- Icons: `icon("kebab-name")` / `solidIcon(...)` for `fill="currentColor"`,
  named in kebab case as lucide names them (`<Mic2>` → `"mic-2"`). A glyph
  not yet in `icons_gen.go`: add its name to `tools/icons.txt` and run
  `go generate` in `internal/window` (`tools/genicons.py`, pinned lucide-react).

## Where things go

A new surface goes in a file of its own and registers itself; add rather
than edit wherever you can. The file's prefix says what it is
(aria.fm-supe.8.3): `page_` for a route, `panel_` beside the pages,
`overlay_` over everything, `component_` for a part surfaces are built
from; the core files have none (doc.go lists them).

| Need | Use |
|---|---|
| A page for a route | `registerPage("album", (*Shell).albumPage)` in `init`, in a `page_` file of its own |
| A side panel (queue) | `registerPanel`, in a `panel_` file |
| A dialog / stage over everything | `registerOverlay`, in an `overlay_` file |
| A Library tab | `libraryTabs["albums"] = …` |
| Page state that survives frames | `pageState(s, r, func() *myState {…})` |
| Feature state with no route | `featureState(s, "palette", …)` |
| Backend data | `v, done, err := load(s, "album:"+id, func(b Backend) (*types.Album, error) {…})` — fetched once beside the main thread, redraws when it lands; `s.forget(key)` refetches |
| A backend call that acts | `s.do(name, failPrefix, fn)` (toasts the failure) or `s.run` |
| Saved / followed state | `s.isSaved`, `s.ensureKnown`, `s.toggleSaved`, `s.preloadSaved` (libset.go) |
| A toast | `s.toast(msg, toastInfo, "queue")` |
| A context menu | `if el.RightClicked() { s.openMenu(el, s.albumMenu(&a)) }` — the four menus are in `component_menus.go` |
| Navigation | `s.navAlbum(id)`, `s.navArtist`, `s.navPlaylist`, `s.navRadio(seed)`, `s.nav.back()` |
| A track list | `s.trackRow(c, key, &t, trackRowOpts{…}, w)` — TrackRow.tsx with every prop |
| Fixture data | methods on `*fixture`, in the `fixture_*.go` file for that area or a new one |

`shell.go`, `component_bar.go`, `component_chrome.go`, `component_trackrow.go`, `component_menu.go`, `component_menus.go`,
`libset.go`, `load.go`, `nav.go` and `themepref.go` are shared by every surface:
keep an edit there to what the change needs.

All state belongs to the main thread. Never touch `s` from a goroutine:
come back through `s.update(func(){…})`.

## Testing

Every page has a `_test.go` of its own:

```go
s, tt, calls := newTestShell(t, 1280, 800, false) // fixture, signed in, playing
s.navigate(route{kind: "album", id: "al-1"})
settle(tt)                                         // loads land, frames redraw
shot(t, tt, "album-1280")                          // $ARIA_SHOTS/album-1280.png
```

Assert texts (`tt.HasText`), clicks (`tt.Click(label)`, `tt.RightClick`),
backend calls (`next(t, calls)`), and look at screenshots at 1600, 1100,
800, 622 and 420 wide next to the TSX component. `settle` returns once
nothing has landed for a few frames' worth of wall time, so under the race
detector work can still be in flight: a state that waits on background work
is read through `settleUntil(tt, ok)` (`omarchy_test.go`), and anything the
frame compares against a time uses the tester's clock (`tt.Advance`), never
`time.Now()`. Run:

```sh
ARIA_SHOTS=/tmp/shots go test -count=1 ./...
```

`go vet ./...` and `gofmt -l .` must be clean.

## Motion

Every animation is in `motion.go` or uses its curves: CSS's timing
functions written out (`easeOut`, not `ui.EaseOut`, which is a different
curve), the page stack's clock, the press spring. Each asks `reduceMotion`
and is instant when the desktop asks for less motion, where MyGo alone
would keep fading colors. A test reads the end states after `settle` and
the motion itself with `tt.Advance`.

## Seeing your work

Don't launch the real app: it takes the single-instance lock and starts a
Connect device on the signed-in account. The fixture and the tester are how
you see your work (`go run ./cmd/aria.fm -fixture` draws canned data with
neither).
