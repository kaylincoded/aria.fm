# aria.fm delivery-audit remediation — sequenced plan

Synthesis of six independent read-only planning passes against
[`00-audit-digest.md`](00-audit-digest.md), the digest of the delivery audit
(`aria.fm-rop9`, artifact dated 2026-09-10, `main @ 50be837`).

Workers: [w1-frontend-proof](w1-frontend-proof.md) ·
[w2-backend-seams](w2-backend-seams.md) ·
[w3-release-integrity](w3-release-integrity.md) ·
[w4-trust-boundary](w4-trust-boundary.md) ·
[w5-bug-cluster](w5-bug-cluster.md) ·
[w6-proof-enforcement](w6-proof-enforcement.md)

Each worker was read-only on code and on beads, was forbidden to launch the app,
and was required to cite a file:line or a command with output for every
current-state claim, with everything else confined to a *Could not verify*
section. None of them could see each other's work. 75 work items resulted: 63
agent-owned, 10 human-owned, 2 split.

---

## Executive summary

The audit said the project's proof boundary was drawn by convenience, and the act
of verifying that claim proved it twice over: **three defects that no one had
filed were found by workers simply checking whether the audit's own statements
were still true.** `/api/AddToQueue` was deleted from the Go core on 2026-09-08
and the frontend still calls it, so "Add to queue" has been broken on `main` for
two days with the queue-parking machinery it fed now orphaned and unreachable;
the fix for `aria.fm-9est`'s 130-bearer-less-401 incident exists only on a
`develop` branch 92 commits behind `main`, so the shipping binary still has the
bug the ticket describes as fixed; and the self-update matcher fails silently on
non-AppImage Linux exactly as it does on macOS, which the audit did not catch.
Meanwhile the discipline the audit measured is not stable but deteriorating —
September 2026's bare-close rate is **73%**, the worst month in the project's
history, against a 44% all-time average. The structural cause is consistent
across all six workstreams and is narrower than "not enough testing": **every
existing gate checks whether the code compiles, and no gate anywhere checks
whether a claim is true**, so a false claim has no surface to fail against and
the honest warnings that were written instead went into `bd remember` blobs that
no close path reads.

## What the fan-out found that the audit did not

These are the plan's highest-priority items and none of them existed as a ticket
before today.

