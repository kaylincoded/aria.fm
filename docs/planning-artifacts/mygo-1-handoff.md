# MyGo 1.0 port: handoff (2026-12-18)

Epic **aria.fm-gt8g**. This file supersedes the "Where things stand" section of
`docs/planning-artifacts/mygo-1-port-plan.md` (on develop, 05dcc8a8). The plan's
phases, risks and conventions still hold; this says where the work is.

## Where it is

- **Branch:** `feat/mygo-1`. Worktree: `/home/kaylin/Projects/aria.fm.feat-mygo-1`.
  Pushed to origin up to 66b8ec61 (with `-o ci.skip`). Everything after that is
  local only. Push it with `SKIP_CI_LOCAL=1 git push -o ci.skip` until the gates
  are green.
- **MyGo:** v1.0.0-beta.14.
- **Source:** fully ported. `go build ./...`, the cross-compiles and `go vet ./...` are clean.
  Wave 1 (seven groups) ported the source. The integration pass resolved the clashes.
- **Tests:** wave 2 is done. Eight groups ported all 164 internal/window test files,
  and all seven group branches merged with no conflicts (b0122a17). Merged-tree
  full suite: **221 s wall, against 301 s for the v0.11 baseline.** 33 packages ok, and
  internal/window had 11 of 1005 failing before the integration agent started.
- **Integration:** done. The full suite passes. Lint is not clean yet (gt8g.17).
- **darwin:** a native build on the MacBook passes. The darwin tests pass apart
  from one test-port issue, since fixed on port/chrome. The run must be repeated on
  the merged tree. Use the clone `~/Projects/aria.fm-mygo1` on the Mac (never
  `~/Projects/aria.fm`): `git fetch && git checkout -B feat/mygo-1 origin/feat/mygo-1`.
  The cdylib may need `ARIA_GITLAB_ANON=1` (aria.fm-v9mw).

## Integration result

All 11 fixed in commits 6a9c7f4c..8aba4e1a. The final `go test -count=1 ./...`
passes every package (`ok aria.fm/internal/window 183.916s`), and `go vet ./...`
is clean. Each fix was shown red, then green; the commit messages carry the evidence.

| # | Cause | Fix | Commit |
|---|---|---|---|
| Pager | `list.Visible()` re-ran nothing | what's in view copied to a signal in `ui.AfterFrame` (real app bug) | 23990b92 |
| Toast layering | 1.0 stacks overlays by open order | the toast layer re-opens above dialogs opened after it | 4baf553e, 8aba4e1a (`peekFeature`, fixes the sign-out regression it caused) |
| Emph x3 | themeForeground copied once | read live tokens | ebed360e |
| TextSize lint | bare FontSize on lyrics | `onBy` helper | 4864f9b2 |
| Art cache | 1.0 List builds 4 rows at 1600x900, v0.11 built 5 | numbers re-recorded per height, PARITY row | 40fc2f17 |
| Palette retention | keyed on a.frame | keyed on refs | 60a7ed77 |
| Date picker | 1.0 loads more only on user scroll | test scrolls with the wheel, assertion unchanged | e9035821 |
| Delete range / cache slider | chrome's sticky gutter plus a Preferences pane that never released it | the pane releases on tab change; overflowGutter ignores old overflow on key change | eba24efb |
| Lyrics manual scroll | a wheel mid-glide was read as the glide's end | a glide stopping short counts as the listener's scroll (real app bug) | a917ac07 |

Two claims in the commit messages are inferred, not re-run:
- e9035821, why the date picker test passed on port/components
- a917ac07, why the lyrics test passed on port/player

Left open, filed under the epic:
- **gt8g.17:** 14 golangci-lint findings, all predating the integration. CI needs zero.
- **gt8g.18:** a toast arriving while the palette or sign-out confirm is already open draws above it.
- **gt8g.19:** the queue and devices panels can keep a stale scrollbar gutter.

## What wave 2 found and fixed (worth knowing)

- **Production bug:** backend events never redrew the UI. Fixed in listeners.go
  (every event touches) and in StartBackend (uses s.update). 13 tests depended on it.
- **Failed loads were served forever** under 1.0 (load.go askers keyed on a frame
  counter that 1.0 never moves). Same class: libset ensureKnown, artlog report,
  albumpalette. **Rule: in the port, anything keyed on `s.frame`/`a.frame` is dead.
  Grep for it.**
