# w2 — backend seams

Worker: `w2-backend-seams`. Repo `/home/kaylin/Projects/aria.fm`, `main @ 50be837`.
Remediating: `docs/planning-artifacts/audit-remediation/00-audit-digest.md`.

## Scope

Making the Go core testable. Three things: decomposing `app/app.go` so its logic
can be reached from a test at all, introducing the narrow dependency seams that
decomposition needs, and a coverage ratchet that fails CI when a package's
coverage drops rather than trusting anyone to notice. The audit's finding for
this workstream is that coverage is inverted — `internal/localorigin` is at
100.0% while `app`, `internal/wshub` and `internal/librespot` (the session
orchestration, the event hub, the FFI bridge) sit near zero — and that
`app/app.go` is 3,602 lines at 12.6%. Out of scope and left to other workers:
fixing the product bugs this plan's mechanisms would have caught, the frontend
and E2E test gap, the updater matcher, CSP, and everything requiring a signing
key or a second machine.

## Current state

### app.go is worse than 12.6% — that figure is propped up by its siblings

`go test ./... -count=1 -cover` reports `aria.fm/app` at **12.6%**, matching the
audit. Broken down from the coverage profile by source file:

| File | Statements | Covered | Coverage |
|---|---:|---:|---:|
| `app/app.go` | 1587 | 105 | **6.6%** |
| `app/overview.go` | 56 | 41 | 73.2% |
| `app/play_recovery.go` | 64 | 61 | 95.3% |
| `app/station_cache.go` | 10 | 10 | 100.0% |
| **package total** | **1717** | **217** | **12.6%** |

*Evidence:* `go test ./app/... -count=1 -coverprofile=…` then summing
`numStmt` per file from the profile. `app/app.go` holds 92% of the package's
statements and 48% of its covered ones.

**139 of the 158 functions in `app/app.go` are at 0.0% coverage, holding 1,474
statements.** The 19 that are covered are almost entirely pure predicates —
`needsRestart`, `queueExhausted`, `countQueued`, `listRanOut`, `contextForQueueRow`
— plus the What's New methods.
*Evidence:* `go tool cover -func` over the app profile; 139 lines matching
`app.go` at `0.0%` out of 158.

The largest uncovered functions, by statement count:

| Function | Line | Statements | Coverage |
|---|---:|---:|---:|
| `pollPlayback` | `app/app.go:2854` | 99 | 0% |
| `handleLibrespotEvent` | `app/app.go:3261` | 97 | 0% |
| `PlayQueueAt` | `app/app.go:2699` | 73 | 0% |
| `startSessionAsync` | `app/app.go:950` | 43 | 0% |
| `startMPRIS` | `app/app.go:413` | 40 | 0% |
| `continueWithAutoplay` | `app/app.go:2516` | 38 | 0% |
| `scheduleReconnect` | `app/app.go:3504` | 37 | 0% |
| `freezePlayback` | `app/app.go:2986` | 31 | 0% |
| `StartRadio` | `app/app.go:1548` | 30 | 0% |
| `blankPlayback` | `app/app.go:3012` | 28 | 0% |

Those ten are 476 statements — 30% of `app/app.go`.

### The extraction pattern that works is already in this repo, and was stopped

`play_recovery.go` and `overview.go` are the same package (`package app`), split
into their own files, built from free functions taking **narrow interfaces**
rather than `*webapi.Client`. `play_recovery.go` declares three:

```go
playAPI       interface { Play; TransferPlayback; stateProber }
stateProber   interface { GetPlaybackState(ctx) (*types.PlaybackState, error) }
devicesLister interface { GetDevices(ctx) ([]types.Device, error) }
```

*Evidence:* `app/play_recovery.go:17-28`, with the rationale in its own comment
— "Narrowed to interfaces so the policy can be exercised against scripted fakes".

Those three files contain **zero functions at 0% coverage**. `app/app.go`
contains 139. The mechanism is proven in-tree; it simply was not continued.

### The blocker is `a.auth`, and it is four methods wide

Uncovered code in `app.go` is not uncovered because it is hard logic. It is
uncovered because reaching it dereferences a concrete dependency that a test
cannot construct. The existing tests work around this by building
`&App{...}` struct literals directly and only calling functions that touch no
dependency — 25 of the 43 `&App{` literals in the test files set no dependency
at all.
*Evidence:* `app/pending_queue_test.go:40,54,65,71,84,162,…`,
`app/play_recovery_test.go:423,433,443,…`, `app/overview_test.go:146`.

`App` already tolerates nil dependencies nearly everywhere: there are **25**
`a.<dep> == nil` guards across `app/app.go`, and `New(nil, nil, nil, nil, nil,
"", store)` is already used in a test.
*Evidence:* `grep -c` for the nil-guard idiom in `app/app.go`;
`app/whatsnew_test.go:35`.

**`a.auth` is the exception.** It is dereferenced 7 times with no nil guard, so
any test that reaches those paths panics:

| Line | Call |
|---|---|
| `app/app.go:377` | `Startup` |
| `app/app.go:1102` | `RetryConnect` |
| `app/app.go:1122` | `IsSignedIn` |
| `app/app.go:2855` | `pollPlayback` — first statement |
| `app/app.go:3481` | `fastRestart` |
| `app/app.go:3509` | `scheduleReconnect` |
| `app/app.go:3546` | `scheduleReconnect`'s backoff goroutine |

`auth.Manager`'s whole used surface is four methods: `IsSignedIn() bool`,
`SignIn(ctx) error`, `SignOut() error`, `GetAccessToken(ctx) (string, error)`.
*Evidence:* `internal/auth/auth.go:100,108,172,187`; the call-site sweep for
`a.auth.*` / `a.sessionAuth.*` across `app/*.go` yields exactly those four names.

The dependency surface used from `app` overall: **44** `webapi` methods, **15**
`librespot`, **5** `audio`, **4** `settings`, **4** `auth`.

The 44-method `webapi` surface is not the obstacle it looks like, because the
hot uncovered paths use almost none of it. `pollPlayback` — the single largest
uncovered function at 99 statements — touches exactly **two** dependency
methods: `a.auth.IsSignedIn()` and `a.api.GetPlaybackState()`. The latter is
already `stateProber` in `play_recovery.go:23`. Transport is similarly thin:
`Pause`→`api.Pause`+`librespot.Pause`, `Resume`→`librespot.Play`,
`Next`→`api.Next`+`librespot.Next`, `Previous`→`api.Previous`+`librespot.Prev`,
`Seek`→`api.Seek`+`librespot.Seek`, `SetVolume`→`audio.SetVolume`.

