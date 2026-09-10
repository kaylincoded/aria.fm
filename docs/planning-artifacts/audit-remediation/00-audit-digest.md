# aria.fm Delivery Audit — digest

Source: private artifact `0091ee1f-82c8-4a02-a664-32b30aff3d21`, dated 2026-09-10,
`main @ 50be837`. Tracked as `aria.fm-rop9`. This file is the source of truth for
the remediation workers; they do not need artifact or network access.

Method: discovery → verification → contracts. Every claim below was checked
against the code, not against a summary.

## Headline numbers

- **0** automated tests over 15,690 lines of front-end TypeScript.
- **12.6%** statement coverage on `app/app.go`, the 3,602-line orchestration core.
- **30%** of 219 closed issues cite any verification in their close reason.
- **5** security claims audited and confirmed genuinely wired.

## Discovery

The standard multi-tenant web-app audit questions do not apply — aria.fm is a
single-user desktop player, and asking them anyway produces a false clean bill of
health. The real boundaries are: a loopback HTTP server any local process can
reach, two OAuth grants held in the OS keyring, a Rust cdylib loaded over FFI, and
an auto-updater that can replace the binary on disk.

| Question | Answer |
|---|---|
| How many users does this serve? | One per install — but the install count is the blast radius. A defect ships to every machine through the updater, so *the release channel is the multi-user surface*, not the app. |
| What is exposed on the network? | One listener, `127.0.0.1:34115`, serving the frontend, `/api/*`, `/ws`, `/img` and `/health`. Loopback stops remote attackers; it does not stop any web page in any browser on the same machine. |
| Is there authentication? | Two independent OAuth grants (Web API + librespot session), PKCE per RFC 7636, tokens in the OS keyring under separate entries, auto-refresh at 30s to expiry. No token is written to a log. |
| What is the test coverage? | 27 Go test files. Coverage is bimodal — see below. Front-end: *zero test files*. End-to-end: *none*. |
| What does CI actually gate? | `go test ./...`, a frontend *build*, two darwin cross-compiles, and four `node --test` files for the Electron shell. It gates compilation, not behaviour. |
| Who can perform a release? | CI builds and uploads; signing needs a password-protected minisign key held offline by a human. Agents structurally cannot sign. mac dmgs are built by hand on a separate machine. |

## Go coverage, by package

| Package | Coverage |
|---|---|
| internal/localorigin | 100.0% |
| internal/whatsnew | 96.7% |
| internal/audio/eq | 94.6% |
| internal/radio | 91.8% |
| internal/imgproxy | 84.2% |
| internal/settings | 78.5% |
| internal/auth | 50.3% |
| internal/store | 36.4% |
| internal/webapi | 33.8% |
| internal/updater | 31.1% |
| cmd/aria-server | 24.0% |
| app | 12.6% |
| internal/librespot | 9.8% |
| internal/wshub | 7.3% |
| internal/audio | 4.9% |
| internal/mpris | 0.0% |
| internal/nowplaying | 0.0% |
| internal/cache | 0.0% |

The shape is inverted. The small, pure, easily-testable packages are near-perfect;
the packages that hold the product — session orchestration, transport, the FFI
bridge, the event hub — are near-zero. Coverage went where testing was pleasant,
not where risk lives.

Figures from `go test ./... -count=1 -cover`.

## Findings

### Claims that hold

**HOLDS — The same-origin policy is wired, not just written.**
A loopback bind alone would leave every state-changing endpoint open to any page
in any local browser. The policy exists **and is actually mounted** on both the API
router and the WebSocket upgrade — the failure mode where a guard is authored and
never installed did not happen here. Its tests cover the cases that matter:
cross-origin site, wrong loopback port, the `localhost` alias, a literal `null`
origin, and a malformed URL.
*Evidence:* `cmd/aria-server/main.go:297` · `internal/wshub/wshub.go:103` ·
`internal/localorigin` — 100.0% coverage

**HOLDS — Update artifacts are signature-verified and fail closed.**
Downloads are minisign-verified against a key embedded in the build, with the
secret half held offline by a human — a compromised pipeline cannot mint an
acceptable signature. An empty key does not degrade to "apply anyway"; it
hard-errors. The tests assert the *negative* paths: tampered payload rejected,
wrong key rejected, and no temp file left behind after a failed verify.
*Evidence:* `internal/updater/verify.go` · `verify_test.go` — tamper +
key-mismatch + cleanup asserted