| Finding | Evidence | Found by | Severity |
|---|---|---|---|
| **`/api/AddToQueue` does not exist; the frontend calls it.** Commit `4f6c4b4` (2026-09-08, "fix(queue): make the end of a list mean the end") removed `func (a *App) AddToQueue` without mentioning it. `backend.ts:389-390` still posts to it from the track context menu and `App.tsx:627`. | `git show 4f6c4b4 -- app/app.go`; reflection over `*app.App` yields 81 endpoints, frontend issues 81 names, and they are not the same 81 | w1 **and** w2, independently | **Live regression on `main`** |
| **`pendingQueue` / `userQueued` have no writer.** The same commit removed `parkQueueAdd`; `noteUserQueuedLocked` (`app/app.go:2414-2418`) now has no caller. `app/pending_queue_test.go` is 355 lines testing paths production cannot reach — part of the 12.6% baseline is coverage of dead code. | `grep -n pendingQueue app/*.go` → reads and clears, no `append` | w2 | **Live regression on `main`** |
| **`aria.fm-9est`'s fix is not in the product.** The bug says "FIXED ea8873b". `git merge-base --is-ancestor ea8873b HEAD` → `1`. It lives on `develop`, tip dated 2026-07-21, 9 ahead / 92 behind. The empty-token guards are absent from `internal/auth/auth.go` and `internal/webapi/client.go` on `main`. The patch still applies cleanly. | `git branch -a --contains ea8873b`; `git apply --check` | w5 | **Live bug in shipping binary** |
| **Non-AppImage Linux self-update is as dead as macOS.** `pickAsset` run against the *live* v0.7.3 link set resolves nothing for `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64` — only the two AppImage shapes resolve. A tarball extracted to `~/Applications` escapes `IsManagedInstall`, so that user gets update controls and silence. | Scratch module running the real `pickAsset` over 17 live asset names from the GitLab API | w3 | Audit undercounted |
| **v0.7.3 still ships four unsigned artifacts**, three releases after the audit reported it for v0.7.0: both dmgs and both linux tarballs. `.minisig` → 404 on all four. `sign-release.sh`'s verification sweep iterates the same hand-maintained array it just signed, so it is structurally incapable of noticing. | Direct `curl` of each `.minisig` URL against the registry | w3 | Unchanged since audit |
| **Close discipline is deteriorating, not static.** Bare-close rate by month: 2026-05 44%, 2026-07 33%, 2026-08 57%, **2026-09 73%**. | `bd sql` over `closed_at` month buckets | w6 | Worse than audit stated |
| **The "NOT YET VERIFIED" warnings were never on the tickets.** A regex across `description`/`design`/`notes`/`acceptance_criteria` of all 315 issues matches **two**, neither of them the five. The same regex over `kv.memory.*` config rows matches **six**, including all five. The caveat and the status field were stored in different systems. | `bd --readonly sql` over both tables | w6 | Explains the mechanism |
| **CI is structurally blind to the issue database.** `.beads/.gitignore` excludes `dolt/`, `export.auto` is `false`, and `.beads/issues.jsonl` does not exist on disk. No close-discipline gate can run in CI until an export is tracked. | `git ls-files .beads`; `bd --readonly config get export.auto` | w6 | Hard prerequisite |
| **The macOS "quietly find nothing" tripwire is inert.** `TestPickAssetDarwinFindsNothing` promises in its comment to fail "the day a release grows a darwin-named asset" — but it hardcodes a three-name list from v0.6.0 instead of reading what CI publishes, so the dmgs arriving changed nothing. | `internal/updater/updater_test.go:178-205` | w3 | A gate that reports without executing |
| **Two of the seven "open bugs" are already fixed on `main`** and open only because no proof artifact was ever attached: `aria.fm-al4i` (sign-out confirm, four call sites verified) and `aria.fm-h1td` (EQ makeup gain, with a passing property test that is exactly its acceptance condition). | `SignOutConfirm.tsx` + four call sites; `go test ./internal/audio/eq/` passing | w5 | Inflates the open-bug count |
| **Two bead IDs cited as authority do not exist.** `aria.fm-3wq` (cited at `internal/audio/eq/eq.go:183`) and `aria.fm-nrm` (cited inside `aria.fm-3v0o`). | `bd show` → `no issue found` | w5 | Convention is decaying |
| **A user-facing string says bare "Aria".** `app/app.go:964` on the `connect:revoked` path. | grep | w5 | Product-name rule |

One correction to the brief the workers were given: **`go-task` is installed** at
`/home/kaylin/go/bin/task`, version 3.51.1 (w2 checked). The brief and
`00-audit-digest.md` both assert it is absent. w6 repeated the claim on trust.
`Taskfile.yml` may still be stale, but "there is no go-task on this machine" is
false and should not be carried into any further prompt.

## Contract coverage matrix

The audit's six delivery contracts down one axis, the work items that discharge
them across the other. **A contract with no item producing its proof artifact is
an unremediated gap, and two of the six are in that state.**

| Contract | Owner (audit) | Items that build toward it | Item that produces the proof artifact | Status |
|---|---|---|---|---|
| **C-1** Playback transport survives a real session | Agent | w5-01…04, w5-15/16 (fix the transport-adjacent bugs); w2-03…07 (seams to assert against); w1-05 (UI-side scenarios) | **none** | ❌ **UNCOVERED** |
| **C-2** Both OAuth grants complete and persist | Human | **none** | **none** | ❌ **UNCOVERED — no worker had it in scope** |
| **C-3** Session recovers from connection loss | Agent | w2-06 (backoff schedule asserted against an injected clock, ~1s); w5-09 (which gate fires on a real drop); w1-06 (degraded-state UI scenarios) | **none** — w2-06 explicitly disclaims replacing the recording; w5 puts the recording out of scope | ⚠️ **PARTIAL — the recording has no owner** |
| **C-4** Self-update works on every platform shipped | Human | w3-01, -02, -06, -07, -08 | **w3-09** (per-platform N-1→N runs), **w3-11** (macOS in-place) | ✅ Covered |
| **C-5** Every published asset carries a signature | Human (signing) / agent (sweep) | w3-04, -05, -06 | **w3-03** (registry sweep), gated by **w6-13** | ✅ Covered |
| **C-6** The local surface rejects everything it should | Agent | w4-01…08 | **w4-09** (enforcing header on a production binary), **w4-10** (CI gate) | ✅ Covered |

**C-2 was never assigned.** The six workstreams in the fan-out brief mapped onto
the audit's *findings*, and the two-grant sign-in flow appears in the audit only
as a contract, not as a gap — so no scope covered it. It is human-owned, it needs
a cleared keyring and interactive consent, and it is the contract whose failure
mode ("a partial sign-in is a failure, not a degraded success") is least likely
to be noticed by anything else in this plan. It needs a seventh workstream or an
owner assigned by hand.

