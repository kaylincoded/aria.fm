# Porting aria.fm to mygo 1.0 (v1.0.0-beta.14)

Epic: `aria.fm-gt8g`. Written 2026-12-18. The app has not been migrated yet;
nothing below has landed except the spike.

## Where things stand

| What | State |
|---|---|
| App on `develop` | mygo v0.11.1, immediate mode, `internal/window` (117 files, about 68k lines with tests; about 38k of that is tests) |
| Spike `aria.fm-gt8g.1` | Branch `mygo-1` (worktree `~/Projects/aria.fm.mygo-1`, head `d8b95290`): `cmd/stats-spike`, a throwaway program of 24 files and about 3,400 lines, porting the Stats Overview on beta.12 with fixture data. Renders correctly, `mygo vet` clean, no untracked reads. 20 test steps take 1.34 s on 1.0 against 22.9 s for the two v0.11 Stats tests. It is never merged; it is the reference for idioms. |
| Scroll anchoring `aria.fm-gt8g.2` | Open. A width-only resize while scrolled down slides the page. Neither mygo version anchors. The spike has a first cut in `cmd/stats-spike/scroll_anchor.go` and `anchor_test.go`. |
| Resize smear `aria.fm-gt8g.3` | Deferred by the owner: the v0.11 app smears the same way on Hyprland, so it is not a regression of the port. A local mygo fork with a candidate fix sits at `~/Projects/mygo-fork` (d49eab2), not filed upstream. |
| Retarget `aria.fm-o24x` | The plan was made against beta.12; beta.14 came out 2026-12-17. |

## What 1.0 changes

1.0 is a retained UI driven by signals. A component function runs **once**,
when it mounts, and signals update the tree afterward. There is no
compatibility layer, and a Go build takes one version of the module, so the
port cannot be done one page at a time on `develop`: it happens on a branch
and lands as one switch. The guide is
`$(go env GOMODCACHE)/github.com/egoist/mygo@v1.0.0-beta.14/docs/ui/migration.md`
(sections "Silent changes", "Key steps" and "Common pitfalls" first).

The changes that matter for aria.fm:

