# w1 — An automated proof harness for the front end

Worker: `w1-frontend-proof`. Repo `/home/kaylin/Projects/aria.fm`, `main @ 50be837`.
Remediates the audit digest at `docs/planning-artifacts/audit-remediation/00-audit-digest.md`.

## Scope

A proof harness for the aria.fm front end and the Electron shell that renders it:
which frameworks, how an Electron end-to-end driver is wired, which behaviours get
covered first, how it attaches to CI, and — the part that decides whether any of it
matters — how it fails a build. In scope: the 15,690 lines of TypeScript under
`frontend/src`, the HTTP/WebSocket contract that layer speaks to the Go sidecar, the
served-bundle identity check, and the CI job that runs the lot. Out of scope: Go
package coverage, the `app/app.go` orchestration core, updater/asset-signing work,
close-reason discipline, and the security probes of C-6 — those belong to sibling
workers. This plan produces no code; every change below is a proposal.

## Current state

**There are zero automated tests over the front end, and there never have been.**
70 `.ts`/`.tsx` files under `frontend/src` totalling 15,690 lines; a search for
`*.test.*` / `*.spec.*` anywhere under `frontend/` (excluding `node_modules`)
returns nothing.

```
$ find frontend/src -name '*.ts' -o -name '*.tsx' | wc -l          → 70
$ find frontend/src \( -name '*.ts' -o -name '*.tsx' \) -exec cat {} + | wc -l  → 15690
$ find frontend -path frontend/node_modules -prune -o \( -name '*.test.*' -o -name '*.spec.*' \) -print  → (empty)
$ git log --oneline --all -- 'frontend/**/*.test.*' 'frontend/**/*.spec.*' 'frontend/playwright*'  → (empty)
```

The git-log result matters on its own: this is not a harness that decayed. No test
file has ever existed on any branch in this repo's front-end tree.

**No test-runner dependency is installed or declared.** `frontend/package.json:5-11`
declares five scripts — `dev`, `build`, `typecheck`, `preview`, `lint` — and no test
script. `frontend/package.json:12-30` lists no Vitest, Jest, Playwright, or Testing
Library entry. `frontend/node_modules/@playwright` does not exist.

**The declared lint script is dead.** `frontend/package.json:10` runs `eslint`, but
`eslint` is absent from `devDependencies` (`frontend/package.json:22-29`) and absent
from `node_modules`:

```
$ cd frontend && bun run lint
$ eslint . --ext ts,tsx --report-unused-disable-directives --max-warnings 0
/usr/bin/bash: line 1: eslint: command not found
error: script "lint" exited with code 127
```

`Taskfile.yml:96-100` exposes this as `frontend:lint`, and nothing in
`.gitlab-ci.yml` calls it. A lint gate exists on paper in two places and runs
nowhere.

**Typecheck is clean today**, so a new harness starts from a green baseline rather
than inheriting a backlog:

```
$ cd frontend && bun run typecheck
$ tsc --noEmit
typecheck-exit=0
```

**CI gates compilation only, and the frontend step is a build.**
`.gitlab-ci.yml:40-68` is the whole `check` job: fetch the cdylib (`:47`),
`bun install --frozen-lockfile && bun run build` (`:49`), `go test ./...` (`:53`),
two darwin cross-compiles (`:64-65`), and `(cd electron && npm ci && npm test)`
(`:68`). The frontend's only contribution is that `tsc && vite build` exits 0.
Nothing renders a component, clicks a control, or opens a window.

**The four Electron tests in CI cover the shell, not the app.** `electron/` holds
`shell-guard.test.js`, `sidecar-log.test.js`, `sidecar-reclaim.test.js`, and
`sidecar-supervisor.test.js`, run by `node --test` (`electron/package.json:9`).
These are pure-function unit tests of the shell's decision logic. No window is
opened by any of them.

**The frontend↔backend contract is a clean, narrow, and entirely unchecked seam.**
Every backend call goes through one function: `rpc()` at `frontend/src/lib/rpc.ts:30`
POSTs to `` `${BASE}/api/${method}` `` (`:33`) with a JSON body. `backend.ts` is the
only caller — 80 distinct method-name string literals. On the Go side,
`registerAPI` at `cmd/aria-server/main.go:288-306` walks `reflect.ValueOf(a)` over
`*app.App` and registers `POST /api/<MethodName>` for every exported method except
three (`excludedMethods`, `cmd/aria-server/main.go:250-254`). **The join is a string
on one side and reflection on the other. Nothing at compile time relates them.**

**That seam is broken right now, and I found it by checking.** Diffing the 80
frontend method names against the 84 exported `*app.App` methods:

```
$ comm -23 frontend-rpc-names.txt go-app-methods.txt
AddToQueue
```

`frontend/src/lib/backend.ts:389-391` posts to `/api/AddToQueue`. No `App.AddToQueue`
exists — `grep -rn "func .*AddToQueue" --include='*.go' .` returns exactly one hit,
`internal/webapi/client.go:921`, a method on `*webapi.Client`. That client is held as
the **named** field `api` on `App` (`app/app.go:142`), not embedded, so its methods
are not promoted onto `App` and `registerAPI` never sees it. The route does not
exist. `App.tsx:627` calls it through `runQuiet`, which pushes a toast for this class
of error (`App.tsx:430`) — so "Add to queue" reports a failure and never queues
anything. One grep-shaped check, running in under a second, catches it.

**The WebSocket event contract has the same shape and currently holds.** Twelve
topics are subscribed via `Events.On` across `frontend/src`
(`connect:connected`, `connect:error`, `connect:revoked`, `playback:state`,
`player:paused`, `player:playing`, `queue:state`, `radio:started`, `radio:stopped`,
`session:state`, `update:available`, `volume:local`). Each has at least one
non-test Go site. Frames are `{ event, data }`, dispatched at
`frontend/src/lib/wsEvents.ts:91-101`. Nothing enforces the correspondence; today it
happens to be intact.