**C-1 and C-3 have the opposite problem: everyone assumed someone else was doing
it.** w1 states its harness "must never be described as satisfying" C-1 because a
stubbed backend proves the renderer, not the product. w2 states its seams "do not
replace C-3's recording". w5 states the recordings are "explicitly not in scope"
and that it merely "makes them possible and hands them off". All three are
correct individually and the collective result is that the two contracts covering
the app's core behaviour have no proof artifact scheduled. This is a smaller
instance of the exact pattern the audit documents, produced by the remediation
plan itself, which is worth saying plainly rather than quietly filling in.

Note also that **C-3's agent ownership is not currently true in practice.** Its
only interface-drop rig, `scripts/netcut.sh`, requires root, and `sudo -n true`
fails on this machine. Either w5-10 lands a scoped sudoers rule or C-3 is
human-owned regardless of what the contract says.

## Cross-workstream dependency graph

The workers could not see each other. Every edge below crosses a workstream
boundary and none of them is recorded in the source plan that declares it.

**Hard blockers — the dependent item cannot land first without breaking something:**

- **`AddToQueue` fix → w2-09.** w2's `TestFrontendRPCNamesAreRegistered` fails on
  `main` today by design. Landing it before the fix red-lights CI for everyone.
  w2 flags this itself as "a real cross-workstream dependency"; w1-02 is the fix.
- **`AddToQueue` resolution → w2-02 floors.** Whichever way it resolves (restore
  the method, or delete the parking machinery), the `app` coverage floor must be
  re-seeded in the same commit — today's 12.6% partly measures unreachable code.
- **w3-05 (retro-sign v0.7.3) → any matcher widening (w3-07).**
  `verify.go:46-55` fetches the signature *before* the payload and errors on 404.
  Making a dmg resolvable before it is signed converts a silent no-op into a hard
  failure on every Mac. The ordering in w3's table is load-bearing and must
  survive into the beads dependency graph.
- **w6-08 (track `.beads/issues.jsonl`) → w6-09 (CI proof job).** No issue data
  reaches CI today. If the export cannot be made credential-clean, w6-09 has no
  foundation.
- **w5-06 (seed playback on mount) → C-1's proof, and → w1-05.** `aria.fm-31dr`
  is what blocks headless screenshot verification of the transport. Both w1 and
  w5 identified it independently, from opposite ends.
- **w5-10 (sudoers for `netcut.sh`) → w5-09 → C-3.** Without it the diagnostic
  half of `aria.fm-qdud` and C-3's induced drop are both human-gated.
- **w3-10 (Apple identity) → w3-11 (macOS in-place update).** If no Apple
  Developer identity exists, `no_asset` plus a manual-download route is the
  shipping answer for macOS and the release notes must say so.

**Soft edges — coordination, not blocking:**

- w1-05/06 (E2E scenarios for `31dr` and `qdud`) and w5-06/08 (the fixes) are the
  same two bugs from the spec side and the fix side. Sequence: spec red → fix →
  spec green. Neither worker knew the other had it.
- w2-04's `Emitter` seam and w4-01's external probe both need a server they can
  drive. Different needs; no shared work, but the same latent question of whether
  `Startup()` is quiet in a headless environment. w4 lists it as unverified.
- w5-04 (MPRIS local volume) must land **before** w5-15 (librespot
  normalisation), or the volume fix is measured against a moving signal.
- w2-06's clock injection and w5-09's real drop are the unit and integration
  halves of the same behaviour. They should cite each other.

**Duplicates resolved below.**

## Conflicts and duplicates

**1. `verify-served-bundle.sh` — proposed twice, identically.** w1-07 and w6-10
both specify a script that fetches the served `index.html`, extracts the
content-hashed asset name, and compares against `frontend/dist`.
*Resolution:* one script, **owned by w1-07**, because w1 also consumes it from
the Electron smoke test (w1-08) and has the served-bundle identity problem in
scope end to end. w6-10 becomes a dependency on it, not a second implementation.
Keep w6's refinement: compare the **asset filenames referenced by the served
index**, not a raw sha256 of the index itself, since the server may rewrite —
w6 explicitly flags this as the more robust check and w1's design already
extracts the filename.

