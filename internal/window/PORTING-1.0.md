# Porting internal/window to mygo 1.0: conventions

Epic `aria.fm-gt8g`; plan in `docs/planning-artifacts/mygo-1-port-plan.md`.
This file is the rulebook every file's port follows, so that the files
ported in parallel read as one program. Read it, then the mygo guide
(`$(go env GOMODCACHE)/github.com/egoist/mygo@v1.0.0-beta.14/docs/ui/`:
`migration.md`, `views.md`, `data.md`, `testing.md`). The spike on branch
`mygo-1` (`cmd/stats-spike`) shows each idiom working.

The behavior is the v0.11 app's. A port changes how a screen is built, never
what it shows or does. `PARITY.md` stays the ledger; a deliberate change
gets a row with its bead id.

## The one fact

A component function runs **once**, when it mounts. Anything it should follow
afterward is a signal, a store, a memo or an async value, read inside a
binding (a function given to `ui.Text`, a style attribute, `ui.Show`,
`ui.For`, `ui.Dynamic`). A plain read in the body is read once and never
again; `Tester.Untracked()` catches it and every UI test asserts it empty.

## State

The Shell keeps its parts (`shellparts.go`) and their plain fields. The
state methods (`nowPlaying.apply`, `account.setCache`, …) and the tests that
set fields directly keep working.

What makes it reactive is **one revision signal**, `s.rev`:

- **Every write to Shell state bumps it.** `s.update(fn)` runs `fn` on the
  main thread and then bumps it; a handler that changes state is wrapped in
  `s.act(func() { … })`, which does the same (`.OnClick(s.act(func() {
  s.queueOpen = true }))`). Goroutines never write Shell fields; they go
  through `s.update`, as today.
- **Every binding that reads Shell state reads `s.rev` first.** The helpers
  do it: `s.text(func() string { … })`, `s.when(func() bool { … })`,
  and `bind(s, func() K { … })` for any other type return the
  function wrapped so it subscribes. A binding that reads no Shell state
  (a parameter, a local signal) does not need them.
- Bindings rerun on every revision, which costs a compare when the value did
  not change. Structure only remounts when its key changes: `ui.Show`'s
  condition, `ui.DynamicOn`'s key, `ui.For`'s item keys.
- What changes many times a second gets its own signal instead, so it does
  not wake every binding: the clock (below), playback position, scroll and
  drag positions.
- A field only one component uses becomes a signal made inside that
  component (`ui.NewSignal`). `pageStates` goes this way where a page's
  local state has no reader outside it.

This is coarse on purpose: it ports the app without rewriting its state, and
a hot path that measures badly (`tt.Stats()`) gets a signal of its own
later.

## Work beside the main thread

- `s.update(fn)` keeps its signature: `fn` runs on the main thread, then
  `s.rev` bumps. `background`, `s.run` and `s.do` stay.
- `load[T]` stays, called inside a binding. A page shows its loading,
  failed and loaded phases with `ui.DynamicOn(bind(s, func() phase { … }),
  …)`, keyed by the phase so the loaded content mounts once and its own
  bindings follow the values. The `frame`/`asker` bookkeeping that retried a
  failure for whoever still showed it becomes a retry the fault's button
  asks for.

## Time

`s.clock` is a `*ui.Signal[time.Time]`. A frame loop moves it while playback
is playing or a timed thing is showing, and a timer sets it at the next
second or minute otherwise. Views that showed `s.now` read the clock in a
binding. Tests move it with the tester's virtual clock (`tt.Advance`); no test
sleeps.

## The window's width

107 functions take `w float32`, the width the frame was built at, and branch
on it (`if w >= bpXS`). In 1.0 a parameter is read once. The width becomes
Shell state: the root watches `c.Size()` and writes `s.winW` (bumping the
revision), and the `w` parameters go. A branch on the width is a `ui.Show`
or `ui.DynamicOn` over `bind(s, …)`, keyed by the breakpoint, not the pixel
width, so a resize only remounts when it crosses one. A size that follows
the width pixel by pixel is a style attribute's function.

## What ran every frame

The v0.11 root ran bookkeeping on every frame: `beginFrame` (the frame
count, artwork eviction, the session watch), `bootTheme`, `stepThemeFade`,
`warmAccount`, `evictPendingPlay`, `syncGlide`, `readLights`, the pending
clipboard write. Each becomes what it reacts to:

- A reaction to state: a `ui.Watch` in the root, on `bind(s, …)` of what it
  reads, writing through `s.act`-style code (a `Watch`'s apply may write).
- A reaction to time: the clock, or `c.After(d, fn)`.
- Bookkeeping keyed to "built this frame" (artwork eviction, the loader's
  askers, the library set's readers): reference counts taken when a
  component mounts and given back in `ui.OnCleanup`.

## Structure that changes

| v0.11 | 1.0 |
|---|---|
| `if open { … }` on state | `ui.Show(open, func() { … })`, the condition a signal or a func reading signals |
| route, tab or mode switch | `ui.DynamicOn(key, func(k K) { … })`, keyed by the route / tab so only a real change remounts |
| `for _, t := range tracks` | `ui.For(items, key, row)` keyed by id; `ui.ForStore` when rows edit in place; `ui.List` / `ui.GridView` for long lists (replaces `ui.ListState`) |
| one-off branch on a parameter or constant | stays a plain `if` |

Keep a `Dynamic` small: its whole subtree remounts, losing scroll and focus.

## Interaction and looks

- `if el.Clicked()` → `.OnClick`; `RightClicked` → the element's context
  menu handler; `Hovered()` → **`s.Hover(…)` style state first**. Only when
  hovering changes structure (a button appears) use `.OnHover` with a local
  signal.
- A style whose value changes takes a function:
  `s.Background(func() s.Color { … })`, or `s.Dynamic` for a whole set.
  Fixed bundles are package-level `s.Of(…)` values in `common.go`.
- Theme colors are `s.Palette` tokens except inside `Mix` / `Over`, as
  migrate-ui left them. `theme.Tokens` (`s.k`) stays the source of aria.fm's
  own values.
- `c.MeasureText` → `ui.ShapeText`. `c.After(d)` → `c.After(d, fn)` with
  `fn` writing state. `c.Invalidate` / `c.AnimationFrame` → a signal write,
  or `OnFrame` for a loop.
- `el.Focus()` in a view → `.AutoFocus()`; in a handler, `el.Focus()` once.

## Tests

- The harness (`harness_test.go`) moves onto `ui.NewTester`. `settle` drains
  posted work and runs frames until the in-flight background count is zero,
  as today; `testUpdates` goes away with the hand-rolled loop.
- **A test's assertion keeps its meaning.** Porting how it drives the UI is
  expected; changing what it expects is a behavior change, said in the commit
  with a reason (standing constraint 4).
- Every UI test ends with `tt.Untracked()`, `tt.StaticEffects()` and
  `tt.OwnedWrites()` empty (a helper in the harness asserts all three).
- `ARIA_SHOTS` keeps working. Compare each ported screen against the v0.11
  baseline in `~/Projects/aria.fm-artifacts/mygo-port/baseline-v0.11-05dcc8a8/shots`.

## Ownership while ported in parallel

- The foundation files are ported first and owned by the epic, not by a file
  group: `shell.go`, `shellparts.go`, `state.go`, `load.go`, `nav.go`,
  `window.go`, `common.go`, `motion.go`, `harness_test.go`, the clock. A file
  group that needs something added there asks in its report rather than
  editing it.
- Each file group owns its files and their tests, and works in its own
  worktree off `feat/mygo-1`.
- `go build -gcflags=-e ./internal/window` lists every error in the package
  at once; a group fixes the ones in its files.

## Signatures the foundation fixed

The foundation (`shell.go`, `reactive.go`, `motion.go`, `nav.go`,
`shellparts.go`, `state.go`, `common.go`) is ported and compiles; what
remains in `shell.go` are calls into the file groups, which must end up
with these signatures. Every other function loses its `w float32`
parameter the same way and reads `s.winW` in a binding.

| Function | 1.0 signature |
|---|---|
| a page (`registerPage`) | `func(s *Shell, r route)` |
| a panel / overlay (`registerPanel`, `registerOverlay`) | `func(s *Shell)` |
| `signInStage`, `zoomHud`, `sidebarEdge`, `connectionBanner`, `nowPlayingBar`, `navDrawer` | `()` |
| `titleStrip` | `() bool`, read in a binding |
| `backBar` | `(controls func() bool)` |
| `sidebar` | `(rail func() bool, drawer bool)` |
| `sidebarWidth`, `pageWidth` | `() float32`; `sidebarCollapsed() bool` |
| `heroBackdrop` | `(r func() route)` |
| `spaceKey` (shortcuts.go) | `(root ui.Element)`: claims Space on the root, setting `s.spacePressed` as `bare(root, ui.KeySpace)` did |
| `stackFade` | `(shown func() bool) *ui.Animated` |
| `pageCard`, `navFill` | style attributes (`card.Style(pageCard)`) |
| `barBox` | `(idle func() bool, h func() float32, border func() s.Color) (s.Attr, *ui.Animated)` |
| `barCell` / `barArt` / `barLabel` | `(idle func() bool[, delay])` → `s.Attr`; the caller sets `.Disabled` |
| `controlSpring` | `() s.Attr` (hover and press style states) |
| `imgFade` | `(ready func() bool) *ui.Animated` |
| `sectionIn`, `sectionFade` | `(i int) s.Attr`, playing once on mount |
| `loaderSpin` | unchanged |

Helpers in `reactive.go`: `s.act(fn)` for handlers, `bind(s, fn)`,
`s.text`, `s.when`, `s.color` for bindings, `animateBy` (motion.go) for a
value whose animation depends on where it heads.

### What moved out of the frame

- `housekeep` (reactive.go) runs `watchSession`, `warmAccount`,
  `evictPendingPlay`, the Library's visibility and the pending clipboard
  after every write. Those functions must not call `touch` or `act`.
- `s.now` is moved by every `act` and by `tickClock` while something plays;
  `syncGlide` runs from `tickClock`.
- `frame.go`'s `beginFrame` is no longer called. `s.frame` stays at zero,
  so `load.go` shows a failure until its Retry asks again; the artwork
  cache's eviction (`art.begin`) needs reference counts in `art.go` (taken
  when an image's element mounts, given back in `ui.OnCleanup`).
- `stepThemeFade` needs a frame loop (`OnFrame`) in `themefade.go` while a
  fade runs; `focusTheme`, `readLights` and `globalShortcuts` are called
  once from the root and must set up what they did per frame as watches.