- **Harness:** settle posts `s.touch`. `poke(s, fn)` = `s.post(s.act(fn))` for tests
  that write Shell state. `testNow(tt)` replaces `tt.Now`. A 1.0 tester frame
  advances the clock 16 ms.
- **1.0 traps:**
  - a later `Shrink(1)` does not undo `NoShrink(true)`
  - TextInput defaults to MinHeight 28 / MinWidth 80
  - `Width(0)` means zero wide
  - `style.Color{}` backgrounds are ignored, so use `style.Transparent`
  - an image sizes to its bitmap
  - a translucent placeholder over-inks where glyphs overlap, so use an opaque mix
    (a possible upstream MyGo bug, unconfirmed)
  - `Texts()` lists a label once when the text repeats it
  - `Find` returns unclipped bounds, so use `AccessNamed(...).Bounds`
  - `EndReached` reacts only to user scrolling
- **Shortcut priority:** v0.11 gave a window key to the FIRST registration and 1.0
  gives it to the LAST. Only Ctrl/Cmd+, has two, and it toggles once (tested). Escape,
  Space and the arrows keep v0.11 behavior (new tests).
- **Assertions re-expressed** (each explained in its commit): label counts (Texts
  dedup), timings restated in clock time (16 ms frames), scroll measured by Y not row
  index, frames counted as revisions. None deleted.
- **Baseline errors found:** the v0.11 shots caught some animations mid-flight. The
  General-tab switches look off but are on, the filtered-albums shot was taken
  pre-filter, and the artist cards were mid-entrance. 1.0's shots are right there.

## Next steps, in order

1. Clear lint (gt8g.17). Review every changed assertion in the
   `git log 66b8ec61..feat/mygo-1` commit messages against rule 4.
2. Screenshot review: regenerate with
   `ARIA_SHOTS=<dir> go test ./internal/window` and diff against
   `~/Projects/aria.fm-artifacts/mygo-port/baseline-v0.11-05dcc8a8/shots`.
   Check the Search and palette placeholders for the over-ink.
3. Repeat the darwin run on the merged tree (MacBook, above).
4. Full gates from a clean worktree whose HEAD is the pushed sha:
   `scripts/go-test-shards.sh`, `task lint`, coverage (`scripts/check-coverage.sh`),
   provider boundary. Then push WITHOUT ci.skip so the pre-push ci-local runs.
5. Docs: update `cmd/aria.fm/PORTING.md` and `docs/architecture.md` for 1.0, and fold
   `internal/window/PORTING-1.0.md` in (done: folded into PORTING.md). PARITY rows for deliberate deviations
   (keyboard priority, macOS DragWindow always on, theme fade not reaching hover
   colors, art cache numbers if re-recorded).
6. Known gaps from integration, still open: the desktop text size is read once, and
   the theme fade doesn't reach style-state colors.
7. The user checks the app in person (`go run ./cmd/aria.fm -fixture`, then the real player).
8. Merge to develop only when green and proven. Close gt8g.6–.16 with `Proof:`.

## Beads

- Open under the epic: gt8g.6–.12 (wave 1 groups; wave 2 rode on them), .13
  (harness), .15 (foundation), .16 (darwin), .17 (lint), .18 (toast order), .19 (stale gutter), .14 (replace the revision shim with
  real signals, P2, later), .2 (scroll anchoring).
- Filed this session, for after the port:
  - **aria.fm-5ne8** narrow word spaces in small labels ("Play top24", "Alltime").
    Present in v0.11 too.
  - **aria.fm-krzw** docked side panels push the page on wide windows (feature;
    threshold about 1024px; PARITY row).
  - **aria.fm-v9mw** fetch-librespot-ffi.sh fails on a stale glab token with a
    misleading message.
  - **aria.fm-w30g** repocheck docs name the Linux .so, failing on macOS.

## Artifacts (outside git)

`~/Projects/aria.fm-artifacts/mygo-port/`:
- `baseline-v0.11-05dcc8a8/` (637 shots)
- `reports/` (wave 1)
- `WAVE2-BRIEF.md`
- `wave2-shots/<group>/`
- the per-group helper shims (obsolete now that the branches are merged)

Group worktrees `~/Projects/aria.fm.port-<g>` can be removed with `wt remove` once
merged work is pushed.