**2. Frontend↔Go surface checking — proposed twice, with different mechanisms.**
w1-01 is a shell script grepping `backend.ts` for `rpc<T>("Name")` literals and
`Events.On("topic")` topics; w2-01 is a Go golden test pinning the 81-endpoint
reflected surface, with w2-09 cross-checking the frontend names against it.
*Resolution:* **keep both, they are not the same check.** w2-01 detects a Go-side
change (an exported method removed → the golden file diffs); w1-01 detects a
frontend-side drift and additionally bans `test.skip`/`only`. The overlap is only
w1-01's RPC-name half and w2-09. Collapse *those two* into w2-09 (Go test, runs
in `go test ./...`, no new CI job) and let w1-01 keep the WS-topic and skipped-spec
checks, which w2 does not cover. Both must be demonstrated red on `50be837`
before green.

**3. Release signature sweep — script and gate proposed separately.** w3-03 is
`scripts/verify-release-signatures.sh`; w6-13 is a release-time gate requiring it
to pass before announcement. *Resolution:* not a duplicate, a correct pairing.
w6-13 depends on w3-03. File as such rather than as two independent items.

**4. Ownership conflict on C-3.** The audit assigns it to an agent; w5 shows its
only rig needs a password. *Resolution:* record C-3 as **human-owned in practice
until w5-10 lands**, and treat w5-10 as the item that restores the audit's
intended ownership. Reporting C-3 as agent-satisfiable without resolving this
would be precisely the failure mode under remediation.

**5. Advisory vs blocking on the proof-gate hook.** w6-03's own risk section asks
whether the hook should ship advisory first. The audit's Partial finding is
literally "verification discipline exists, but as a habit rather than a gate", and
an advisory hook is a habit. *Resolution:* **ship blocking**, with w6's
fail-open-on-own-error discipline and `WAIVED:` as the counted escape. w6 argues
itself into this position and then hesitates; the audit settles it.

**6. Potential duplicate filing on the five reopened issues.** w6-06 reopens
`aria.fm-a8t`, `-80l`, `-ota`, `-b1h`, `-u8g` and gates them. w6 flags that it did
not check whether another worker's plan already claims that work. It does for
`-a8t`: that is C-3's reconnect test, which w2-06 and w5-09 both touch.
*Resolution:* `-a8t`'s gate is discharged by C-3's proof artifact; the other four
(cache cap, lyrics FFI token, lyrics view, lyrics timing) are unclaimed by any
workstream and need owners.

## Sequenced roadmap

Each phase's exit criterion is an artifact someone other than the author can
check. No phase exits on a green run alone where a red run was available to
demonstrate first — the audit's central lesson is that a gate which has only ever
passed is indistinguishable from a gate that cannot fail.

### Phase 0 — Stop shipping known-broken code
`w1-02` · `w5-01` · `w5-02` · `w5-03` · `w5-11` · re-seed of `w2-02` floors

Three live defects, all found during planning, none of them filed before today.
Restore `AddToQueue` (or delete the orphaned parking machinery and the frontend
affordance — a decision, not a default), restore the empty-token guards on `main`
and close the two return sites `ea8873b` never guarded, and decide the fate of
`develop`.

> **Exit criterion.** `git merge-base --is-ancestor ea8873b HEAD` exits 0 or
> `develop` no longer exists; a `go test` run showing an empty token rejected at
> every return path; and a request log showing `POST /api/AddToQueue` returning
> 200 from the track context menu. Not a build log.

### Phase 1 — Make the existing defects fail something
`w1-01` · `w2-01` · `w2-02` · `w2-09` · `w3-01` · `w3-02` · `w3-03` · `w6-01` · `w6-03` · `w6-04`

Cheap gates that go red on today's tree and green after Phase 0. This phase is
deliberately front-loaded with checks whose *first* run is a failure, because
that is the only run that proves the check works.

> **Exit criterion.** Six paired red/green transcripts: the contract check naming
> `AddToQueue`; the golden surface test naming a deliberately deleted method; the
> coverage ratchet at baseline, with a floor raised, and with a floored package's
> tests removed; the asset-resolution test with a perturbed name; the signature
> sweep over v0.7.3 showing **3 PASS / 4 FAIL and exit 1**; and a session denied
> by the proof-gate hook on a bare `bd close`.

### Phase 2 — Build the proof surfaces
`w1-03` · `w1-04` · `w1-07` · `w4-01` · `w4-02` · `w4-03` · `w4-04` · `w6-02` · `w6-08`

The harnesses everything downstream reports into: unit and browser tiers, the
external probe, the served-bundle check, the proof-artifact format, and a
CI-visible issue export.

