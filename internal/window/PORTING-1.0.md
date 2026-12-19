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

The Shell keeps its parts (`shellparts.go`), grouped by who writes them.

| Part | 1.0 |
|---|---|
| `shellServices` | unchanged: plain fields, never read by a binding |
| `sessionView`, `playingView`, `contentView`, `chromeView` | each becomes a `*ui.Store[...]` of the same struct (`s.session`, `s.playing`, `s.content`, `s.chrome`). The struct's methods (`nowPlaying.apply`, `account.setCache`, …) stay as they are and run inside `Update`. |
| `frameView` | goes. `now` becomes the clock (below); `frame` and `asker` go with the immediate-mode loader; `ui.Handle`s become elements kept with `.Ref(&el)`. |

- **Reading:** `s.playing.Select(func(p *playingView) bool { return p.radioOn })`
  for one value; a component handed a part takes its `Field`. Read rows of a
  list through the row's own store (`ui.ForStore`), not the whole model.
- **Writing:** `s.playing.Update(func(p *playingView) { p.st.apply(ps, at) })`,
  in handlers, in `Watch` applies, and in functions posted to the main thread.
  Never in a view body.
- What is not view state stays out of stores: `cache` (the loader's), the
  backend, the art cache, maps of scroll states.
- A field only one component uses becomes a signal made inside that
  component (`ui.NewSignal`), not a Shell field. `pageStates` goes this way:
  a page's local state is created in the page's component.

## Work beside the main thread

- `s.update(fn)` keeps its signature and meaning: it runs `fn` on the main
  thread (`Window.Update` / `c.Post`). `fn` writes stores and signals.
- `background`, `s.run` and `s.do` stay.
- `load[T]` becomes `loadAsync[T](s, key func() string, fetch)`, returning a
  `*ui.Async[T]` that keeps the shared `s.cache` (so a page left and come back
  to shows its answer at once, and a failure is retried as it is today). A
  page wraps what reads it in `ui.Loading` (its skeleton) and `ui.Errored`
  (its page fault with Retry).

## Time

`s.clock` is a `*ui.Signal[time.Time]`. A frame loop moves it while playback
is playing or a timed thing is showing, and a timer sets it at the next
second or minute otherwise. Views that showed `s.now` read the clock in a
binding. Tests move it with the tester's virtual clock (`tt.Advance`); no test
sleeps.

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
