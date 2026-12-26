# Porting frontend/src to MyGo native UI

Epic aria.fm-epux, moved to MyGo 1.0 under aria.fm-gt8g. This package
(`internal/window`, `cmd/aria.fm` until aria.fm-supe.8.2; in the root
module) draws aria.fm's whole UI with MyGo's native `ui` package
(github.com/egoist/mygo/ui, v1.0.0-beta.16): no Electron, no webview,
`app.App` in-process.

The TSX this file and the comments in this package cite is the 0.8.x app's
React frontend, which is not in this tree: it is `frontend/src` at tag
`v0.8.2` (`git show v0.8.2:frontend/src/components/TrackRow.tsx`), and the
Electron shell beside it is `electron/` there.

MyGo's own guide is in the module: `$(go env
GOMODCACHE)/github.com/egoist/mygo@v1.0.0-beta.16/docs/ui/` (`views.md`,
`data.md`, `testing.md`, `migration.md`). Read `views.md` before your first
view.

## The one rule

**Port, don't design.** Every surface reproduces its TSX component 1:1:
geometry, spacing, colors, type sizes, breakpoints, copy, states (loading,
empty, error, disabled, hover), keyboard, right-click menus and every link.
Read the component *and* the classes it uses in `frontend/src/globals.css`
before writing a line. Where MyGo can't do what the CSS does, get as close as
it allows and write down what differs in PARITY.md — never fill a gap with
a design of your own, never drop a feature quietly.

The same holds for a change to how a screen is built: it changes how, never
what the screen shows or does. A deliberate change of behavior gets a
PARITY.md row with its bead id.

## Reading the TSX as DIPs

- Tailwind spacing: 1 unit = 4 DIPs (`p-3` = 12, `gap-1.5` = 6).
- Text: a `text-*` class is a size **and its line height**, and the two go
  on together with `textSize.on` (`textsize.go`), never with `FontSize`:
  `textSM.on(ui.Text("…"))`. Size/line in DIPs: `xs` 12/16, `sm` 14/20,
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
    line.Ascent+line.Descent)`, still there in v1.0.0-beta.16) and nothing
    an app can set lifts it (aria.fm-i24e.23).
    One known text is set around it: the sign-in headline
    (`leading-[1.04]`) goes through `textSize.setLines`, which breaks the
    text where the engine does and paints each line in a box of the
    class's line height, the baseline where Chromium puts it
    (aria.fm-i24e.28). It is for that headline, not a way to size text.
  - `body { letter-spacing: -0.01em }` is 0.16 DIPs on every text whatever
    its size (`bodyTracking`), inherited from the root. A `tracking-*`
    class replaces it: `.LetterSpacing(em × size)`. A `ui.ShapeText`
    measure takes `style.LetterSpacing(bodyTracking)` to measure what is
    drawn.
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
- Breakpoints compare the **window** width, `s.winW`: xs 520, sm 640, md
  768, lg 1024 (`bpXS`…`bpLG`). `md:hidden` is
  `ui.Show(s.when(func() bool { return s.winW < bpMD }), …)`.
- Colors: `s.k` holds every token (`theme.go`); `text-muted-foreground/80`
  is `theme.WithAlpha(k.MutedForeground, 0.8)`. The tokens move while a
  theme fades in, so a style reads them in a binding (below).