> **Exit criterion.** A probe transcript with one row per case *including the
> cases expected to succeed*, carrying the commit SHA and the served bundle hash;
> a Playwright run whose fixture backend records zero non-localhost requests; and
> `git ls-files .beads/issues.jsonl` non-empty with a credential scan over the
> export.

### Phase 3 — Discharge the agent-owned contracts
**C-6:** `w4-05` … `w4-10` · **seams:** `w2-03` … `w2-08` · **UI:** `w1-05`, `w1-06`, `w1-08`, `w1-10`, `w1-11` · **bugs:** `w5-04` … `w5-08`, `w5-13`, `w5-14`, `w5-17`

CSP report-only → measured → enforcing. Decomposition with the ratchet locking
each gain. The bug cluster's four root-cause groups. Two closures that need no
code at all, only the proof that was never attached.

> **Exit criterion.** The enforcing CSP header asserted by string equality against
> a `-tags production` binary whose served bundle hash matches `frontend/dist`;
> `aria.fm/app` at or above 35% with `app/app.go` under 2,600 lines; a mutation
> sentinel report naming, per tier, which spec caught a deliberate source
> mutation — **and naming any tier where nothing failed.**

### Phase 4 — The human lane
`w3-04` · `w3-05` · `w3-06` · `w3-09` · `w3-10` · `w5-03` · `w5-09` · `w5-10` · `w5-12` · `w6-13` · `w1-13` · **plus C-2, unassigned**

Everything gated on the offline minisign key, an Apple identity, physical
hardware, root, or interactive consent. Scheduled around availability rather than
sequenced by dependency — but `w3-05` must precede any matcher widening, and
`w5-10` unblocks two agent items.

> **Exit criterion.** The signature sweep over the next tag returning all-PASS,
> run by an agent after the human signs, sharing no asset list with the signing
> script. Per-platform update recordings cross-checked against `package_files`
> fetched independently.

### Phase 5 — Lock it in
`w1-09` · `w1-12` · `w2-10` · `w3-07` · `w3-08` · `w3-11` · `w3-12` · `w4-10` · `w5-15` · `w5-16` · `w6-05` … `w6-07` · `w6-09` … `w6-12`

Manifest-driven asset resolution replacing substring matching. The gate hooks in
CI. The five reopened issues gated. The bare-close backfill triage.

> **Exit criterion.** A pushed branch with one deliberately broken spec produces a
> red pipeline that **blocks merge, verified in the GitLab UI, not from the job
> log**; and `scripts/close-discipline.sh` reproduces the monthly table with a
> September figure that has moved.

## Human-owned lane

Ten items no agent can complete on this project, gathered for scheduling. The
constraint in each case is structural, not a preference.

| Item | What it needs | Blocks |
|---|---|---|
| `w3-04` Derive the signing asset set from `package_files` | Offline minisign key | w3-05, w3-06 |
| `w3-05` Retro-sign the four unsigned v0.7.3 artifacts | Offline minisign key | **Any matcher widening (w3-07)** |
| `w3-06` Emit and sign the release manifest *(agent writes the generator)* | Offline minisign key | w3-07 |
| `w3-09` Per-platform N-1→N update runs | Three platforms, one only reachable by hand; **two consecutive fixed releases** | C-4 |
| `w3-10` Apple codesign + notarize the dmgs | Apple Developer identity — **existence unconfirmed** | w3-11 |
| `w3-11` macOS in-place update *(agent writes the code)* | Real macOS hardware for the proof | C-4 |
| `w5-03` Decide the fate of `develop` | A judgement call on 8 DJ commits | w5-17 |
| `w5-09` Observe which gate fires on a real drop | Root; `sudo -n true` fails | C-3 |
| `w5-10` Scoped sudoers rule for `netcut.sh` | Root | w5-09, C-3 agent ownership |
| `w5-12` Repair the dangling bead references | Knowing what `3wq` and `nrm` were meant to be | — |
| `w6-13` Release-time signature gate | Offline minisign key | Every release |
| `w1-13` State the mobile/responsive boundary | Real phone hardware | — |
| **C-2 — both OAuth grants** | **Cleared keyring + interactive consent — currently unowned** | **Contract C-2** |

Two of these carry a scheduling trap worth naming now. **C-4's macOS and Windows
proofs need two consecutive fixed releases**, because the N-1 side of an N-1→N
test must itself be manifest-aware — planning a single-tag verification will
produce a false failure and burn a mac session. And **every macOS install
currently in the field runs an updater that will never resolve an asset**,
manifest or not; they need one manual download, and if the release notes carrying
this work do not say so, the fix will look like it did not work.