**`aria.fm-31dr` reproduces from source reading, and its root cause is one missing
line.** The mount effect at `frontend/src/App.tsx:202-221` calls exactly six backend
methods — `GetVersion`, `IsSignedIn`, `GetSessionState`, `GetCacheStats`,
`GetSettings`, `PendingWhatsNew`. `GetPlaybackState` is not among them; `grep -n
"GetPlaybackState" frontend/src/App.tsx` returns no call site at all. The only feed
into `setPlayback` is the `Events.On("playback:state")` handler at `App.tsx:229`.
A client that loads between emits therefore renders no now-playing bar, exactly as
the bead describes — and the bead notes this is what blocks headless screenshot
verification of the transport.

**The bundle is content-hashed, so "the served hash" is mechanically checkable.**
`frontend/dist/index.html:7` references `/assets/index-meQX0wjt.js`; the matching
file exists in `frontend/dist/assets/`. Dev builds serve `frontend/dist` from disk
(`internal/webui/webui_disk.go`, `Assets()` returns nil); `-tags production`
`go:embed`s a staged copy (`internal/webui/webui_embed.go:15-16`). Comparing the
asset filename in the served `index.html` against the one on disk is a three-line
check, and it is the only thing that distinguishes a fresh bundle from a stale one.

**The shell will load an arbitrary listener in dev and refuses to in a package.**
`decideLoad` (`electron/shell-guard.js:24-28`) returns `{load:true}` for any
unpackaged build; a packaged build requires `spawnedOwnSidecar && sidecarAlive`
(`:29-43`). The origin is hardcoded: `SERVER_PORT = 34115`
(`electron/main.js:62-63`), and `ARIA_SERVER_BIN` overrides the sidecar path
(`electron/main.js:70,76`). Together these mean an **unpackaged** shell pointed at a
fixture sidecar is drivable end-to-end with no Spotify account.

**The UI is largely reachable by accessible name, with no test ids.**
`grep -r 'data-testid' frontend/src` → 0 files. `aria-label` appears 60 times across
18 files, including every `NowPlayingBar` transport control
(`NowPlayingBar.tsx:502` Previous, `:511` Pause/Resume, `:523` Next, `:494` shuffle,
`:531` repeat, `:617` Volume, `:348` Seek). Role+name selectors reach most of the
product without an instrumentation pass first.

**Precedent exists for a check that fails a build.** `scripts/check-asar.sh` was
written because 0.5.5 shipped a package missing `shell-guard.js`
(`scripts/check-asar.sh:1-11`), and it is invoked unconditionally from
`scripts/package-electron.sh:98,99,178`. That is the shape to copy.

**Local toolchain, measured:**

```
bun 1.4.0 · node v25.2.1 · npm 11.6.2 · go1.27.1 · /usr/bin/xvfb-run present
/usr/bin/chromium present · @playwright NOT-INSTALLED · eslint NOT-INSTALLED
```

**`aria.fm-zx8` is real and narrower than the gap.** `bd show aria.fm-zx8`: P0-5 of
`scripts/vm-mac-test.sh` is "a hardcoded TODO row … that never fails the run",
proposing `_electron.launch` E2E **in the mac VM**, parented to the macOS epic
`aria.fm-tkl`. It is the right idea scoped to one platform, and it is itself an
instance of the false-green failure this audit is about: a gate row that reports
without executing.

## Target state

Done means all seven of the following are true, and each is checkable by someone who
did not write it.

1. **`.gitlab-ci.yml` has a `frontend-proof` job in the `check` stage with no
   `allow_failure`.** It runs, in order: the contract check, the unit tier, the
   browser E2E tier, and the Electron shell smoke. A red run blocks the merge. A tag
   pipeline cannot reach `build:` with it red.

2. **A contract check relates the two sides of the `/api` and `/ws` seams and exits
   non-zero on drift.** Every `rpc<T>("X")` literal in `backend.ts` resolves to an
   exported `*app.App` method that `registerAPI` would expose; every
   `Events.On("topic")` resolves to a topic literal emitted somewhere in Go. It
   currently fails on `AddToQueue`, and that is the acceptance test for the check
   itself: it must go red before the fix and green after.

3. **A browser E2E tier drives the real built bundle.** Playwright (chromium) against
   `frontend/dist` served by `vite preview`, with `POST /api/*` and `/ws` supplied by
   fixtures held in-repo — no Spotify account, no Go process, no network. Scenario
   count is not the target; the named scenarios in `w1-frontend-proof-05` and `-06`
   are.

4. **Cold load with an active session renders the now-playing bar, proven by a test
   that fails on today's code.** `aria.fm-31dr` is closed by a spec, not by an
   observation. The spec must be demonstrated red against `50be837` before the fix
   lands.

5. **An Electron shell smoke test opens a real window on Linux CI.** `_electron.launch`
   on the unpackaged shell with `ARIA_SERVER_BIN` pointed at a fixture sidecar, under
   `xvfb-run`. Asserts a window opens, its title is `aria.fm`, the app root renders,
   the preload bridge is present, and quitting leaves no orphan process on 34115.
   `aria.fm-zx8` becomes "run the shared specs in the mac VM too", not a bespoke
   second harness.

6. **The served-bundle hash is verified by a script, not by reading a build log.**
   `scripts/verify-served-bundle.sh <origin>` fetches `index.html` from a running
   server, extracts the `/assets/index-*.js` name, compares it to `frontend/dist`, and
   exits non-zero on mismatch. The Electron smoke calls it. It is also the manual
   command an agent runs before claiming a frontend change is live.

7. **The harness cannot go green while carrying unexecuted work.** No `test.skip`,
   `test.fixme`, `test.only`, or `describe.skip` in a committed spec — grepped and
   enforced by the same script that does the contract check. This is the direct
   remedy for the `vm-mac-test.sh` P0-5 pattern.

Explicitly **not** claimed by any of this: mobile or responsive correctness. A
chromium viewport resize is device emulation, which has already produced a false pass
on this project. The harness must decline to make that claim in words, in the job
name, and in the report.

## Work items