Faking `webapi` at the HTTP layer is **not** available today: `baseURL` is a
package-level `const`, not a field, so `httptest` cannot be substituted.
*Evidence:* `internal/webapi/client.go:33` and its only use at
`internal/webapi/client.go:1265`.

### Decomposition cannot move exported methods off `App`

The `/api` surface is generated by reflection over `*app.App`'s exported method
set, minus a three-entry denylist. There is no hand-written route table.

```go
for i := 0; i < t.NumMethod(); i++ {
    m := t.Method(i)
    if excludedMethods[m.Name] { continue }
    api.Handle("POST", "/"+m.Name, makeHandler(method))
}
```
*Evidence:* `cmd/aria-server/main.go:292-307`; denylist
(`Startup`, `Shutdown`, `SetEmitter`) at `cmd/aria-server/main.go:250-254`;
the single `app.New` call site at `cmd/aria-server/main.go:149`.

So moving an exported method to a new type or package silently deletes an HTTP
endpoint. The frontend calls those endpoints by **string**, so TypeScript
catches nothing: `rpc<T>(method: string, args?: unknown)` → `POST /api/${method}`.
*Evidence:* `frontend/src/lib/rpc.ts:30-38`.

Reflecting over `*app.App` yields **81** registered endpoints (84 exported
methods less the 3 excluded). The frontend issues **81** distinct `rpc(...)`
names. They are not the same 81.
*Evidence:* reflection over `reflect.TypeOf((*app.App)(nil))` run from a
throwaway module with `replace aria.fm => …` (no repo files touched), compared
against `rpc<…>("Name"` occurrences under `frontend/src`.

### Two live regressions on `main`, both from one commit, both invisible to CI

Set-differencing those two lists gives exactly two mismatches:

**1. `/api/AddToQueue` does not exist. The frontend still calls it.**
`frontend/src/lib/backend.ts:389-390` does `rpc<void>("AddToQueue", [uri])`,
reached from the track context menu (`frontend/src/lib/menus/track.ts:93`) and
`frontend/src/App.tsx:627`. There is no `func (a *App) AddToQueue` anywhere in
`app/`. Commit `4f6c4b4` ("fix(queue): make the end of a list mean the end",
2026-09-08 — two days before the audit) removed it; the diff hunk replaced it
with `withCounts` and the commit message never mentions the removal.
*Evidence:* `git show 4f6c4b4 -- app/app.go` shows
`-func (a *App) AddToQueue(uri string) error`; `grep -rn "AddToQueue" app/ cmd/`
returns only `a.api.AddToQueue` internal call sites at `app/app.go:1785,2791`.

**2. `pendingQueue` and `userQueued` can no longer be written to.** The removed
`AddToQueue` called `parkQueueAdd`, which is also gone. Every remaining
reference to `a.pendingQueue` either reads it or clears it — there is no
`append` anywhere. `a.userQueued` is only incremented by
`noteUserQueuedLocked` (`app/app.go:2414-2418`), which now has **no caller**.
*Evidence:* `grep -n "pendingQueue" app/*.go` excluding tests → reads at
`:2372,2623,2780,2785,3037`, clears at `:2746,3038,3040`, no writer;
`grep -rn "parkQueueAdd" app/` → no hits; `grep -rn "noteUserQueuedLocked"` →
definition and comment only.

The consequence for this workstream specifically: `app/pending_queue_test.go`
is 355 lines and is a substantial share of `app.go`'s 105 covered statements —
and it is testing code that production can no longer reach. **Part of the 12.6%
baseline is coverage of dead paths.**

Neither regression is detectable by anything that runs today. `go vet ./app/`
is clean. There is no linter config in the repo (`.golangci*` absent).
`golangci-lint` is on this machine but panics against this tree
(`file requires newer Go version go1.27 (application built with go1.26)`), so
`unused` is not currently an available check.

### Nothing in CI measures coverage, and nothing in the repo ever has

CI's check stage runs `go test ./...` — no `-cover`, no profile, no threshold.
*Evidence:* `.gitlab-ci.yml:53`; the whole check job is `.gitlab-ci.yml:40-68`.

`grep -rln "coverprofile\|covermode\|go tool cover"` across `*.sh`, `*.yml`,
`*.yaml` and `*.go` returns **nothing**. `Taskfile.yml:65-71`'s `test` target is
also a bare `go test ./...`.

Coverage is deterministic across runs, so a ratchet is viable: `app` 12.6%,
`wshub` 7.3%, `librespot` 9.8% reproduced identically on two consecutive
`-count=1` runs.

Meanwhile `app.go` grows. Line count at the last commit of each month:

| Month | `app/app.go` lines |
|---|---:|
| 2026-05 | 2003 |
| 2026-07 | 2687 |
| 2026-08 | 2856 | 
| 2026-09 (@ `50be837`) | 3602 |

+746 lines in the first eight days of September alone.

### The event hub is 156 lines and drops frames silently

`internal/wshub` is the production `app.Emitter` — `Emit` is a one-line
forwarder to `Broadcast` (`internal/wshub/wshub.go:80`). At 7.3%, per function:

| Function | Line | Coverage |
|---|---|---:|
| `New` | `:51` | 100.0% |
| `Broadcast` | `:60` | 0.0% |
| `Emit` | `:80` | 0.0% |
| `register` | `:82` | 0.0% |
| `unregister` | `:88` | 0.0% |
| `ServeHTTP` | `:100` | 8.3% |

Its single test asserts only that a cross-origin `/ws` upgrade is rejected
(`internal/wshub/wshub_test.go`). The entire fan-out path is unexercised.

`Broadcast` drops a frame for any client whose 64-deep send buffer is full, and
logs it (`internal/wshub/wshub.go:66-72`, buffer at `:119`). That is a silent
failure in the sense of standing constraint 5 — a dropped `playback:state` is
re-sent by the next 2s poll, but a dropped `session:state` is not re-sent by
anything, so the connection banner would stay wrong until the next lifecycle
transition. **This is reasoning about the code, not an observed failure** — see
"Could not verify".

### The reconnect schedule the audit's C-3 wants to verify

`reconnectBackoff = {2s, 5s, 15s, 60s}` at `app/app.go:94-99`, confirming the
schedule C-3 says the observed intervals must match. `scheduleReconnect`
(`app/app.go:3504`, 37 statements, 0%) is unreachable from a test for three
reasons stacked: it returns immediately when `a.librespot == nil`
(`:3505-3507`), it dereferences `a.auth` (`:3509`), and its goroutine sleeps on
`time.After(delay)` (`:3541`) — so even once reachable, walking the full
schedule costs 82 wall-clock seconds.