- Fonts: Creato Display is inherited from the root; `font-mono` is
  `style.Font(fontMono)`; `tabular-nums` is `style.FontFeatures("tnum")`;
  `font-light` 300, `font-medium` 500, `font-semibold`/`font-bold` 700
  (globals.css maps 600–700 to Creato's Bold cut).
- Cursor: Tailwind v4's preflight leaves a `<button>` the arrow, so a
  button or link gets **no** `style.Cursor(style.CursorPointer)`. Only what
  the TSX or globals.css gives `cursor-pointer` / `cursor: pointer` shows
  the hand.
- `uppercase tracking-widest` = `strings.ToUpper` + `.LetterSpacing(0.1 × size)`
  (`0.1 * text10.px`).
- Icons: `icon("kebab-name")` / `solidIcon(...)` for `fill="currentColor"`,
  named in kebab case as lucide names them (`<Mic2>` → `"mic-2"`). A glyph
  not yet in `icons_gen.go`: add its name to `tools/icons.txt` and run
  `go generate` in `internal/window` (`tools/genicons.py`, pinned lucide-react).

## How a view is built

A component function runs **once**, when it mounts. Anything it should
follow afterward is a signal, a memo or an animated value, read inside a
binding: a function given to `ui.Text`, to a style attribute, to `ui.Show`,
`ui.For`, `ui.DynamicOn`. A plain read in the body is read once and never
again; the tester reports it (`tt.Untracked()`, under Testing), and every
UI test fails on it.

| The TSX | 1.0 |
|---|---|
| `{open && …}` on state | `ui.Show(s.when(func() bool { return s.queueOpen }), func() { … }, otherwise…)` |
| a route, tab or mode switch | `ui.DynamicOn(key, func(k K) { … })`, keyed by the route, tab or phase, so only a real change remounts |
| `tracks.map(…)` | `ui.For(items, key, row)` keyed by id; `ui.List` for a long list, which builds the rows in view and its overscan |
| a branch on a prop that never changes | a plain `if` |

Keep a `DynamicOn` small: its whole subtree is made again on a change of
key, and loses its scroll and focus with it. A branch on the window's width
is keyed by the breakpoint, not the pixel width, so a resize remakes only
when it crosses one; a size that follows the width pixel by pixel is a
style attribute's function.

MyGo's reactive pieces, as this package uses them:

- `ui.NewSignal` for state one component owns (the filter field's text,
  the page stack's `baseWhole`), `ui.NewMemo` / `ui.NewMemoFunc` for a
  value several bindings read (the album page reads its data once a
  revision through one memo).
- `ui.Watch(compute, apply)` to follow a value with work: compute is
  tracked, apply is not, and apply may write. The root follows the
  window's size this way; a page follows a hint or a failure to toast.
  Reach for it before `ui.Effect`, which may not write.
- `ui.Untrack(fn)` reads without following: the window's width at mount,
  the desktop's text size, read once on purpose (`focusTheme`).
- `ui.AfterFrame(fn)` runs after each frame the window presents, for what
  needs the layout: Liked Songs reads which rows are in view there and
  copies it to a signal (`list.Visible()` re-runs nothing by itself), and
  the shell counts presented frames (`s.presented`).
- `ui.OnFrame(fn)` is a frame loop for what moves by itself, stopped when
  `fn` returns false: the theme fade (`themefade.go`).
- `ui.OnCleanup(fn)` gives back what a component or binding took, as it
  goes or runs again: artwork references (`art.go`), a load's hold
  (`load.go`).
- `*ui.Animated` for a value that moves (`stackFade`, `animateBy` in
  `motion.go`), given to a style through `ui.LiveOpacity` and the like.

## Shell state: the revision shim

The Shell keeps its state as plain fields, in the parts of `shellparts.go`,
each saying who writes it. One revision signal, `s.rev`, makes them
reactive (`reactive.go`):

- **Every write bumps it.** `s.update(fn)` runs `fn` on the main thread and
  then `s.touch()`; a handler that changes state is wrapped in
  `s.act(func() { … })`, which anchors `s.now` to the instant it ran,
  runs the function and touches: `.OnClick(s.act(func() { s.queueOpen =
  true }))`. Every backend event touches after its listener
  (`listeners.go`). A `ui.Watch` apply that writes a field calls
  `s.touch()` itself.
- **Every binding that reads Shell state reads `s.rev` first.** The helpers
  do it: `s.text(func() string { … })`, `s.when(func() bool { … })`,
  `s.color(func() style.Color { … })`, and `bind(s, func() T { … })` for
  any other type. `s.tokenOf(&k.Border)` and `s.tokenAlpha(&k.Border,
  0.4)` are a token as a binding. A binding that reads no Shell state (a
  parameter, a local signal) needs none of them; `fixed(v)` passes a
  constant where a helper takes a binding.
- **Style states are constants.** `style.Hover`, `style.GroupHover` and
  `style.Focused` take fixed attributes, so a state in the theme's colors
  is made again as they move: `s.themed(func() style.Attr { … })`,
  `s.hoverFill(base, hover)`, `s.statsHover`. A state written as a
  constant keeps the colors of the theme it mounted under (PARITY.md).
- `touch` first runs `housekeep`: what the v0.11 root did on every frame
  (the session watch, warming the account, dropping a stale pending play,
  the Library's visibility, the pending clipboard write), now after every
  write and before the revision that shows it. Those steps write fields
  directly and must never call `touch` or `act`.
- `s.winW` is the window's width, kept by a watch on `c.Size()` in the
  root; `s.pageWidth()`, `s.sidebarWidth()` and `s.sidebarCollapsed()`
  derive from it and are read in bindings. A view no longer takes the
  frame's width as a parameter; a pure helper of a width
  (`libraryPadX(w)`) is called with `s.winW` inside a binding.
- `s.now` is the clock: set by every `act` and, while something plays,
  once a second by `tickClock`. The seek line glides from its `Draw`,
  which reads the clock as it paints, so playback moves no revision
  between ticks.

Bindings rerun on every revision, which costs a compare when their value
did not change; structure remounts only when its condition or key changes.
It is coarse on purpose: it ported the app without rewriting its state.
Replacing it with real signals and stores, hot paths first and measured
with `tt.Stats()`, is aria.fm-gt8g.14; until then new code uses the
helpers above, and state only one component reads is a signal of that
component's own.

## Work beside the main thread

All state belongs to the main thread. Never touch `s` from a goroutine:
come back through `s.update(func(){…})`, which lands on the main thread and
touches after it.

- `load(s, key, fetch)` returns `(v, done, err)` and fetches once beside the
  main thread; it is called inside a binding, and the revision its answer
  lands in wakes it. A page shows its phases with
  `ui.DynamicOn(func() detailPhase { … }, …)` keyed by loading, failed or
  loaded, so the loaded content mounts once and its own bindings follow
  the values (`page_album.go`).
- A failure is shown to whoever asked while it lands, for as long as they
  go on showing it, and fetched again for anyone else. An asker (a page's
  slot, a tab, a menu, `s.asking(who)`) holds what it asked for from the
  scope it asked in until that scope goes or runs again (`ui.OnCleanup`);
  an ask from a handler holds nothing. `s.forget(key)` drops a value,
  `s.retry(key)` a failure, `renew` reads it again behind the value in
  hand, `peek` reads without fetching.
- `s.do(name, failPrefix, fn)` makes a call that acts and toasts its
  failure; `s.run` logs it. Both go through `background`, which the tests
  count.

## Where things go

A new surface goes in a file of its own and registers itself; add rather
than edit wherever you can. The file's prefix says what it is
(aria.fm-supe.8.3): `page_` for a route, `panel_` beside the pages,
`overlay_` over everything, `component_` for a part surfaces are built
from; the core files have none (doc.go lists them).

| Need | Use |
|---|---|
| A page for a route | `registerPage("album", (*Shell).albumPage)` in `init`, in a `page_` file of its own; the page is `func(s *Shell, r route)`, made once while its route is in the stack |
| A side panel (queue) | `registerPanel`, in a `panel_` file; `func(s *Shell)`, made once, showing itself with `ui.Show` |
| A dialog / stage over everything | `registerOverlay`, in an `overlay_` file, as a panel; its layer's first line is `s.opened(underToasts)` or `s.opened(overToasts)` (`layers.go`) |
| A Library tab | `libraryTabs["albums"] = …` |
| Page state that outlives a remount | `pageState(s, r, func() *myState {…})` |
| Feature state with no route | `featureState(s, "palette", …)`; `peekFeature` reads it without making it |
| Backend data | `load(s, "album:"+id, func(b Backend) (*types.Album, error) {…})` in a binding (above) |
| A backend call that acts | `s.do(name, failPrefix, fn)` (toasts the failure) or `s.run` |
| Saved / followed state | `s.isSaved`, `s.ensureKnown`, `s.toggleSaved`, `s.preloadSaved` (libset.go) |
| A toast | `s.toast(msg, toastInfo, "queue")` |
| A context menu | `s.onRightClick(el, func(at ui.Point) { s.openMenu(at, func() []menuItem { return s.albumMenu(&a) }) })` — the four menus are in `component_menus.go` |
| Navigation | `s.navAlbum(id)`, `s.navArtist`, `s.navPlaylist`, `s.navRadio(seed)`, `s.nav.back()` |
| A track list | `s.trackRow(key, &t, trackRowOpts{…})` — TrackRow.tsx with every prop |
| A window shortcut | `ui.Shortcut(mods, key, fn)`, or a row of the keymap in `shortcuts.go` |
| Fixture data | methods on `*fixture`, in the `fixture_*.go` file for that area or a new one |

`shell.go`, `reactive.go`, `shellparts.go`, `component_bar.go`,
`component_chrome.go`, `component_trackrow.go`, `component_menu.go`,
`component_menus.go`, `libset.go`, `load.go`, `nav.go` and `themepref.go`
are shared by every surface: keep an edit there to what the change needs.

## Interaction and looks

- A press is `.OnClick(s.act(fn))`; a right click is `s.onRightClick`.
- Hover is a style state first (`style.Hover`, `style.GroupHover`, made
  with `s.themed` when it uses theme colors). Only when hovering changes
  structure (a button appears) use `.OnHover` with a local signal.
- A style whose value changes takes a function, `style.When(cond, attrs)`
  for a set that comes and goes, or `style.Dynamic` for a whole set made
  again. Fixed bundles are package-level `style.Of(…)` values.
- A measure is `ui.ShapeText` / `ui.ShapeRichText`; a timer is
  `c.After(d, fn)` with `fn` writing through `s.act`.

## Testing

Every page has a `_test.go` of its own:

```go
s, tt, calls := newTestShell(t, 1280, 800, false) // fixture, signed in, playing
s.navigate(route{kind: "album", id: "al-1"})
settle(tt)                                         // loads land, frames redraw
shot(t, tt, "album-1280")                          // $ARIA_SHOTS/album-1280.png
```

- `newTestShell` draws the shell in a `ui.Tester`. Each `tt.Frame()`
  advances the tester's clock 16 ms; `tt.Advance(d)` walks it further.
  `testNow(tt)` reads it (v0.11's `tt.Now()`). Anything compared against a
  time uses that clock, never `time.Now()`; the window tests start it at
  the wall clock's now, so the fixture's relative dates fall on today.
- `settle(tt)` posts `s.touch` (so state a test wrote directly is shown),
  lands every piece of background work until none is in flight, and lets a
  page-stack move finish. Under the race detector work can still be in
  flight: a state that waits on background work is read through
  `settleUntil(tt, ok)` (`omarchy_test.go`).
- A test that writes Shell state goes through the window as a handler:
  `poke(s, fn)` (= `s.post(s.act(fn))`) then `settle`, or `onShell(s, tt,
  fn)`, which runs the frame too.
- Every test made with `newTestShell` fails at its end if the tester
  reports a signal read once in a view body (`tt.Untracked()`), an effect
  that depends on nothing (`tt.StaticEffects()`) or a write to a signal a
  binding owns (`tt.OwnedWrites()`) (`checksReactivity`).
- Assert texts (`tt.HasText`), clicks (`tt.Click(label)`, `tt.RightClick`),
  backend calls (`next(t, calls)`), and look at screenshots at 1600, 1100,
  800, 622 and 420 wide next to the TSX component.
- **A test's assertion keeps its meaning.** Changing how it drives the UI
  is fine; changing what it expects is a behavior change, said in the
  commit with a reason.

Run:

```sh
ARIA_SHOTS=/tmp/shots go test -count=1 ./...
```

`go vet ./...` and `gofmt -l .` must be clean.

## Motion

Every animation is in `motion.go` or uses its curves: CSS's timing
functions written out (`easeOut`, not `ui.EaseOut`, which is a different
curve), the page stack's clock (`stackFade`, `cardFade`, `pageCard`), the
press spring, `animateBy` for a value whose animation depends on where it
heads. Each asks `reduceMotion` and is instant when the desktop asks for
less motion, where MyGo alone would keep fading colors. A test reads the
end states after `settle` and the motion itself with `tt.Advance`.

## 1.0 traps

Each of these tripped the port, and each holds in MyGo v1.0.0-beta.14.

- A later `style.Shrink(1)` does not undo `style.NoShrink(true)`: the two
  are separate fields and `NoShrink` wins. Leave `NoShrink` off instead.
- `ui.TextInput` comes with `MinHeight(28)` and `MinWidth(80)`; an input
  set into a smaller field sets both to 0.
- `style.Width(0)` is zero wide, not unset. For "as wide as the parent
  lets it", leave Width out, with `style.When` around the widths that
  apply (the Library filter).
- A `style.Color{}` is "not set", and a background or border of it is
  ignored, leaving whatever was under it: use `style.Transparent`. A color
  built from a literal is unset too; build it with `style.RGBA`.
- A `ui.Image` sizes to its bitmap unless its style sizes it.
- A translucent placeholder color over-inks where glyphs overlap (muted at
  60% peaked at gray 105 over a background of 98). Mix it over the field's
  background and draw it opaque: `lerpColor(k.Card, k.MutedForeground,
  0.6)` (`page_library.go`).
- `tt.Texts()` lists an element's label once when it repeats the text the
  element shows, so a count of labels can drop by one against v0.11.
- `tt.Find` returns the element's whole box, unclipped, out past the
  scroller around it; `tt.AccessNamed(name).Bounds` is what shows.
- A list's `EndReached` runs only on the user's scrolling (the wheel, the
  keys, a drag), never for rows arriving, `ScrollTo` or the first layout.
  A test scrolls with `tt.Scroll`; a pager that must ask while its end
  stays in view reads `list.Visible()` in `ui.AfterFrame`.
- Overlays stack in the order they opened, not the order they are made in
  the view, and MyGo has no public way to put a layer under one already
  open. `layers.go` keeps the TSX's z-order with one rule: a new dialog says
  its rank as the first line of its `ui.Overlay` / `ui.DialogBase`,
  `s.opened(underToasts)` or `s.opened(overToasts)`, taken from the TSX's
  z-index, and the toast stack and zoom readout open again above it as they
  must. Menus, popovers and tooltips say nothing and open on top
  (aria.fm-gt8g.18, aria.fm-gt8g.25).
- A window shortcut registered twice goes to the **last** registration
  (v0.11 gave it to the first). Only Ctrl/⌘+, has two, and it toggles once
  either way (`TestPreferencesChordTogglesOncePerPress`).
- Nothing counts built frames any more: anything keyed on a frame counter
  never moves. `art.frame` stays 0 and only stamps the retry books; what
  is on screen is what holds a reference. Use references and
  `ui.OnCleanup`, or `s.presented` for presented frames.
- `ui.ShapeRichText`'s base style must carry the span's font: a line's
  ascent is the larger of the base's and its runs', so a base with a size
  alone, in the system font, set the headline's lines 0.84 DIP high, a
  device pixel on a HiDPI Mac (aria.fm-gt8g.22).

## Seeing your work

Don't launch the real app: it takes the single-instance lock and starts a
Connect device on the signed-in account. The fixture and the tester are how
you see your work (`go run ./cmd/aria.fm -fixture` draws canned data with
neither).