| ID | Title | Size | Owner | Depends on | Proof artifact | Verification method |
|---|---|---|---|---|---|---|
| w1-frontend-proof-01 | Contract check: RPC names + WS topics + no-skipped-specs | S | agent | — | `scripts/check-frontend-contract.sh` output, both the red and green run captured | Run it on `50be837` (must exit non-zero naming `AddToQueue`) and on the fixed tree (must exit 0). Two runs, two exit codes, pasted. |
| w1-frontend-proof-02 | Close the `AddToQueue` contract break the check finds | S | agent | 01 | Diff plus the check's green run; a queue-add E2E scenario in 05 | E2E scenario asserts the fixture backend received `POST /api/AddToQueue`; the request log is written by the fixture, not by the app's own fetch layer |
| w1-frontend-proof-03 | Unit tier: pick a runner, prove it on Vite 8 / TypeScript 7, cover the pure lib modules | M | agent | — | `bun run test:unit` output with per-file results; the spike's version-compat notes | Runner executes against the repo's real `vite.config.ts` alias resolution; a deliberately broken assertion must fail the run before any spec is committed |
| w1-frontend-proof-04 | Browser E2E harness: Playwright config, `vite preview` web server, fixture backend (`page.route` + `page.routeWebSocket`) | M | agent | — | `playwright.config.ts`, `e2e/fixtures/`, and a first smoke run's HTML report | A scenario that stubs a wrong response must fail; the fixture must serve zero real network calls (Playwright network log shows no non-localhost request) |
| w1-frontend-proof-05 | First scenarios: cold load with active playback (`aria.fm-31dr`), transport controls, command palette, queue panel, preferences | M | agent | 04 | Playwright HTML report + trace per scenario | Cold-load spec demonstrated **red on `50be837`** and green after the fix; traces reviewed against the report, not the report alone |
| w1-frontend-proof-06 | Degraded-state scenarios: connection banner states, library does not blank or lose scroll (`aria.fm-qdud`), backend-down transport parking | M | agent | 04 | Playwright report + video per scenario | Each state is induced by the fixture WS (frame withheld / socket closed), never by calling a component setter; scroll offset asserted numerically before and after |
| w1-frontend-proof-07 | `scripts/verify-served-bundle.sh` — served asset hash vs `frontend/dist` | S | agent | — | Script output for a matching pair and for a deliberately stale pair | Point it at a server serving a stale `dist`; it must exit non-zero. A passing run alone proves nothing. |
| w1-frontend-proof-08 | Electron shell smoke: `_electron.launch` on the unpackaged shell + fixture sidecar, under `xvfb-run` | M | agent | 04, 07 | Window screenshot, `electronApp.evaluate` output, post-quit `ss -lptn 'sport = :34115'` showing nothing bound | Orphan check runs in a separate shell after the test process exits; the test asserting its own cleanliness does not count |
| w1-frontend-proof-09 | CI wiring: `frontend-proof` job in `check`, hard-fail, artifacts + JUnit | M | agent | 01, 03, 04, 08 | Pipeline URL for a red run and a green run on the same MR | A pushed branch with one intentionally broken spec must produce a red pipeline that blocks merge — verified in the GitLab UI, not from the job log |
| w1-frontend-proof-10 | Anti-false-green guards: skip/only ban, and a mutation sentinel per tier | S | agent | 01, 05 | The sentinel run's output: one deliberate source mutation per tier, each caught | For each tier, mutate one line of `frontend/src` (e.g. delete the `Next` handler) and record which spec fails. A tier with no failing spec is an uncovered tier and must be said so. |
| w1-frontend-proof-11 | Add `data-testid` only where the accessibility tree is genuinely ambiguous (virtualized track rows, duplicate-name entities) | S | agent | 05 | Diff listing each added id with the ambiguity it resolves | Every added id must be justified by a selector that was demonstrably non-unique first; a count of ids added vs. `getByRole` selectors used |
| w1-frontend-proof-12 | Fold `aria.fm-zx8` into this harness: mac VM runs the shared specs; delete the TODO row that never fails | M | agent | 08 | `vm-mac-test.sh` P0-5 output from a real VM run, pass and fail | The row must be shown failing when the shell is broken. A green P0-5 on an unmodified run is exactly the evidence that is currently worthless. |
| w1-frontend-proof-13 | State the mobile/responsive boundary: the harness must not claim device coverage; real-hardware checks stay manual | S | **human** | 09 | A short `e2e/README.md` boundary statement + a real-phone render pass recorded by the user | **Human.** Only real mobile hardware settles a mobile-rendering question on this project; a chromium viewport has already produced a false pass here. |

## Detail

### w1-frontend-proof-01 — Contract check

**What changes.** A new `scripts/check-frontend-contract.sh`, wired into CI and into
`Taskfile.yml`. Three assertions, all static, all sub-second:

1. Every `rpc<…>("Name")` literal in `frontend/src/lib/backend.ts` has a matching
   exported method on `*app.App` that is not in `excludedMethods`.
2. Every `Events.On("topic")` literal anywhere in `frontend/src` has a matching topic
   string literal in a non-test `.go` file.
3. No `test.skip` / `test.fixme` / `test.only` / `describe.skip` in any committed
   spec under `frontend/` or `e2e/`.

**Why.** This is the highest value-per-second item in the plan and it needs nothing
installed. The `/api` seam is a string on one side and reflection on the other, so a
Go rename is invisible until a user clicks the thing. It is broken today
(`AddToQueue`) and the break has evidently sat there unnoticed. Assertion 3 exists
because `aria.fm-zx8` documents this project's specific failure mode: a gate row that
reports without executing.

**Sharp edges.** The Go-side extraction is grep over `func (r *App) Name(` forms —
receiver name varies, and a method added on a value receiver or in a new file in
`app/` must still be found. Use `^func \([a-zA-Z_]+ \*?App\)` and count the result
against `t.NumMethod()` if a stronger guarantee is wanted later; a small Go program
using `go/ast` would be exact, and is the upgrade path if grep proves brittle.
Direction matters: assert **frontend ⊆ backend** only. Backend methods with no
frontend caller are not defects (there are four today) and flagging them would train
people to ignore the check.

### w1-frontend-proof-02 — The `AddToQueue` break

**What changes.** One of two things, and the choice is not mine: either `App` grows an
`AddToQueue` method delegating to `a.api.AddToQueue` (there are two existing internal
call sites, `app/app.go:1785` and `:2791`, that show the device-id argument it needs),
or `backend.AddToQueue` and its call chain from `App.tsx:627` are removed. The
first is almost certainly right — "Add to queue" is a live context-menu affordance
with an `aria-label` (`aria-label="Add to queue"`) — but the queue behaviour is not
this worker's to decide.

**Why.** A gate that ships red is a gate people learn to override. This must land
with or immediately after 01.