`app/app.go` has 12 wall-clock call sites total: 5 `time.Now()`, 3 `time.After(`,
2 `time.NewTicker(`, 1 `time.Sleep(`, 1 `time.AfterFunc(`.

`scripts/netcut.sh` already exists to blackhole Spotify traffic for a fixed
window — so the *manual* C-3 path has tooling. What is missing is the automated
half.

### Toolchain split between here and CI

Local Go is **1.27.1**; CI's image is **golang:1.26-trixie**; `go.mod` says
`go 1.26.3`.
*Evidence:* `go version`; `.gitlab-ci.yml:27`; `go.mod:3`.

Every coverage number in this document was produced under go1.27.1 locally.

Also: the fan-out brief states there is no go-task on this machine. That is no
longer true — `/home/kaylin/go/bin/task`, version 3.51.1. Nothing in this plan
depends on it either way; the proposals below are raw `go` commands so they run
identically in CI and locally.

## Target state

Concretely, "done" is:

1. **`scripts/check-coverage.sh` runs in CI's check stage and fails the job when
   any package listed in `scripts/coverage-floors.txt` reports coverage below
   its floor**, when a floored package reports no coverage at all (renamed, or
   its tests stopped compiling), or when a floored package's tests are deleted.
   Lowering a floor is a visible one-line diff in a tracked file that a reviewer
   has to approve — not a number that quietly drifts.
2. **`app/app.go` is under 2,600 lines**, with `pollPlayback`'s decision logic,
   the librespot event mapping, and the reconnect schedule living in their own
   files as free functions over narrow interfaces — the shape
   `play_recovery.go` already uses.
3. **`aria.fm/app` is at or above 35% statement coverage**, and that figure is
   not inflated by tests of unreachable code.
4. **`aria.fm/internal/wshub` is at or above 70%**, with the frame-drop path
   asserted rather than assumed.
5. **The reconnect backoff schedule is asserted against `{2s, 5s, 15s, 60s}` by
   a test that runs in under a second**, because the clock is injected. This is
   the unit-level half of C-3; it does not replace C-3's recording, and the plan
   does not claim it does.
6. **`cmd/aria-server` has a golden test pinning the 81-endpoint `/api`
   surface**, so removing an exported `App` method fails CI instead of 404ing at
   runtime.
7. **`AGENTS.md` documents the ratchet** — where floors live, how to raise one,
   and that lowering one needs an argument in the commit message.