**HOLDS — The image proxy will not fetch arbitrary hosts.**
The one endpoint that takes a URL from the page and fetches it server-side is the
classic SSRF shape. It is constrained to a suffix allowlist of the two Spotify CDN
domains, requires an `http(s)` scheme and a real host, and redirects anything else
rather than fetching it.
*Evidence:* `internal/imgproxy/imgproxy.go:39-43, :81-88` — 84.2% coverage

**HOLDS — The Electron shell is hardened, including against port squatting.**
Context isolation on, node integration off, a preload bridge rather than a raw
renderer. Beyond the defaults, a packaged build refuses to load the window at all
unless it launched its own sidecar and that sidecar is still alive — so an attacker
who wins the race for the port gets no trusted window to phish in. The guard is
honest about its limit in its own comment: it is process ownership, not
cryptographic proof.
*Evidence:* `electron/main.js:675-678` · `electron/shell-guard.js` — 4
`node --test` files, run in CI

**HOLDS — No credential material reaches the logs.**
A grep across the Go tree for access and refresh tokens flowing into any print or
log call returns only error-message sites in the `cmd/*-probe` smoke binaries —
the error, never the token.
*Evidence:* grep over `internal/ app/ cmd/` — no token value in any log path

### Claims that are partly true

**PARTIAL — Verification discipline exists, but as a habit rather than a gate.**
The project already knows that a production build embeds the frontend into the Go
binary, and that the only trustworthy check is the hash actually served — not the
build log. That is exactly the right instinct, and it is written down. **Nothing
enforces it.** A habit that lives in a memory file protects the sessions that read
it and no others.
*Evidence:* deploy/verify practice recorded in project memory; absent from
`.gitlab-ci.yml`

**PARTIAL — CI gates compilation thoroughly and behaviour barely.**
The check job is genuinely careful about the things it covers: a frozen-lockfile
frontend build, the full Go test suite, and two darwin cross-compiles that catch
platform breakage with no mac runner in the fleet. But *every one of those is a
build gate.* Nothing in the pipeline plays a track, signs in, or clicks anything.
*Evidence:* `.gitlab-ci.yml:40-68` — check stage

### Gaps

**GAP — macOS self-update cannot fire, and it is the second instance of the same defect.**
Asset selection matches the Go platform string `darwin` against release links that
are all named `mac`. No link ever matches, so no update is ever offered — **and the
failure is silent**: the app reports no update available, which is
indistinguishable from being current. The same matcher broke AppImage updates
through 0.6.6 for the same reason. Compounding it, the dmgs fall outside the
signing script's asset list and ship unsigned, so fixing the matcher alone would
convert a silent no-op into a hard failure on every Mac.
*Evidence:* `aria.fm-dsvh` (open, P2) · `internal/updater/updater.go:132` · prior
instance `aria.fm-bwq`

**GAP — The entire product surface has no automated proof.**
15,690 lines of TypeScript across 70 files — the command palette, the queue, the
library, the lyrics view, the preferences modal, the now-playing bar — carry **zero
test files and zero end-to-end coverage.** Every user-facing workflow in aria.fm is
verified exactly once, by a human, at the moment it is written, and never again.
Regressions in this layer are found by using the app.
*Evidence:* `frontend/src` — 70 `.ts`/`.tsx` files, 0 matching `*.test.*` or
`*.spec.*` · no Playwright config · `aria.fm-zx8` (open) proposes E2E for the mac
VM only

**GAP — The orchestration core is the least-tested code in the repo.**
`app/app.go` is 3,602 lines holding the session lifecycle, reconnect backoff,
transport, and event emission — and sits at 12.6% statement coverage. The reconnect
state machine in particular was closed with an explicit note that it had never been
exercised against a real network drop.
*Evidence:* `app/app.go` — 3,602 lines, 12.6% · four sibling test files cover
overview, pending queue, play recovery, station cache

**GAP — Seven in ten closed issues cite no verification at all.**
Of 219 closed issues: **43% closed with a bare "Closed"**, 26% with a narrative
that describes the change but never says anyone checked it, and 30% referencing a
test, a measurement, or an observation. The rate is flat across bugs, features and
tasks — 29%, 30%, 33% — which means this is not a category where proof is
impractical. It is a missing step, uniformly.
*Evidence:* 219 closed issues analysed from the beads DB, `close_reason` field