**Sharp edges.** The orchestrator should file this as its own bug bead rather than
folding it into a harness ticket; it is a user-facing defect that happens to have been
found by tooling. The proof must be the E2E scenario in 05 observing the fixture
receive the request — not the check going green, which only proves a route exists.

### w1-frontend-proof-03 — Unit tier

**What changes.** A runner plus specs for the pure modules that carry logic and no
DOM: `format.ts`, `librarySet.ts`, `queueCount.ts`, `spotifyURL.ts`, `libraryFilter`,
`entityCache.ts`, `hintPrefs.ts`, and the `lib/menus/*` builders.

**Recommendation: Vitest**, for one concrete reason — it consumes the repo's existing
`frontend/vite.config.ts`, which is where the `@` → `./src` alias lives
(`vite.config.ts:6-10`). `bun test` would need that alias re-declared and kept in sync
in a second place, and the audit is fundamentally about things drifting apart in two
places. `bun test` remains the fallback if the spike fails.

**Sharp edges — and this is a real risk, not a formality.** `frontend/package.json`
pins `vite ^8.0.14` and `typescript ^7.0.2`. Those are both very recent majors. I have
not verified that any Vitest release supports them, and the spike must answer that
before specs are written, not after. If Vitest does not yet support Vite 8, the
options in order are: pin Vitest to whatever supports it, run `bun test` with a
duplicated alias config and a comment naming this constraint, or defer the unit tier
entirely and put its budget into tier 2 — the browser tier covers behaviour, which is
what the audit actually indicts. **Do not solve this by downgrading Vite.**

### w1-frontend-proof-04 — Browser E2E harness

**What changes.** `frontend/playwright.config.ts`, an `e2e/` directory, and a fixture
backend module.

**The central design decision: stub in-process, not as a server.** Playwright's
`page.route` handles `POST /api/*`, and `page.routeWebSocket` handles `/ws` — the
latter mocks the socket entirely without connecting anywhere, so the test pushes
`{event, data}` frames on its own schedule. Three consequences that matter here:

- **No port is bound.** Nothing collides with a real aria.fm on 34115 while a
  developer is using the app, and nothing is left listening after a crashed run.
- **Event timing becomes an input.** `aria.fm-31dr` is precisely a bug about the
  window *between* emits; a fixture that can withhold a frame is the only way to
  reproduce it deterministically. A stub server that emits on connect would paper
  over the bug and hand back a false pass.
- **Fixtures live next to the specs** as typed objects against
  `frontend/src/types/spotify.ts`, so a `PlaybackState` shape change breaks the
  fixtures at typecheck.

The page itself is served by `vite preview` over `frontend/dist` via Playwright's
`webServer` option, so the tier drives **the actual built bundle** — the artifact that
ships — rather than a dev-server transform of the source.

**Sharp edges.**
- `react-virtuoso` (`frontend/package.json:16`) means offscreen rows are not in the
  DOM. Any list assertion must scroll first or assert on the virtualizer's reported
  range. A `toHaveCount` over a virtualized list is meaningless.
- `ShaderBackdrop` runs WebGL through `ogl`. It already degrades gracefully with no
  context (`ShaderBackdrop.tsx:183`) and honours `prefers-reduced-motion`
  (`:145`), so set `reducedMotion: 'reduce'` in the Playwright config and take the
  static path. Do not chase pixel-stable shader screenshots.
- Cover art routes through the same-origin `/img` proxy (`imageCache.ts:13`). Stub it
  to a fixed 1×1 PNG so no scenario depends on a Spotify CDN being reachable.
- `node-vibrant` extracts palettes from those images; with a 1×1 fixture the derived
  colours are constant, which is what stable screenshots need.

### w1-frontend-proof-05 — First scenarios

**What changes.** Five specs, chosen because each maps to a known defect or a
top-of-file surface:

- **Cold load with an active session** — the fixture answers the six mount calls
  (`App.tsx:202-221`) with a signed-in session and holds back the first
  `playback:state` frame. Asserts the now-playing bar shows the track. **This fails on
  `50be837`.** That is the point: it converts `aria.fm-31dr` from an observation into
  a standing gate.
- **Transport** — Previous / Pause / Next / seek / volume, asserting both the optimistic
  local flip and the reconciliation when the fixture emits the authoritative frame.
  Selectors come free from the `aria-label`s at `NowPlayingBar.tsx:494-617`.
- **Command palette** — 892 lines (`CommandPalette.tsx`), keyboard-driven, zero
  coverage. Open, type, select, dismiss.
- **Queue panel** — includes the add-to-queue assertion that proves
  `w1-frontend-proof-02`.
- **Preferences modal** — 1,225 lines, the largest component after `App.tsx`. Toggle
  autoplay and hotkey hints, assert the RPC fired with the right argument.

**Why these.** They are where the lines are and where the open bugs are. Coverage
percentage is not a goal and should not be reported as one.

**Sharp edges.** The transport spec must assert the *reconciled* state, not just the
optimistic flip — `App.tsx:481-484` documents the optimistic mutation, and a spec that
stops at the flip passes even when the backend call is broken. This is the same
failure shape as `AddToQueue`.

### w1-frontend-proof-06 — Degraded states

**What changes.** Scenarios that induce failure at the transport, never by poking a
setter:

- Fixture closes the WebSocket → `linkStatus()` goes `closed`
  (`wsEvents.ts:103-109`) → `transport` becomes `"down"` (`App.tsx:186`) → assert the
  banner appears and transport controls park.
- Fixture emits `session:state` with `state: "reconnecting"` → assert
  `ConnectionBanner` surfaces after its deliberate delay (`ConnectionBanner.tsx:41-46`)
  and not before.
- **`aria.fm-qdud`**: scroll the library deep, record `scrollTop`, drop the socket,
  restore it, assert the surface never unmounted and `scrollTop` is unchanged. The bead
  has already ruled out three suspects and asks for observation under a simulated
  outage; this makes that observation repeatable.

**Sharp edges.** The frontend's own socket backoff is 500 ms doubling to a 15 s cap
(`wsEvents.ts:25-26`) — this is **not** the 2/5/15/60 s session backoff schedule that
contract C-3 asks to be verified. They are different mechanisms and a plan that
conflates them will produce a test that proves the wrong thing. C-3's schedule is
backend behaviour and belongs to whoever owns that; this item covers only what the
renderer does in response. Also: this tier proves the UI's *reaction* to a dropped
socket. It does not prove behaviour under a real network outage — `scripts/netcut.sh`
does that, it is C-3's instrument, and this harness must not be described as covering
it.