Explicitly not claimed as done by this plan: that transport works against a live
session (C-1), that a real network drop recovers (C-3's recording), or that the
local surface rejects what it should (C-6). Those need a running app and are
other workers' items. This plan builds the seams that make writing their
assertions possible.

## Work items

| ID | Title | Size | Owner | Depends on | Proof artifact | Verification method |
|---|---|---|---|---|---|---|
| w2-backend-seams-01 | Pin the `/api` surface with a golden test | S | agent | — | `cmd/aria-server/testdata/api-surface.txt` (81 lines) + passing `TestAPISurfaceMatchesGolden` | Delete one exported `App` method in a scratch worktree, confirm the test fails naming it; restore; confirm it passes. Failure demonstrated, not asserted. |
| w2-backend-seams-02 | Coverage ratchet script, floors file, CI wiring | M | agent | — | `scripts/check-coverage.sh`, `scripts/coverage-floors.txt`, `.gitlab-ci.yml` diff, and a CI job log showing the 15 `ok:` lines | Run the script three ways: at baseline (exit 0), with one floor raised (exit 1, names the package), and with a floored package's tests removed (exit 1). All three already demonstrated locally — repeat in CI. |
| w2-backend-seams-03 | Narrow `auth` to a 4-method interface | S | agent | 01 | `go build ./...` clean + a test constructing `&App{auth: fakeAuth{}}` that reaches `pollPlayback`'s first branch | `go vet ./...` and the full suite pass; the golden surface test from 01 confirms no endpoint moved. |
| w2-backend-seams-04 | Test `freezePlayback` / `blankPlayback` through the existing `Emitter` seam | S | agent | — | `app/playback_state_test.go`; `aria.fm/app` coverage delta in the run log | `go tool cover -func` shows both functions above 90%, from a run other than the one that wrote them. |
| w2-backend-seams-05 | Extract and test the librespot event mapping | M | agent | 01, 03 | `app/librespot_events.go` + `_test.go`; `handleLibrespotEvent` coverage delta | Table test over all 9 event constants asserts emitted event name and state transition; `go tool cover -func` confirms the delta. |
| w2-backend-seams-06 | Inject the clock; assert the reconnect schedule | M | agent | 03, 05 | `app/clock.go`, `app/reconnect_test.go`; test wall time under 1s | Test asserts the observed delay sequence equals `{2s, 5s, 15s, 60s}` then `disconnected`, read from a fake clock's recorded sleeps — not from `reconnectBackoff` itself, which would be tautological. |
| w2-backend-seams-07 | Extract and test `pollPlayback`'s decision logic | L | agent | 03, 04, 06 | `app/playback_poll.go` + `_test.go`; `app/app.go` line count before/after | `app/app.go` under 2,600 lines; `aria.fm/app` at or above 35%; floors raised in the same commit so the ratchet locks the gain in. |
| w2-backend-seams-08 | Cover the wshub fan-out, including the frame drop | M | agent | 02 | `internal/wshub/wshub_test.go`; coverage delta to 70%+ | Drive a real `websocket.Dial` against an `httptest` server: assert a broadcast frame arrives, and that a client which never reads gets frames dropped while a healthy peer still receives — verified by the healthy client's received count, not by reading the hub's logs. |
| w2-backend-seams-09 | Cross-check the frontend's `rpc()` names against the `/api` surface | S | agent | 01, **plus the `AddToQueue` fix from the bug workstream** | `TestFrontendRPCNamesAreRegistered` passing | Test scans `frontend/src/lib/backend.ts` for `rpc<…>("Name"` and asserts each is in the golden surface. **Fails on `main` today by design** — it must land after `AddToQueue` is restored, or it red-lights CI for everyone. |
| w2-backend-seams-10 | Document the ratchet in `AGENTS.md` | S | agent | 02 | `AGENTS.md` diff | A reader who has not seen this plan can raise a floor and explain a lowering from the doc alone. Reviewed by someone other than the author. |

All ten are agent-owned. None needs the minisign key, a second physical machine,
real mobile hardware, or interactive OAuth consent — this is Go source, unit
tests, and a shell script. Item 09 has an owner-external dependency (another
workstream's bug fix), which is a sequencing constraint, not a human-ownership
one.

## Detail

### w2-backend-seams-01 — Pin the `/api` surface

**What changes.** A new `cmd/aria-server/api_surface_test.go` reflecting over
`reflect.TypeOf((*app.App)(nil))`, filtering through the existing
`excludedMethods` map (same package, so it is reused rather than duplicated),
sorting, and comparing against `testdata/api-surface.txt`. An `-update` flag
regenerates the golden file.

**Why.** The `/api` surface has exactly one producer — reflection at
`cmd/aria-server/main.go:299-305` — and one consumer that addresses it by
string (`frontend/src/lib/rpc.ts:30`). Nothing sits between them. That gap has
already cost this project a working feature: `4f6c4b4` removed
`App.AddToQueue` and CI stayed green. Every subsequent item in this plan moves
code around inside `package app`, so this test is the safety net that has to
exist first.

**Sharp edges.**
- Reflection needs no `App` instance — `reflect.TypeOf((*app.App)(nil))` gives
  the pointer method set directly. Verified: it yields 81 names, identical to
  the static grep of `func (a *App) [A-Z]…` minus the 3 excluded.
- The golden file freezes current behaviour *including its oddities*. It will
  record `RunNowPlaying` as a live `/api` endpoint — a method that pumps the
  macOS run loop and that the frontend never calls. Pinning it is not blessing
  it; flag it to whoever owns the trust boundary (C-6).
- Sort with Go's `sort.Strings`, not shell `sort` — they disagree on
  case-adjacent names (`GetAlbums`/`GetAlbumTracksAll`) under a non-C locale.
  Generate the golden file *from the test itself*, never by hand.
- Do not assert the count (81). A count assertion passes when one method is
  added and another removed.

### w2-backend-seams-02 — The coverage ratchet

**What changes.** `scripts/check-coverage.sh`, `scripts/coverage-floors.txt`
with a floor per package that currently has tests, and one line added to CI's
check job.

**Why.** The audit's finding is not that coverage is low but that it went where
testing was pleasant. A floor per package is what makes that structural: raising
`localorigin` from 100% is impossible, so the only way to move the number is to
test the packages that hold the product. And nothing currently stops the 6.6%
from becoming 5% next month — `app.go` has grown 746 lines since 2026-08-31.

Floors are per-package, not repo-wide. A single repo-wide number (currently
21.3%) can be raised by deleting an untested package and would not notice `app`
falling while `eq` rose.

**Sharp edges.**
- **Seed the floors from a CI run, not from this document.** Every number here
  came from go1.27.1; CI runs golang:1.26. The values are expected to match —
  statement counting is stable — but "expected" is what this audit exists to
  stop people writing. First CI run seeds; the numbers below are the prediction
  to check it against.
- Comparison needs an epsilon (`0.05`) — `go test` prints one decimal, and
  `12.6 < 12.6` is representation-dependent otherwise.
- The "floored package reports no coverage" branch is what closes the obvious
  loophole. A package whose tests are all deleted prints `? pkg [no test files]`
  with no `coverage:` token, so the `awk` yields empty and the script fails.
  Verified against `aria.fm/pkg/types`.
- The script adds a second full `go test ./...` to the job. Merge it with the
  existing one rather than running the suite twice — the diff below replaces
  `.gitlab-ci.yml:53` instead of appending after it.
- **`app`'s floor of 12.6% is partly coverage of dead code.** `pending_queue_test.go`
  exercises `withPending`, `dropSentPending`, `countQueued` and
  `countUserQueued`, all reached only through state that nothing writes any
  more. When the bug workstream restores `AddToQueue`, those paths become live
  again and the floor is honest. If instead someone deletes the dead code, `app`
  coverage *rises* (uncovered statements leave the denominator) and the ratchet
  is satisfied — which is correct, but should be understood, not discovered.

Verified locally, all four states:

```
ok: aria.fm/app                       12.6% >= 12.6%     … 15 packages, exit 0
error: aria.fm/app coverage 12.6% is below its floor 20.0%          exit 1
error: aria.fm/internal/gone has a coverage floor but reported no coverage   exit 1
error: aria.fm/pkg/types has a coverage floor but reported no coverage       exit 1
```

### w2-backend-seams-03 — Narrow `auth`

**What changes.** An `authenticator` interface in `package app` with the four
methods actually used, `App.auth` and `App.sessionAuth` retyped to it, and
`New`'s first two parameters widened. `*auth.Manager` satisfies it unchanged —
no edits under `internal/auth`.

**Why.** It is the single highest-leverage seam in the package. Seven
dereferences with no nil guard sit at the head of `pollPlayback`,
`scheduleReconnect`, `fastRestart` and `Startup` — four of the largest
uncovered functions. Every other dependency already degrades to nil.

**Sharp edges.**
- Add a nil guard alongside the interface. An interface makes the dependency
  *fakeable*; it does not make `&App{}` safe, and 25 existing test literals set
  no dependencies at all. `IsSignedIn` on a nil `authenticator` should read
  false, matching how `a.librespot == nil` already reads as "no session".
- `New`'s signature changes, but there is exactly one call site
  (`cmd/aria-server/main.go:149`) and one test caller
  (`app/whatsnew_test.go:35`, already passing nils).
- Interfaces go in `package app`, consumer-side, matching
  `play_recovery.go:17-28`. Do not add them to `internal/auth`.
- No exported `App` method changes, so item 01's golden file must be untouched
  by this commit. If it changes, something went wrong.

### w2-backend-seams-04 — `freezePlayback` / `blankPlayback`

**What changes.** A new `app/playback_state_test.go` with a recording
`Emitter`. No production code changes at all.

**Why.** These two functions are 59 statements at 0% coverage, and they are
**already testable today** — the seam exists and nobody used it. `emitEvent` is
nil-safe (`app/app.go:346-350`), `pushMPRISState` returns early on
`a.mpris == nil` (`:528-530`), and `pushNowPlayingState` returns early on a nil
atomic pointer (`:579-583`). So `&App{lastState: …, emit: &fakeEmitter{}}`
reaches both in full.

Doing this first, before any refactor, is deliberate: it demonstrates the
coverage gain is available from *writing tests*, and separates that from the
gain that needs *structural change*. It also makes the `aria.fm-2ve` freeze
behaviour — currently asserted nowhere — a regression test.

**Sharp edges.**
- Assert the emitted payload, not just the call count. `freezePlayback`'s
  contract is that it emits a copy with `IsPlaying` false while leaving the
  original untouched (`app/app.go:2992-2995`); a call-count assertion passes
  even if it emits the live pointer.
- Assert the dedup: `blankPlayback` must emit once and then no-op
  (`app/app.go:3013-3017`). That is the whole reason it exists.
- The `Emitter` fake needs a mutex. `blankPlayback` is called from the
  `emitLoop` goroutine in production; a test that races here is worse than no
  test. Run these under `-race`.

### w2-backend-seams-05 — The librespot event mapping

**What changes.** `handleLibrespotEvent` (97 statements, 0%) splits into a pure
`eventName(eventType int) (string, bool)` mapping plus the side-effecting
dispatch, in a new `app/librespot_events.go`.

**Why.** It is the FFI bridge the audit names, and the largest single function
after `pollPlayback`. The mapping half is a pure function over 9 constants and
is trivially testable; the dispatch half becomes testable once 03 lands. Its
`default` branch logs and returns without emitting — the exact silent-path shape
standing constraint 5 targets — and nothing asserts that today.

**Sharp edges.**
- The dispatch fires four `go` statements (`resolveAriaDeviceID`,
  `pinSpotifyVolume`, `resumeAfterReconnect`, `fastRestart`) at
  `app/app.go:3273,3278,3286,3377`. A test asserting state after the call races
  them. Assert the *synchronous* effects — emitted name, `sessionState`,
  `playerStopped` — and leave the goroutines to items that inject the clock.
- `EventPlaybackEnded` routes to either `fastRestart` or `scheduleReconnect`
  depending on `pendingApplyRestart` (`app/app.go:3370-3381`). That branch is
  the Preferences-Apply path, and it is worth a test of its own — it is how
  "Apply" is distinguished from a network drop.
- Keep `handleLibrespotEvent` a method on `App` with the same name. It is
  unexported, so item 01's golden file is unaffected, but it is registered as
  the FFI callback (`RegisterEventHandler`) and the indirection matters.

### w2-backend-seams-06 — Clock injection and the reconnect schedule

**What changes.** A `clock` interface (`Now() time.Time`,
`After(time.Duration) <-chan time.Time`) with a package-level default, an `App`
field defaulting to the real clock in `New`, and the 12 wall-clock sites in
`app/app.go` routed through it. Then `app/reconnect_test.go` walks the schedule.

**Why.** This is the unit-level half of contract C-3, which names a test that
`aria.fm-a8t` was closed without running — and `aria.fm-a8t`'s close reason is
the bare "Closed" the audit counts among its 43%. With a real clock, walking
`{2s, 5s, 15s, 60s}` costs 82 seconds and nobody will run it.

**Sharp edges.**
- **This does not satisfy C-3 and must not be reported as satisfying it.** C-3
  requires the drop induced at the interface, with a timestamped recording. A
  fake clock proves the schedule the code *implements*; it cannot prove the
  banner appears. The honest framing: this closes the "what does the code do"
  half so the recording only has to settle the "what does the user see" half.
- **Do not assert against `reconnectBackoff`.** Comparing observed delays to
  the same slice the code reads is a tautology that passes if someone edits the
  schedule. Write `{2 * time.Second, 5 * time.Second, 15 * time.Second,
  60 * time.Second}` literally in the test, so changing the schedule forces a
  deliberate test edit — standing constraint 4 in mechanical form.
- Assert the terminal transition too: attempt 5 must reach `disconnected` with
  `NextRetryInMs` 0 (`app/app.go:3531-3533`).
- The `reconnectGen` staleness check (`app/app.go:3544-3549`) is the subtle part
  — a user retry mid-backoff must strand the in-flight goroutine. Test it
  directly; it is the kind of concurrency bookkeeping that is right until
  someone touches it.
- 12 call sites is a wide-ish diff for a mechanical change. Land it as its own
  commit with no behaviour change, so a reviewer can read it as a substitution.

### w2-backend-seams-07 — `pollPlayback`

**What changes.** The largest uncovered function (99 statements) splits: the
decision logic — is the state changed, should it freeze, blank, or publish —
becomes free functions in `app/playback_poll.go` over `stateProber` (which
already exists at `play_recovery.go:23`), leaving `pollPlayback` as fetch,
decide, apply.

**Why.** It is the single biggest coverage win available, and it is the code
behind several of the audit's "works, but not really" bugs — the now-playing bar
absent on cold load, connectivity loss blanking the library. It needs exactly
two dependency methods: `auth.IsSignedIn` (item 03) and `api.GetPlaybackState`.

**Sharp edges.**
- Do this **last** among the extractions. It reads and writes 10+ `App` fields
  under `a.mu`, and every earlier item reduces what has to move at once.
- The mutex discipline is load-bearing and easy to break silently. Several
  fields carry "Guarded by mu" comments (`app/app.go:186,191,196,…`) and
  `noteUserQueuedLocked` encodes the contract in its name. Extracted functions
  should take values, not `*App`, so there is no question about what holds the
  lock.
- `stateChanged` (`app/app.go:3071`) is the natural first extraction and is
  nearly pure already.
- Line-count target: `app/app.go` under 2,600. Items 05, 06 and 07 move roughly
  350-450 lines between them; the rest of the gap is the dead queue-parking
  code, whose disposition belongs to the bug workstream.
- Raise the `app` floor in the same commit. A coverage gain that is not written
  into `coverage-floors.txt` is not ratcheted, and the next change can spend it.

### w2-backend-seams-08 — wshub fan-out

**What changes.** `internal/wshub/wshub_test.go` gains tests that drive a real
WebSocket client against an `httptest` server: registration, a broadcast
arriving, unregister on disconnect, and the slow-client frame drop.

**Why.** wshub is the production `Emitter` — every `session:state`,
`playback:state` and `queue:state` the frontend sees passes through
`Broadcast`, which is at 0.0%. The package is 156 lines with 6 functions, so
70% is a small, self-contained job with no refactor needed. `coder/websocket`
is already a direct dependency (`go.mod:7`).

**Sharp edges.**
- The frame-drop test must assert from **outside** the hub: a healthy client's
  received count, with a second client that never reads. Asserting on the log
  line `wshub: client send buffer full` is the hub reporting on itself, which
  standing constraint 3 rules out.
- Filling a 64-deep buffer needs 65 broadcasts and careful ordering. Prefer
  constructing a `client` with a small buffer directly — same package, so the
  unexported type is reachable — over racing the real one.
- `unregister` closes `c.send` (`internal/wshub/wshub.go:93`). A double
  unregister would panic on a closed channel; the `if _, ok` guard prevents it.
  Test that path — `ServeHTTP` defers `unregister` while the read goroutine can
  also trigger teardown.
- Run under `-race`. This is the one package here whose whole job is
  concurrency.

### w2-backend-seams-09 — Frontend/backend name cross-check

**What changes.** A test in `cmd/aria-server` that reads
`../../frontend/src/lib/backend.ts`, extracts `rpc<…>("Name"` occurrences by
regexp, and asserts each name is in the golden surface from item 01.

**Why.** Item 01 catches an endpoint disappearing. This catches the other half —
a caller referring to an endpoint that does not exist — which is the exact
shape of the `AddToQueue` regression. Together they close the loop that
TypeScript cannot, because the method name is a string.

**Sharp edges.**
- **It fails on `main` today.** That is the correct result: `AddToQueue` is
  genuinely missing. It must land *after* the bug workstream restores the
  method, or it red-lights CI for every other worker. Sequencing, not
  optionality — and do not "fix" it by adding `AddToQueue` to an allowlist.
- Scope the scan to `frontend/src/lib/backend.ts`. Every `rpc()` call in the
  tree today goes through that one module; scanning all 70 files invites false
  positives from prop names like `onAddToQueue`.
- A Go test reading across into the frontend tree is unusual. It is justified
  because the contract genuinely spans the boundary and nothing else can see
  both sides. Skip cleanly with `t.Skip` if the file is absent, so the test does
  not break a Go-only checkout.
- This will not catch a name built by string concatenation. Nothing does that
  today; if it starts, this test silently weakens.

### w2-backend-seams-10 — Document the ratchet

**What changes.** A short section in `AGENTS.md`.

**Why.** The audit's PARTIAL finding is precisely this: the project already
knows the right practice, it lives in a memory file, and "a habit that lives in
a memory file protects the sessions that read it and no others." A ratchet
nobody can find gets deleted the first time it is inconvenient.

**Sharp edges.**
- Say what a *legitimate* lowering looks like, or the rule reads as "never lower
  a floor" and the first real case becomes an argument. Deleting dead code
  raises coverage; deleting a well-tested package lowers the repo total
  legitimately. Name both.
- Keep it to the mechanism. `AGENTS.md` is already long, and the reasoning lives
  in this document.

## Proposed diffs

Not applied. `scripts/check-coverage.sh` and its floors file were prototyped and
run against this tree from the scratchpad; the four exit-state results in
"Current state" are from those runs.

### w2-backend-seams-02 — `scripts/check-coverage.sh` (new)

```diff
--- /dev/null
+++ b/scripts/check-coverage.sh
@@
+#!/usr/bin/env bash
+# Refuse a change that lowers Go statement coverage on a package that already
+# has a floor. app/app.go reached 3602 lines at 6.6% because nothing ever said
+# no; this is the thing that says no (<bead>).
+#
+# Floors live in scripts/coverage-floors.txt, one "package<TAB>percent" per
+# line. Raising a floor is a normal commit. Lowering one is a visible diff in a
+# tracked file that a reviewer has to approve — which is the whole mechanism.
+#
+# A floored package that reports no coverage at all fails too: that is what a
+# rename, a broken build, or a deleted test file looks like from here.
+#
+# Usage: scripts/check-coverage.sh
+set -euo pipefail
+cd "$(dirname "$0")/.."
+
+FLOORS="${FLOORS:-scripts/coverage-floors.txt}"
+OUT="$(mktemp)"; trap 'rm -f "$OUT"' EXIT
+
+# One suite run serves both purposes: this is the project's `go test ./...`,
+# not a second pass on top of it.
+go test ./... -count=1 -cover 2>&1 | tee "$OUT" >&2
+
+fail=0
+while IFS=$'\t' read -r pkg floor; do
+  case "$pkg" in ''|\#*) continue ;; esac
+  got="$(awk -v p="$pkg" '$2==p && /coverage:/ {for(i=1;i<=NF;i++) if($i=="coverage:") print $(i+1)}' "$OUT" | tr -d '%')"
+  if [ -z "$got" ]; then
+    echo "error: $pkg has a coverage floor but reported no coverage" >&2
+    echo "       (package renamed, or its tests stopped compiling)" >&2
+    fail=1; continue
+  fi
+  # go test prints one decimal; the epsilon keeps an exact-match floor from
+  # tripping on float representation.
+  if awk -v g="$got" -v f="$floor" 'BEGIN{exit !(g+0 < f-0.05)}'; then
+    echo "error: $pkg coverage ${got}% is below its floor ${floor}%" >&2
+    echo "       add tests, or argue the floor down in $FLOORS" >&2
+    fail=1
+  else
+    printf 'ok: %-32s %5s%% >= %s%%\n' "$pkg" "$got" "$floor" >&2
+  fi
+done < "$FLOORS"
+exit "$fail"
```

### w2-backend-seams-02 — `scripts/coverage-floors.txt` (new)

Tab-separated. **Seed these from the first CI run, not from this file** — these
are the go1.27.1 local values, offered as the prediction to check that run
against.

```diff
--- /dev/null
+++ b/scripts/coverage-floors.txt
@@
+# package<TAB>floor%   — enforced by scripts/check-coverage.sh (<bead>).
+# Raise freely. Lowering one needs a reason in the commit message.
+# Seeded 2026-09-10 from main@50be837.
+aria.fm/app	12.6
+aria.fm/cmd/aria-server	24.0
+aria.fm/internal/audio	4.9
+aria.fm/internal/audio/eq	94.6
+aria.fm/internal/auth	50.3
+aria.fm/internal/imgproxy	84.2
+aria.fm/internal/librespot	9.8
+aria.fm/internal/localorigin	100.0
+aria.fm/internal/radio	91.8
+aria.fm/internal/settings	78.5
+aria.fm/internal/store	36.4
+aria.fm/internal/updater	31.1
+aria.fm/internal/webapi	33.8
+aria.fm/internal/whatsnew	96.7
+aria.fm/internal/wshub	7.3
```

### w2-backend-seams-02 — `.gitlab-ci.yml`

Replaces the bare `go test ./...` at line 53 rather than adding a second suite run.

```diff
--- a/.gitlab-ci.yml
+++ b/.gitlab-ci.yml
@@ -50,7 +50,10 @@
     # go test compiles everything + runs the high-confidence vet subset.
     # Full `go vet ./...` is skipped: it flags long-accepted warnings
     # (godbus Seek signature, FFI unsafe.Pointer) that aren't bugs.
-    - go test ./...
+    # check-coverage.sh IS the `go test ./...` run — it tees the same suite and
+    # then enforces scripts/coverage-floors.txt, so a change that drops a
+    # package's coverage fails here instead of being noticed a month later.
+    - scripts/check-coverage.sh
```

### w2-backend-seams-01 — `cmd/aria-server/api_surface_test.go` (new)

```diff
--- /dev/null
+++ b/cmd/aria-server/api_surface_test.go
@@
+package main
+
+import (
+	"flag"
+	"os"
+	"reflect"
+	"sort"
+	"strings"
+	"testing"
+
+	"aria.fm/app"
+)
+
+var updateGolden = flag.Bool("update", false, "rewrite testdata/api-surface.txt")
+
+// The /api surface has exactly one producer — registerAPI reflecting over
+// App's exported methods — and one consumer that addresses it by string
+// (frontend/src/lib/rpc.ts). Nothing between them can see both sides, so
+// removing an exported method deletes an endpoint and nothing complains until
+// a user clicks the thing. That already happened once: 4f6c4b4 dropped
+// App.AddToQueue while the frontend kept POSTing /api/AddToQueue.
+//
+// This makes the surface an artifact that has to be changed on purpose.
+// Regenerate: go test ./cmd/aria-server -run TestAPISurface -update
+func TestAPISurfaceMatchesGolden(t *testing.T) {
+	const golden = "testdata/api-surface.txt"
+
+	// No App instance needed — the pointer method set is a property of the
+	// type. Filter through the same map registerAPI uses, not a copy.
+	rt := reflect.TypeOf((*app.App)(nil))
+	names := make([]string, 0, rt.NumMethod())
+	for i := 0; i < rt.NumMethod(); i++ {
+		if n := rt.Method(i).Name; !excludedMethods[n] {
+			names = append(names, n)
+		}
+	}
+	sort.Strings(names)
+	got := strings.Join(names, "\n") + "\n"
+
+	if *updateGolden {
+		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
+			t.Fatalf("write %s: %v", golden, err)
+		}
+		t.Logf("wrote %s (%d endpoints)", golden, len(names))
+		return
+	}
+
+	want, err := os.ReadFile(golden)
+	if err != nil {
+		t.Fatalf("read %s: %v", golden, err)
+	}
+	if got == string(want) {
+		return
+	}
+
+	// Name what moved. A bare "files differ" sends the reader to a 81-line
+	// diff to find one word.
+	inGolden := map[string]bool{}
+	for _, n := range strings.Fields(string(want)) {
+		inGolden[n] = true
+	}
+	for _, n := range names {
+		if !inGolden[n] {
+			t.Errorf("new /api endpoint %q is not in %s", n, golden)
+		}
+		delete(inGolden, n)
+	}
+	for n := range inGolden {
+		t.Errorf("/api endpoint %q vanished — the frontend may still call it; "+
+			"check frontend/src/lib/backend.ts before regenerating", n)
+	}
+	t.Logf("intentional? regenerate with: go test ./cmd/aria-server -run TestAPISurface -update")
+}
```

### w2-backend-seams-01 — `cmd/aria-server/testdata/api-surface.txt` (new)

Generated, not hand-written. Full content, verified by reflection over
`*app.App` at `50be837` (81 lines):

```
ActiveRadioSeed
AddTracksToPlaylist
ApplyUpdate
ChangePlaylistDetails
CheckForUpdate
CheckFollowingArtists
CheckSavedAlbums
CheckSavedPlaylist
CheckSavedTracks
ClearCache
CreatePlaylist
DismissWhatsNew
FollowArtists
FollowPlaylist
GetAccountProfile
GetAlbum
GetAlbumTracksAll
GetAlbums
GetArtist
GetArtistAlbums
GetArtistMonthlyListeners
GetArtistRelated
GetArtistTopTracks
GetArtists
GetCacheStats
GetCurrentTrack
GetCurrentUserID
GetEQBands
GetEQPresets
GetFollowedArtistsAll
GetLocalVolume
GetLyrics
GetMyPlaylistsAll
GetPlaybackState
GetPlaylist
GetPlaylistTracksAll
GetQueue
GetSavedAlbumsAll
GetSavedTracks
GetSavedTracksAll
GetSessionState
GetSettings
GetStation
GetVersion
GetWhatsNew
IsManagedInstall
IsSignedIn
LogFrontend
Next
Pause
PendingWhatsNew
Play
PlayFromLibrary
PlayQueueAt
PlayStation
Previous
RemoveSavedAlbums
RemoveSavedTracks
Resume
RetryConnect
RunNowPlaying
SaveAlbums
SaveTracks
Search
Seek
SetAutoCheckUpdates
SetAutoplay
SetEQ
SetHotkeyHints
SetRepeat
SetShuffle
SetVolume
SetWhatsNewAutoShow
SettingsPath
ShuffleLibrary
SignIn
SignOut
StartRadio
UnfollowArtists
UnfollowPlaylist
UpdateCacheLimit
```

### w2-backend-seams-03 — `app/app.go`, the `auth` seam

```diff
--- a/app/app.go
+++ b/app/app.go
@@
+// authenticator is the slice of *auth.Manager that App drives. Narrowed so
+// session and polling policy can be exercised against a scripted fake — the
+// same shape play_recovery.go uses for the webapi client (<bead>).
+//
+// Nil-safe at the call sites: a zero App reads as signed out, matching how a
+// nil librespot or audio player already degrades rather than panics.
+type authenticator interface {
+	IsSignedIn() bool
+	SignIn(ctx context.Context) error
+	SignOut() error
+	GetAccessToken(ctx context.Context) (string, error)
+}
+
+// signedIn is the nil-safe read. Seven call sites dereferenced a.auth
+// directly, which is why every one of them was unreachable from a test.
+func (a *App) signedIn() bool {
+	return a.auth != nil && a.auth.IsSignedIn()
+}
+
 type App struct {
 	ctx    context.Context
 	cancel context.CancelFunc
 	emit   Emitter
 
-	auth *auth.Manager
+	auth authenticator
 	// sessionAuth holds the second grant, minted by librespot's client-id
 	// and used ONLY to start the librespot session — the Web API refuses
 	// to serve it at any useful rate, and spclient refuses the Web API's
 	// token. See auth.SessionClientID for the full why.
-	sessionAuth *auth.Manager
+	sessionAuth authenticator
```

```diff
@@ func New(
-func New(
-	authMgr *auth.Manager,
-	sessionAuthMgr *auth.Manager,
+func New(
+	authMgr authenticator,
+	sessionAuthMgr authenticator,
 	api *webapi.Client,
```

Then the seven dereferences become `a.signedIn()`:

```diff
@@ func (a *App) pollPlayback() {
 func (a *App) pollPlayback() {
-	if !a.auth.IsSignedIn() {
+	if !a.signedIn() {
 		return
 	}
```

...and identically at `app/app.go:377`, `:1102`, `:1122`, `:3481`, `:3509`,
`:3546`. `*auth.Manager` satisfies `authenticator` as written, so
`cmd/aria-server/main.go:149` compiles unchanged.

### w2-backend-seams-06 — the clock seam

```diff
--- /dev/null
+++ b/app/clock.go
@@
+package app
+
+import "time"
+
+// clock is the seam over wall time. The reconnect schedule is 2s/5s/15s/60s,
+// so asserting it against the real clock costs 82 seconds and therefore never
+// runs — which is how aria.fm-a8t came to be closed with the schedule never
+// exercised (<bead>).
+type clock interface {
+	Now() time.Time
+	After(d time.Duration) <-chan time.Time
+}
+
+type realClock struct{}
+
+func (realClock) Now() time.Time                         { return time.Now() }
+func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
+
+// clk is nil-safe so the many &App{} literals in the tests keep working.
+func (a *App) clk() clock {
+	if a.clock == nil {
+		return realClock{}
+	}
+	return a.clock
+}
```

```diff
--- a/app/app.go
+++ b/app/app.go
@@ func (a *App) scheduleReconnect() {
 	go func() {
 		select {
 		case <-a.ctx.Done():
 			return
-		case <-time.After(delay):
+		case <-a.clk().After(delay):
 		}
```

### w2-backend-seams-10 — `AGENTS.md`

```diff
--- a/AGENTS.md
+++ b/AGENTS.md
@@
+## Coverage floors
+
+`scripts/check-coverage.sh` runs in CI and fails the check job when a package
+drops below its floor in `scripts/coverage-floors.txt`. It also fails when a
+floored package reports no coverage at all — a rename, a broken build, or a
+deleted test file.
+
+- **Raising a floor** is a normal commit. Do it in the same commit as the tests
+  that earned it, or the next change spends the gain.
+- **Lowering a floor** needs a reason in the commit message. Two are legitimate:
+  deleting a well-tested package (the floor goes with it), and splitting one
+  package into two. "The new code is hard to test" is not one — that is the
+  finding the floors exist to surface.
+- Run it locally the same way CI does: `scripts/check-coverage.sh`.
```

## Risks and open questions

**The floors were measured on a different Go than CI runs.** Local go1.27.1,
CI golang:1.26, `go.mod` says 1.26.3. Statement counting is stable across minor
versions in practice, but the 0.05 epsilon leaves no room if it is not. Seed the
file from the first CI run and treat this document's numbers as the prediction.
If they differ at all, that is worth understanding before the gate is trusted.

**`app`'s 12.6% floor partly measures unreachable code.** `pending_queue_test.go`
covers paths that nothing writes to any more. Whichever way the bug workstream
resolves `AddToQueue` — restoring the method or deleting the parking machinery —
the `app` floor should be re-seeded in that same commit rather than left to mean
something different than it did when written.

**A floor is satisfiable by deleting uncovered code.** Removing 500 uncovered
statements from `app.go` raises the percentage without a single new test. For
this workstream that is mostly the desired behaviour — extraction is the goal —
but it means the floors alone cannot prove tests were written. The line-count
target in item 07 and the per-function coverage deltas in items 04-08 are what
distinguish the two.

**Item 09 cannot land on `main` as it stands.** It depends on another
workstream's fix. If that fix does not come, the choice is to hold item 09 or
land it skipped — and a skipped test that everyone forgets is worse than none.
Flag it to the orchestrator as a real cross-workstream dependency rather than
letting it quietly slip.

**`RunNowPlaying` is reachable over `/api` and the frontend never calls it.**
Verified by set-differencing the reflected surface against the frontend's `rpc`
names. Item 01 pins it in place, which is the correct conservative move for a
test whose job is detecting change — but it means the golden file records
something that may want removing. That decision belongs with C-6's owner, not
here.

**Open: should the ratchet gate on per-function coverage, not just per-package?**
Package-level floors let `app` reach 35% while `scheduleReconnect` stays at 0%,
because 35% of 1,717 statements can come from anywhere. Per-function floors
would bind harder and cost much more to maintain. Recommendation: package floors
now, and revisit only if `app` climbs while the named functions in the C-1/C-3
contracts stay dark.

**Open: does the `authenticator` seam belong on `App` or in `internal/auth`?**
This plan puts it consumer-side in `package app`, matching
`play_recovery.go:17-28`. The alternative — exporting an interface from
`internal/auth` — would let `cmd/aria-server` use it too. Not needed for
anything in this plan; noted so the next person does not re-litigate it silently.

## Could not verify

- **Every coverage number here is from go1.27.1 on this machine, not from CI.**
  The gap is stated above; no CI run was triggered.
- **That `AddToQueue` visibly fails in the running app.** I verified the
  endpoint is not registered and the frontend calls it — statically, from
  source. I did not launch aria.fm (the brief forbids it), so the user-facing
  symptom is inferred, not observed. The 404 most likely surfaces as a toast
  rather than silently, since `runQuiet` (`frontend/src/App.tsx:412-424`)
  suppresses only 403 "Restriction violated" and session-unhealthy errors — but
  I did not confirm which branch a 404 takes.
- **That the dead `pendingQueue` path has a user-visible consequence.** I
  verified there is no writer. Whether the queue badge now always reads zero,
  and whether anything else in the UI depends on it, was not confirmed against
  a running app.
- **That a dropped `session:state` frame leaves the banner permanently stale.**
  This is read off the code — nothing re-sends `session:state` outside a
  lifecycle transition — not observed. Establishing it is item 08's job.
- **That `golangci-lint`'s `unused` would have caught the orphaned
  `noteUserQueuedLocked`.** It panics against this tree (go1.26-built binary vs
  a go1.27 file), so it was never run to completion. The claim that no
  configured linter catches it *is* verified: there is no `.golangci*` config
  and CI runs only `go test ./...`.
- **The Size estimates (S/M/L)** are judgement from reading the code, not
  measured against anything. Item 07 in particular could be materially larger
  than L suggests once the mutex discipline is worked through.
- **That items 03-07 leave the `/api` surface unchanged.** This is the design
  intent and item 01 is the mechanism that would prove it, but no refactor was
  performed, so it is a prediction.
- **`app/app.go` under 2,600 lines after items 05-07** is a target, not a
  measurement. The estimate assumes 350-450 lines move; nothing was moved.
- **The proposed Go test files were not compiled.** The ratchet shell script was
  run against this tree in all four exit states, and the golden-surface
  reflection was executed from a throwaway module (`replace aria.fm => …`,
  yielding the 81 names reproduced above). The test files themselves —
  `api_surface_test.go`, `clock.go`, the `authenticator` diff — are written from
  the verified reflection output and the real signatures, but were never built.