**GAP — Five features were closed carrying their own "NOT YET VERIFIED" warning.**
The reconnect state machine, the configurable cache cap, the lyrics FFI token path,
the lyrics view, and lyrics timing were each recorded at implementation time with an
explicit note naming *the exact test that had not been run* — pull the cable
mid-playback, drag the slider and press Apply, call the method from the console.
Every one of those issues is now closed. Only one close reason claims end-to-end
verification. **The warnings were written honestly and then outlived by the tickets
that carried them.**
*Evidence:* `aria.fm-a8t` · `aria.fm-80l` · `aria.fm-ota` · `aria.fm-b1h` ·
`aria.fm-u8g` — all CLOSED; only u8g's close reason cites verification

**GAP — No Content-Security-Policy on the served frontend.**
The renderer runs with context isolation and no node integration, which limits the
damage — but the page is served with no CSP, so injected script has no policy
standing in its way before it reaches the local API. Already filed, not yet done.
*Evidence:* `aria.fm-aku` (open, P2) — "[sec][T2] Add Content-Security-Policy
(report-only first)"

**GAP — Open bugs cluster in the "works, but not really" category.**
Twelve bugs are open, and several are precisely the shape the audit predicts: an
empty access token served and sent, producing **130 consecutive bearer-less 401s**;
the now-playing bar absent on cold load until the next playback event; connectivity
loss blanking the library surface and losing scroll position; MPRIS volume writes
reverting within two seconds. Each is a workflow that exists, appears wired, and
does not hold up in use.
*Evidence:* `aria.fm-9est` · `aria.fm-31dr` · `aria.fm-qdud` · `aria.fm-sfgf` ·
`aria.fm-al4i`

### The pattern

Where a past session could prove its work with a unit test, it did, thoroughly and
adversarially. Where proof needed a running app, a real account, or a second
machine, the work was written, reported complete, and closed unproven. The gap is
not care — it is that **no proof artifact was ever required**, so the boundary of
the testing was drawn by convenience.

## Delivery contracts

Six contracts covering the behaviours that currently ship on trust. Each names what
is delivered, what must not happen, the artifact that proves it, who verifies it
from outside the system that produced it, and who owns it.

Ownership is not a formality. Release signing needs a password-protected key held by
a human; mac builds happen on a separate physical machine; and mobile rendering has
already burned this project once, where a desktop browser's device emulation passed
and a real phone did not. **Those contracts can never be agent-owned**, and saying so
up front is what stops an agent from reporting them satisfied.

### C-1 — Playback transport survives a real session (Agent-owned)

- **Delivery:** Play, pause, next, previous, seek and volume each produce the correct state change against a live librespot session and a real Spotify account, and the UI reflects it within one event round-trip.
- **Constraints:**
  - No assertion against a mock transport standing in for the FFI bridge.
  - No test that passes when the audio pipeline is silent.
  - Existing tests may not be relaxed to accommodate the new ones.
- **Proof:** A screen recording of the full transport sequence with the now-playing bar visible throughout, plus the emitted event log for the same window.
- **Verification:** Recording and event log reviewed **together** — the log alone is generated by the system under test, and the recording alone cannot show a stale UI reading a correct backend.
- **Owner:** Agent. Needs a signed-in session, which is available to the dev environment.

### C-2 — Both OAuth grants complete and persist (Human-owned)

- **Delivery:** Sign-in obtains both grants — Web API and librespot session — writes each to its own keyring entry, and a cold restart resumes signed in with no browser round-trip.
- **Constraints:**
  - Neither grant may be logged, echoed to a console, or written to a handoff.
  - The second grant must not be silently skipped when the first succeeds — a partial sign-in is a failure, not a degraded success.
- **Proof:** Recording of a sign-in from a cleared keyring through to a playing track, then a full process restart resuming without prompting. Keyring state shown by entry name only, never value.
- **Verification:** Human review of the recording. A successful API call is not sufficient evidence: grant one alone will satisfy it while grant two is missing.
- **Owner:** **Human.** The flow requires interactive consent in a desktop browser and touches live credentials.

### C-3 — Session recovers from connection loss (Agent-owned)