### w1-frontend-proof-07 — Served-bundle verifier

**What changes.** `scripts/verify-served-bundle.sh <origin>`: `curl` the origin's
`/index.html`, extract `src="/assets/index-*.js"`, compare against
`ls frontend/dist/assets/index-*.js`, exit non-zero on mismatch, print both names
either way.

**Why.** The audit's PARTIAL finding is that this project already knows a build log is
not evidence, and that the knowledge lives in a memory file rather than in the
pipeline. This is the smallest possible executable form of that knowledge.

**Sharp edges.** Against a `-tags production` binary the bundle is embedded
(`webui_embed.go:15-16`) and `frontend/dist` may have moved on since — comparing to
the working tree is then wrong. Compare against the staged `internal/webui/dist` when
`webui.Embedded` is true. The script should take the comparison directory as an
optional second argument rather than guessing. And the negative case is the only run
that proves anything: verify it against a deliberately stale bundle before trusting a
green.

### w1-frontend-proof-08 — Electron shell smoke

**What changes.** A Playwright project using `_electron.launch({ args: ['electron/'],
env: { ARIA_SERVER_BIN: <fixture> } })`, run under `xvfb-run` on CI.

**Why the unpackaged shell.** `decideLoad` is permissive for any unpackaged build
(`shell-guard.js:24-28`) and requires an owned, live sidecar when packaged
(`:29-43`). Testing the unpackaged shell against a fixture sidecar therefore needs no
Spotify account and no real Go binary. `ARIA_SERVER_BIN` (`electron/main.js:70,76`)
is the documented override, so the fixture is a small Node script serving `/health`
(`{"ok":true}`, matching `cmd/aria-server/main.go:170-172`), the six mount RPCs, and a
`/ws` endpoint on 34115.

**Assertions:** a window opens; `await window.title()` is `aria.fm`; `#root` has
rendered children; the preload bridge `window.ariaShell` is present; and after
`electronApp.close()` nothing holds 34115.

**Sharp edges.**
- **Port 34115 is hardcoded** (`electron/main.js:62`) with no env override. On a
  developer machine this collides with a running aria.fm. The test must fail fast with
  a clear message when 34115 is already bound rather than silently attaching to the
  real app — which would be a false pass of exactly the kind under repair. Making the
  port configurable is a reasonable follow-up but is a shell change, not mine to make.
- The orphan-process assertion has to run **outside** the test process. `main.js`
  already carries substantial machinery for sidecars outliving the shell and squatting
  the port (`electron/main.js:239, 424, 872`), so this is a live failure mode, and a
  test that checks its own cleanliness inside its own process is the weakest possible
  form of that check.
- Playwright's Electron support is documented as **experimental**, with supported
  versions listed as v12.2.0+/v13.4.0+/v14+. This repo pins `electron ^42`
  (`electron/package.json:96`). Far above the floor, but the compatibility of that
  specific pair is unverified — see "Could not verify".

### w1-frontend-proof-09 — CI wiring

**What changes.** A `frontend-proof` job in the `check` stage. Separate from `check:`
rather than appended to it, for three reasons: it runs in parallel and does not extend
the existing job's wall clock; it needs `xvfb` and a Playwright browser download that
`check:` does not; and a red `frontend-proof` next to a green `check:` reads correctly
on the pipeline graph — behaviour failed, compilation did not.

**No `allow_failure`.** The audit's own diagnosis is that no proof artifact was ever
*required*. An advisory gate is the same non-requirement with a nicer badge.

**Artifacts:** `playwright-report/` and `test-results/` (traces and videos on failure)
with `when: always`, plus JUnit XML into `reports: junit:` so failures surface on the
MR without opening a job log. These are the proof artifacts the standing constraints
ask for, produced automatically rather than assembled by hand.