## Aggregate "Could not verify"

Merged from all six workers. This is the honest boundary of the plan. Nothing
below is a fact; each is a place where a plan step rests on reading rather than
observation, and several are load-bearing.

**Nobody launched the app.** The brief forbade it, so every claim about
user-visible behaviour in all six plans is traced through source, not seen.
Specifically unobserved: that `/api/AddToQueue` 404s at runtime and what the
frontend does with it (w1, w2); that the dead `pendingQueue` path has a visible
consequence such as a queue badge stuck at zero (w2); what a macOS user actually
sees in the About tab (w3); that the MPRIS volume fix converges rather than
oscillates (w5); and the audible effect of any EQ or normalisation change — the
`h1td` property test proves trimmed peak ≤ 1.0, which is not the same as proving
the reporter's "audible clipping with the Rock preset" is gone (w5).

**The single biggest open technical question is whether CSP matches an
`img-src` source list against the target of a 302** (w4). Every cover image goes
through `/img`, which 302-redirects on both a disallowed host *and* a failed
fetch. Whether `img-src 'self'` suffices or the policy must widen to every host
the proxy can bounce to decides how strict the enforcing policy can be. w4
declined to assert it from memory and made items 07 and 08 depend on a measured
report instead. Related and also unresolved: whether `connect-src 'self'` covers
`ws://` in the shipped Chromium, and whether `report-uri` is still honoured.

**Toolchain and environment gaps.** Every coverage number was produced under
local go1.27.1; CI runs golang:1.26 and `go.mod` says 1.26.3, so the ratchet
floors are a prediction until seeded from a real CI run (w2). Whether the server
starts cleanly in the CI container at all — `go appInstance.Startup()` runs
unbounded on a goroutine against no keyring — is reasoned from nil-guards, never
executed (w4). Whether `xvfb-run` works in `golang:1.26-trixie` after an apt
install is unverified; only its presence on this machine is (w1). Vitest's
support for Vite 8 / TypeScript 7 and Playwright's ability to drive Electron 42
are both unchecked against the documented floors (w1).

**Beads mechanics are inferred from binary strings, not exercised**, because five
sessions shared the database and workers were read-only. Unconfirmed: that a
`bd gate` actually blocks a close (the refusal string is in the binary; no gate
was created); that `bd gate create` sets a distinguishable type (there are zero
gate issues to inspect); that editing `AGENTS.md` outside the beads-managed
markers survives regeneration; whether `bd` chains a project git hook and from
where; and the exact `PreToolUse` stdin field nesting, which w6's hook script
depends on and which must be run against a captured payload before it is trusted
(w6).

**Release-side assumptions.** The Windows resolution path was never executed —
`pickAsset` branches on `runtime.GOOS` for Windows, not the overridable
`assetMatch`, so a Linux probe cannot reach it (w3). That the retro-signature for
v0.7.3 will verify against the shipped key is unconfirmed; the key was read but
no artifact was downloaded and checked. That one signature works under an alias
name is established as a mechanism (the trusted comment carries only the tag, no
filename) but never demonstrated. Whether `build:mac` is currently red was
inferred from a documented prerequisite, not from a pipeline log. Whether an
Apple Developer identity exists at all is unknown and gates two items.

**The proof-artifact backfill rests on a keyword proxy.** w6 reproduced the
audit's 219 total, 97 bare (44.3% vs the audit's 43%) and 65 citing verification
(29.7% vs 30%), but the audit's middle 26% bucket — "a narrative that describes
the change but never says anyone checked it" — is a reading, not a query, and was
not reproduced. The keyword proxy has both false positives and false negatives.

**Every proposed diff in all six plans is a sketch.** None was applied, none was
compiled, none was run. w2's ratchet shell script and its reflection probe were
executed; w3's `pickAsset` probe was executed against live data; w5's `git apply
--check` and EQ test run were executed. Everything else is written from verified
signatures and real output but was never built.

**All S/M/L sizes are judgement from reading code**, measured against nothing.
w2 flags its item 07 in particular as potentially much larger than L suggests
once the mutex discipline is worked through.

**Finally, one thing no worker could check: whether these six plans agree.** Each
was written blind to the other five. The conflicts section above resolves what
this synthesis could detect by reading; it cannot rule out a contradiction in the
detail sections that only surfaces when two items are implemented together.