1. View state moves into `ui.Signal` / `ui.Memo`. Today's state structs
   (`nav`, the panel and page states, the overlays' open flags) are plain
   fields read every frame.
2. Click and hover polls become handlers and style states: `.OnClick`,
   `.OnHover`, `s.Hover(…)`, `s.Pressed(…)`.
3. An `if`, `for` or `switch` that depends on state becomes `ui.Show`,
   `ui.For` or `ui.Dynamic`, because it otherwise runs only once.
4. Fluent style chains become `.Style(s.…)` attributes. A value that changes
   has to be passed as a signal or a function.
5. `c *ui.Context` leaves every signature; `ui.Current()` where needed.
6. `ui.Handle`, `ui.Local`, `ui.ListState`, `c.MeasureText`, `c.Invalidate`
   and `c.AnimationFrame` are gone.
7. Linux moves to GTK 4 + Vulkan, which changes the runtime dependencies of
   every Linux package and the CI image.

## What `migrate-ui` leaves to do

A dry run over `internal/window` on beta.14 (2026-12-18) would rewrite 100
files and leaves **1,441 TODOs**:

| Kind | Count |
|---|---|
| Style methods that became attributes and are given changing values | 851 |
| Removed APIs | 288 (`Hovered()` 128, `Clicked()` 31, `RightClicked()` 30, `c.MeasureText` 24, `ui.ListState` 18, `c.Invalidate` 11, others) |
| `if` / `for` / `switch` on state | 127 |
| `c.After(d)` | 24 |
| `c.Size()` now a reader | 15 |
| Animations keyed on an element | 15 |
| Scroll states, transforms, inputs that take signals, handlers that change state read once, other silent changes | the rest |

The most TODOs are in `overlay_preferences_tabs.go` (139),
`overlay_preferences.go` (92), `component_bar.go` (71),
`component_trackrow.go` (68), `component_chrome.go` (65), `page_artist.go`
(63), `overlay_report.go` (63), `page_stats.go` (61) and
`panel_nowplaying.go` (53).

Regenerate the list (read-only; `-write` applies it):

```bash
cd <worktree>
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.14 migrate-ui internal/window
```

## Plan

Each phase ends with the app building and its ported tests green on the port
branch. Every bead below gets its own proof per the standing constraints.

### Phase 0: Before touching code

1. **Baseline screenshots on v0.11.** Run the window tests with
   `ARIA_SHOTS=<dir>` on `develop` and keep the PNGs outside git (record the
   path and sha256 in `docs/verification/aria.fm-gt8g.md`). Every ported
   screen is compared against them; this is the parity check for a port
   whose tests are being rewritten at the same time.
2. **Time the suite.** `scripts/go-test-shards.sh` on `develop`, for the
   before number the epic asks for.
3. **Re-check the spike on beta.14.** Bump `mygo-1` to beta.14, rebuild
   `cmd/stats-spike`, note what broke between beta.12 and beta.14. This
   tells us whether beta.14 moved anything the spike relied on.
4. **Close `aria.fm-gt8g.1`** with what the spike measured, and file a bead
   per phase below under `aria.fm-gt8g`.

### Phase 1: Branch, mechanical pass, foundation

1. `wt switch --create feat/mygo-1 -y` from `develop`, then
   `bash scripts/fetch-librespot-ffi.sh` if the pre-start hook is not
   approved.
2. Bump `go.mod` to `v1.0.0-beta.14` (the `tool` line too) and run
   `migrate-ui -write internal/window`. Commit that alone, so the mechanical
   rewrite is one reviewable diff that nothing hand-made is mixed into.
3. Foundation, by hand, before any page:
   - the window entry and shell (`cmd/aria.fm/bootstrap.go`, `internal/window/shell.go`,
     chrome, sidebar, the bar);
   - app state into signals: navigation (`nav.go`, including the Back/Forward
     history from `aria.fm-hjy1`), the current track and playback, theme;
   - the bridge from backend goroutines: today's `win.Update` / `s.update`
     become signal writes posted to the UI thread (`c.Post`);
   - theme colors as `s.Palette` tokens, the shared `s.Of(…)` style bundles
     in `common.go`;
   - text measuring: `c.MeasureText` → `ui.ShapeText`.

### Phase 2: Shared components

`common.go`, `component_trackrow.go`, the cards, banner, empty states, date
picker, page faults. Virtualized lists move off `ui.ListState` to `ui.List`
/ `ui.GridView`. Scroll anchoring (`aria.fm-gt8g.2`) goes in here, once,
for every scrolling page.

### Phase 3: Pages, panels and overlays

In order of what the owner uses most and what the spike already covers:
Stats (spike first), Library, Artist, Album, Playlist, Search, the
now-playing panel and lyrics, then the overlays: palette, Preferences and
its tabs, Report a problem, sign-in. Each is compared against its baseline
screenshots before it is called done.

### Phase 4: Tests

The harness (`harness_test.go`, `settle`, `testUpdates`) is built on the
immediate-mode frame loop and moves to `ui.Tester`. Rules:

- A test's assertion keeps its meaning. Changing how a test drives the UI
  (an API port) is allowed; changing what it expects is a behavior change
  and is said out loud in the commit, per standing constraint 4.
- Every UI test ends asserting `tt.Untracked()`, `tt.StaticEffects()` and
  `tt.OwnedWrites()` empty.
- `mygo vet` joins CI.
- The suite is timed again with `scripts/go-test-shards.sh`.

Tests can be ported alongside the phase that ports their code rather than
all at the end; that keeps each phase provable.

### Phase 5: Platforms and packaging

- Linux: GTK 4 and Vulkan runtime dependencies in the AppImage, AUR, COPR
  and apt packaging, and in the CI image (with the existing Pango and font
  packages).
- `GOOS=darwin` and `GOOS=windows` cross-compile gates must stay green.
- macOS and Windows on real hardware are human-owned (the MacBook for
  macOS; Windows needs a machine).

### Phase 6: Land

1. `internal/window/PORTING.md` and `PARITY.md` rewritten for 1.0 idioms; `docs/architecture.md`
   updated.
2. Full gates: `scripts/go-test-shards.sh`, `task lint`, and the pre-push
   container run.
3. The owner runs the port as a daily driver for a while before it merges
   to `develop`.

## Risks

- **Size.** 1,441 TODOs plus a test harness rewrite. Most style TODOs are
  quick; the 127 state-dependent branches and 128 hover polls are where the
  real decisions are.
- **Silent changes.** Calls that compile but behave differently in 1.0
  (`Focus()`, `c.After`, `Tab()` order, `InView()`, transitions). The guide
  lists them under "Silent changes"; grep for each before calling a phase
  done.
- **Custom drawing.** `backdropblur.go`, shaders and motion
  (`docs/motion-and-shaders.md`) use the painter and animation APIs that
  changed most.
- **Branch drift.** `develop` keeps moving during the port. Merge `develop`
  into `feat/mygo-1` often, and port each change that comes in.
- **Beta.** beta.15+ may change APIs again. Pin the version, and retarget
  deliberately rather than following every release.

## Picking this up

```bash
cd ~/Projects/aria.fm
bd prime
bd show aria.fm-gt8g          # the epic and its children
git -C ~/Projects/aria.fm.mygo-1 log --oneline -5   # the spike
```

Then start at Phase 0, step 1.