**Sharp edges.** Job time. `npx playwright install --with-deps chromium` is a large
download on every run; cache `~/.cache/ms-playwright` keyed on the Playwright version,
or move to the `mcr.microsoft.com/playwright` image. `aria.fm-qf4` ("Build frontend
once per tag pipeline") is already open and adjacent — the frontend build should be
shared with `check:` rather than run twice. Coordinate; do not solve it here.

### w1-frontend-proof-10 — Anti-false-green guards

**What changes.** Two things. The skip/only ban lands in `01`'s script. Separately, a
one-off **mutation sentinel**: for each tier, break one line of `frontend/src` and
record which spec catches it. Delete the `Next` click handler; blank a `format.ts`
duration helper; make the mount effect throw.

**Why this is not optional.** Every claim in this plan about what the harness covers is
a prediction until a mutation proves it. The audit exists because predictions were
reported as results. A tier that catches nothing is an uncovered tier, and the honest
output of this item may be "tier 2 does not actually cover the queue panel" — which is
a useful result and must be reported as one.

**Sharp edges.** Run it once, deliberately, and record it; do not install a mutation
testing framework. Revert every mutation — the sentinel's own risk is leaving one in.

### w1-frontend-proof-11 — Test ids

**What changes.** `data-testid` on virtualized track rows and on entity cards where two
entities can share a display name. Nothing else.

**Why so little.** 60 `aria-label`s across 18 files already give role+name selectors for
most controls. Selectors bound to accessible names test something a user can perceive;
test ids test only that a string is present. Add them where the a11y tree is genuinely
ambiguous, and record the ambiguity in the diff.

**Sharp edges.** This is where scope creeps. The rule is: an id is added only after a
`getByRole` selector has been shown non-unique.

### w1-frontend-proof-12 — Fold `aria.fm-zx8` in

**What changes.** `vm-mac-test.sh`'s P0-5 row stops being a hardcoded TODO and runs the
same Electron spec from `08` inside the mac VM, contributing a real boolean to the
release gate.

**Why.** `zx8` proposes the right test in one place. Building a separate mac harness
would mean two harnesses drifting — and the row as it stands is a gate that reports
without executing, which is the pattern under repair.

**Sharp edges.** The bead notes it needs a WindowServer session (auto-login) in the VM.
Per project memory the VM boots unattended to a desktop, so this looks reachable, but I
have not run it and the mac dmg pipeline separately depends on a physical MacBook. If
the VM turns out not to give a usable WindowServer session under automation, this item
becomes human-owned; that determination is the first step, not an assumption.

### w1-frontend-proof-13 — The mobile boundary (human)

**What changes.** A short statement in `e2e/README.md`, plus a real-hardware render pass
by the user if any responsive claim is to be made at all.

**Why human.** Standing constraint 6, and project memory: chromium's emulation has
already produced a false pass here, and the user's phone is the only real test on this
machine. An agent cannot hold a phone.

**Sharp edges.** The failure mode is quiet: someone adds `test.use({ viewport: iPhone })`
because Playwright makes it one line, and the harness starts making a claim it cannot
support. Say so in the README, in the job name, and in the report.

## Proposed diffs

Not applied. Line numbers are from `50be837`.

### 1. Contract check

```diff
--- /dev/null
+++ b/scripts/check-frontend-contract.sh
@@
+#!/usr/bin/env bash
+# Relate the two sides of the frontend<->sidecar seams, which nothing else does.
+#
+# POST /api/<Method> is registered by reflection over *app.App
+# (cmd/aria-server/main.go registerAPI); the frontend names those methods as
+# string literals in frontend/src/lib/backend.ts. A Go rename is therefore
+# invisible until a user clicks the thing. Same shape for {event,data} topics:
+# Events.On("topic") on one side, a string literal on the other.
+#
+# Third assertion: no skipped/focused specs. aria.fm-zx8 documents this repo's
+# specific failure mode -- a gate row that reports without executing.
+#
+# Direction is deliberately one-way (frontend subset of backend). Backend
+# methods with no caller are not defects; flagging them trains people to
+# ignore the check.
+set -euo pipefail
+cd "$(dirname "$0")/.."
+
+fail=0
+note() { printf '%s\n' "$*" >&2; fail=1; }
+
+# --- /api method names -----------------------------------------------------
+fe_methods=$(grep -ohE 'rpc<[^>]*>\("[A-Za-z0-9_]+"' frontend/src/lib/backend.ts \
+  | grep -oE '"[A-Za-z0-9_]+"' | tr -d '"' | sort -u)
+go_methods=$(grep -rhoE '^func \([a-zA-Z_]+ \*?App\) [A-Z][A-Za-z0-9_]*' app/*.go \
+  | awk '{print $NF}' | sort -u)
+
+while read -r m; do
+  [ -n "$m" ] || continue
+  grep -qx "$m" <<<"$go_methods" \
+    || note "MISSING ROUTE: frontend calls /api/$m but *app.App has no $m method"
+done <<<"$fe_methods"
+
+# --- websocket topics ------------------------------------------------------
+fe_topics=$(grep -rhoE 'Events\.On\("[^"]+"' frontend/src \
+  | sed 's/.*("//' | sort -u)
+while read -r t; do
+  [ -n "$t" ] || continue
+  n=$(grep -rln "\"$t\"" --include='*.go' . | grep -vc '_test\.go' || true)
+  [ "$n" -gt 0 ] || note "ORPHAN TOPIC: frontend subscribes \"$t\"; no Go emitter"
+done <<<"$fe_topics"
+
+# --- no unexecuted specs ---------------------------------------------------
+if skipped=$(grep -rnE '\b(test|it|describe)\.(skip|only|fixme)\b' \
+     --include='*.spec.ts' --include='*.spec.tsx' \
+     --include='*.test.ts' --include='*.test.tsx' frontend e2e 2>/dev/null); then
+  note "SKIPPED/FOCUSED SPECS (a gate may not carry unexecuted rows):"
+  note "$skipped"
+fi
+
+[ "$fail" -eq 0 ] && echo "frontend contract OK"
+exit "$fail"
```

Expected on `50be837`:

```
MISSING ROUTE: frontend calls /api/AddToQueue but *app.App has no AddToQueue method
```

### 2. Playwright config

```diff
--- /dev/null
+++ b/frontend/playwright.config.ts
@@
+import { defineConfig, devices } from "@playwright/test";
+
+// Two projects, one config.
+//
+//   browser  chromium against the BUILT bundle (frontend/dist) served by
+//            vite preview. The artifact that ships, not a dev-server
+//            transform of the source. /api and /ws come from in-test
+//            fixtures, so no Spotify account and no Go process.
+//   electron the unpackaged shell driven by _electron.launch, pointed at a
+//            fixture sidecar via ARIA_SERVER_BIN. shell-guard is permissive
+//            for unpackaged builds, which is what makes this runnable in CI.
+//
+// reducedMotion: ShaderBackdrop takes its static path under
+// prefers-reduced-motion, so screenshots stop depending on WebGL timing.
+//
+// No mobile project, deliberately. Viewport emulation is not device testing
+// and has already produced a false pass on this project.
+export default defineConfig({
+  testDir: "../e2e",
+  forbidOnly: true,
+  retries: 0,
+  reporter: [["html", { open: "never" }], ["junit", { outputFile: "../test-results/junit.xml" }]],
+  use: {
+    baseURL: "http://127.0.0.1:4173",
+    trace: "retain-on-failure",
+    video: "retain-on-failure",
+    reducedMotion: "reduce",
+  },
+  webServer: {
+    command: "bunx vite preview --port 4173 --strictPort",
+    url: "http://127.0.0.1:4173",
+    reuseExistingServer: false,
+  },
+  projects: [
+    { name: "browser", testMatch: /.*\.browser\.spec\.ts/, use: { ...devices["Desktop Chrome"] } },
+    { name: "electron", testMatch: /.*\.electron\.spec\.ts/ },
+  ],
+});
```

`retries: 0` is a choice, not an oversight: a retry turns a flaky spec into a
green one, which is the class of false pass this whole exercise exists to remove.
A spec that needs a retry needs fixing.

### 3. Fixture backend

```diff
--- /dev/null
+++ b/e2e/fixtures/backend.ts
@@
+import type { Page } from "@playwright/test";
+
+// In-process stand-in for the Go sidecar. Nothing binds a port: page.route
+// answers POST /api/*, and page.routeWebSocket mocks /ws outright (Playwright
+// opens the socket inside the page when connectToServer is never called).
+//
+// Withholding a frame is a first-class capability here, not an omission. The
+// bug in aria.fm-31dr lives in the window BETWEEN emits -- a fixture that
+// pushed state on connect would hide it and hand back a false pass.
+export interface BackendFixture {
+  calls: Array<{ method: string; args: unknown }>;
+  emit(event: string, data: unknown): Promise<void>;
+  closeSocket(): Promise<void>;
+}
+
+export async function installBackend(
+  page: Page,
+  responses: Record<string, unknown>,
+): Promise<BackendFixture> {
+  const calls: BackendFixture["calls"] = [];
+  let socket: { send(s: string): void; close(): void } | null = null;
+
+  await page.routeWebSocket("**/ws", (ws) => {
+    socket = ws;
+  });
+
+  await page.route("**/api/*", async (route) => {
+    const method = new URL(route.request().url()).pathname.split("/").pop()!;
+    calls.push({ method, args: route.request().postDataJSON() });
+    if (!(method in responses)) {
+      // Mirror the sidecar's error envelope rather than inventing a shape.
+      await route.fulfill({
+        status: 404,
+        contentType: "application/json",
+        body: JSON.stringify({ error: `${method}: no fixture` }),
+      });
+      return;
+    }
+    await route.fulfill({
+      status: 200,
+      contentType: "application/json",
+      body: JSON.stringify(responses[method] ?? null),
+    });
+  });
+
+  // Cover art goes through the same-origin /img proxy; a fixed 1x1 keeps
+  // node-vibrant's derived palette constant and keeps the CDN out of it.
+  await page.route("**/img*", (route) =>
+    route.fulfill({ status: 200, contentType: "image/png", body: ONE_PX }),
+  );
+
+  return {
+    calls,
+    async emit(event, data) {
+      socket?.send(JSON.stringify({ event, data }));
+    },
+    async closeSocket() {
+      socket?.close();
+    },
+  };
+}
```

### 4. The cold-load spec (red on `50be837`)

```diff
--- /dev/null
+++ b/e2e/cold-load.browser.spec.ts
@@
+import { expect, test } from "@playwright/test";
+import { installBackend } from "./fixtures/backend";
+import { SIGNED_IN_MOUNT, PLAYING_STATE } from "./fixtures/state";
+
+// aria.fm-31dr. App.tsx's mount effect calls six backend methods and
+// GetPlaybackState is not among them; the only feed into setPlayback is the
+// playback:state handler. A client that loads between emits shows an empty
+// footer -- what a user hits opening a second window, or reopening while a
+// session is live.
+//
+// EXPECT THIS RED against 50be837. That is the acceptance evidence: a spec
+// that only ever passed would prove nothing about the fix.
+test("cold load with a live session renders the now-playing bar", async ({ page }) => {
+  const backend = await installBackend(page, {
+    ...SIGNED_IN_MOUNT,
+    GetPlaybackState: PLAYING_STATE, // available if asked for; today it is not
+  });
+
+  await page.goto("/");
+
+  // Deliberately emit nothing. The socket is up and silent, exactly as it is
+  // for a client that connects between emits.
+  await expect(
+    page.getByRole("button", { name: "Pause" }),
+  ).toBeVisible({ timeout: 10_000 });
+  await expect(page.getByText(PLAYING_STATE.item.name)).toBeVisible();
+
+  expect(backend.calls.map((c) => c.method)).toContain("GetPlaybackState");
+});
```

### 5. Served-bundle verifier

```diff
--- /dev/null
+++ b/scripts/verify-served-bundle.sh
@@
+#!/usr/bin/env bash
+# Is the server serving the bundle we just built, or a stale one?
+#
+# A build log is not evidence: a production binary go:embeds its own copy of
+# the frontend (internal/webui/webui_embed.go), so a rebuilt frontend/dist
+# changes nothing until the Go binary is rebuilt too. Vite content-hashes the
+# entry chunk, so the served hash settles it.
+#
+# Usage: verify-served-bundle.sh <origin> [dist-dir]
+#   dist-dir defaults to frontend/dist. For a -tags production binary pass
+#   internal/webui/dist -- the staged copy that was actually embedded.
+set -euo pipefail
+cd "$(dirname "$0")/.."
+
+ORIGIN="${1:?usage: verify-served-bundle.sh <origin> [dist-dir]}"
+DIST="${2:-frontend/dist}"
+
+served=$(curl -fsS "$ORIGIN/index.html" \
+  | grep -oE '/assets/index-[A-Za-z0-9_-]+\.js' | head -1)
+onDisk=$(ls "$DIST"/assets/index-*.js 2>/dev/null | head -1)
+onDisk="/assets/$(basename "${onDisk:-}")"
+
+echo "served:  $served"
+echo "on disk: $onDisk  ($DIST)"
+
+if [ -z "$served" ]; then
+  echo "FAIL: no hashed entry chunk in the served index.html" >&2
+  exit 1
+fi
+if [ "$served" != "$onDisk" ]; then
+  echo "FAIL: the server is not serving this build" >&2
+  exit 1
+fi
+echo "OK: served bundle matches $DIST"
```

### 6. CI job

```diff
--- a/.gitlab-ci.yml
+++ b/.gitlab-ci.yml
@@ -68,6 +68,42 @@ check:
     # Electron shell tests (node --test, cross-platform shell-guard) —
     # previously only run locally (aria.fm-tkl).
     - (cd electron && npm ci && npm test)
+
+# Behavioural gate for the frontend (aria.fm-rop9 remediation). check: above
+# gates compilation; this gates what the product does.
+#
+# Separate job, not appended to check:, for three reasons: it runs in
+# parallel rather than extending that job's wall clock; it needs xvfb and a
+# browser download check: does not; and a red frontend-proof beside a green
+# check: reads correctly on the pipeline graph -- behaviour failed,
+# compilation did not.
+#
+# NOT allow_failure. The audit's finding is that no proof artifact was ever
+# REQUIRED; an advisory gate is the same non-requirement with a nicer badge.
+#
+# No mobile/responsive project: viewport emulation is not device testing and
+# has already produced a false pass here.
+frontend-proof:
+  <<: *linux-toolchain
+  stage: check
+  script:
+    - export PATH="$HOME/.bun/bin:$PATH"
+    # Static seam check first: sub-second, and it catches the class of break
+    # (a renamed App method) that every later tier would only surface as a
+    # confusing runtime failure.
+    - scripts/check-frontend-contract.sh
+    - apt-get install -y --no-install-recommends xvfb
+    - (cd frontend && bun install --frozen-lockfile && bun run build)
+    - (cd frontend && bun run test:unit)
+    - (cd frontend && bunx playwright install --with-deps chromium)
+    - (cd frontend && bunx playwright test --project=browser)
+    # The shell needs a display; the fixture sidecar stands in for aria-server
+    # so no account and no cdylib are involved.
+    - (cd electron && npm ci)
+    - xvfb-run -a bash -c 'cd frontend && bunx playwright test --project=electron'
+  artifacts:
+    when: always
+    expire_in: 1 week
+    paths:
+      - frontend/playwright-report/
+      - test-results/
+    reports:
+      junit: test-results/junit.xml
```

### 7. Frontend scripts

```diff
--- a/frontend/package.json
+++ b/frontend/package.json
@@
   "scripts": {
     "dev": "vite",
     "build": "tsc && vite build",
     "typecheck": "tsc --noEmit",
     "preview": "vite preview",
+    "test:unit": "vitest run",
+    "test:e2e": "playwright test --project=browser",
+    "test:electron": "playwright test --project=electron",
     "lint": "eslint . --ext ts,tsx --report-unused-disable-directives --max-warnings 0"
   },
```

The `lint` script is left as-is here on purpose: `eslint` is not installed
(`bun run lint` exits 127) and either installing it or deleting the script is a
decision outside this worker's scope. Flagging it, not fixing it.

## Risks and open questions

**Vitest may not support Vite 8 / TypeScript 7.** Both are pinned at very recent
majors (`frontend/package.json:26,28`). If no Vitest release supports them, the unit
tier stalls. Mitigation in `w1-frontend-proof-03`; the tier is the least important of
the three, and its budget moves to the browser tier if it fails. Downgrading Vite to
make a test runner fit would be the wrong trade.

**Playwright's Electron support is experimental, and Electron 42 is far past the
documented floor.** The docs list v12.2.0+/v13.4.0+/v14+; `electron/package.json:96`
pins `^42`. Probably fine, unverified. If `_electron.launch` cannot drive Electron 42,
the fallback is `--remote-debugging-port` plus `chromium.connectOverCDP`, which is
uglier and does not give `electronApp.evaluate` in the main process — so the
"did it spawn its own sidecar" assertion would be lost.

**Port 34115 is hardcoded in the shell** (`electron/main.js:62`). The Electron tier
cannot run alongside a running aria.fm, and on CI it is fine but on a developer machine
it is a foot-gun. The right fix is an env override in `main.js`; that is a shell change
and I have not proposed it. Until then the test must refuse to start when 34115 is
already bound — attaching to the real app would be a false pass.

**Stubbed backends prove the renderer, not the product.** Every browser-tier scenario
proves "given these frames, the UI does this". It cannot prove the Go side ever sends
those frames. The contract check (`01`) narrows that gap for names and topics but not
for payload shapes. Contracts C-1 and C-3 need a real session and are not covered here;
this harness must never be described as satisfying them.

**Open: does the mac VM give a usable WindowServer session under automation?**
`aria.fm-zx8` says P0-5 needs auto-login. If it does not work unattended,
`w1-frontend-proof-12` becomes human-owned. Determine before scheduling it.

**Open: who owns the `AddToQueue` fix, and which side is wrong?** My read is that
`App` should gain the method — the affordance is live in the UI with an
`aria-label` — but the queue behaviour belongs to another worker or to the user.

**Open: how does `frontend-proof` share the frontend build with `check:`?**
`aria.fm-qf4` ("Build frontend once per tag pipeline") is already open on this
question. As drafted, the two jobs each run `bun run build`. Coordinate rather than
solving it twice.

**Risk: the harness itself becomes a false-green surface.** It is a gate, and this
project's documented failure is gates that report without executing. `10`'s mutation
sentinel is the only thing standing between "we have E2E coverage" and "we have E2E
files". Do not skip it because the specs look convincing.

## Could not verify

- **That Vitest supports Vite 8 / TypeScript 7.** Not installed, not run. The
  recommendation rests on Vitest reusing `frontend/vite.config.ts` — real and verified
  (`vite.config.ts:6-10`) — not on a compatibility check.
- **That Playwright can drive Electron 42.** I read the documented support floor
  (v14+) and the repo's pin (`^42`). I did not launch anything.
- **That `page.routeWebSocket` behaves as needed against this specific app.** I
  confirmed from the Playwright docs that it mocks a socket without a server and that
  the page-side socket opens automatically. I have not run it against
  `wsEvents.ts`'s lazy-connect-on-first-subscription flow
  (`wsEvents.ts:131-140`), which is the part most likely to surprise.
- **That the cold-load spec fails on `50be837`.** I traced the cause in source —
  `App.tsx:202-221` has no `GetPlaybackState`; `App.tsx:229` is the only feed — and
  `aria.fm-31dr` reports five reproductions. I did not run the app, and the plan
  requires the red run be recorded before the fix.
- **That `/api/AddToQueue` returns 404 at runtime.** Verified statically and
  conclusively: the frontend literal exists (`backend.ts:390`), no `App.AddToQueue`
  exists anywhere in `app/`, `api` is a named not embedded field (`app/app.go:142`),
  and `registerAPI` reflects only over `*app.App`
  (`cmd/aria-server/main.go:292-306`). I did not start a server and issue the request.
- **What Iris returns for an unregistered path under the `/api` party** — assumed 404.
  The frontend's handling is the same either way (`rpc.ts:54-66`), so the conclusion
  does not depend on it.
- **CI job duration and cache behaviour.** No pipeline was run. The browser-download
  concern is inferred from the job as drafted.
- **Whether `xvfb-run` in the `golang:1.26-trixie` image works after
  `apt-get install xvfb`.** Verified `xvfb-run` exists on this machine
  (`/usr/bin/xvfb-run`); the CI image is a different environment.
- **The mac VM's WindowServer availability under automation** — see open questions.
- **Anything about mobile or responsive rendering.** Untested by design. This harness
  makes no such claim, and neither do I.