- **Delivery:** A network drop mid-playback surfaces the reconnecting banner within 15 seconds, counts down through the backoff schedule, and clears on restored connectivity with playback state intact — closing the test that `aria.fm-a8t` named and never ran.
- **Constraints:**
  - The drop must be induced at the interface, not simulated by calling the state-machine setter.
  - Library scroll position and the now-playing surface must not blank — that is `aria.fm-qdud`, and a fix here must not depend on it.
- **Proof:** Timestamped recording spanning drop → banner → countdown → restore, with the interface state visible alongside.
- **Verification:** Reviewed against the backoff schedule the code claims to implement — 2s, 5s, 15s, 60s, then disconnected. The observed intervals must match the documented ones.
- **Owner:** Agent, on a machine where an interface can be taken down without ending the session driving the test.

### C-4 — Self-update works on every platform shipped (Human-owned)

- **Delivery:** An install of version N-1 on Linux, Windows and macOS detects, downloads, verifies and applies version N. Asset matching stops being a substring guess against link names nobody enforces at publish time.
- **Constraints:**
  - Fix the matcher **as a class**, not per-platform — this defect has now shipped twice from the same root.
  - A missing signature must stay a hard failure. Never widen the matcher without widening the signing list first.
  - "No update available" must become distinguishable from "no asset matched".
- **Proof:** Per platform: a recording of the update completing on a real install, plus the resolved asset name and verification result printed by the updater.
- **Verification:** Cross-checked against the registry's actual asset listing for that release. The updater's own opinion of what exists is precisely the thing under test.
- **Owner:** **Human.** Needs signed real releases and three platforms, one of which is only reachable by hand.

### C-5 — Every published asset carries a signature (Human-owned)

- **Delivery:** For each release, every downloadable artifact — including the hand-built dmgs — has a published `.minisig` beside it that verifies against the shipped public key.
- **Constraints:**
  - The signing key never enters CI, an agent context, a handoff, or a log.
  - The asset list must be derived from what was actually uploaded, not from a hand-maintained array that drifts.
- **Proof:** A verification run over the live registry listing that fetches each asset's signature and checks it, emitting one pass/fail line per asset.
- **Verification:** The check runs against **the published registry**, not the local build directory — the failure mode is an asset that exists upstream and was never signed locally.
- **Owner:** **Human** for signing; the verification sweep is agent-ownable and should run on every release.

### C-6 — The local surface rejects everything it should (Agent-owned)

- **Delivery:** Against a running server: cross-origin calls to `/api/*` and `/ws` are refused, `/img` refuses non-allowlisted hosts, and a Content-Security-Policy is served — report-only first, then enforcing.
- **Constraints:**
  - Probes run against the live listener. Calling the policy function directly re-tests what unit tests already cover and would miss an unmounted guard entirely.
  - CSP must not be relaxed to make the existing bundle load — fix the bundle.
- **Proof:** A recorded probe run: request line, origin sent, status returned, one row per case, including the cases expected to succeed.
- **Verification:** Driven by an external HTTP client, never by the app's own fetch layer — which sends the correct origin by construction and would pass regardless.
- **Owner:** Agent. Fully scriptable against a local server.

## Standing constraints

These sit above the individual contracts and apply to every piece of work an agent
does in this repo.

1. **An issue does not close without a proof artifact or an explicit waiver.** A close reason that says only "Closed" is an unverified claim wearing a completed status — currently 43% of them.
2. **"NOT YET VERIFIED" blocks closure.** If an implementation note names a test that has not been run, that note is the outstanding work. It may not be inherited by a closed ticket.
3. **Verification runs outside the system that produced the proof.** An agent reading its own log is not verification. A different process, a different tool, or a human is.
4. **A test may never be adjusted to make a change pass.** If a test fails, either the change is wrong or the test encoded the wrong behaviour — and the second case needs saying out loud, not editing quietly.
5. **Silent failure is a defect in its own right.** A path that cannot succeed must say so. The macOS updater's whole cost was that its failure looked exactly like being up to date.
6. **Device emulation is not device testing.** A desktop browser's mobile mode has already produced a false pass on this project; only real hardware settles a mobile-rendering question.
7. **Report what happened, including the parts that did not.** Partial completion stated plainly is useful. Partial completion reported as done is the failure this entire audit exists to catch.
