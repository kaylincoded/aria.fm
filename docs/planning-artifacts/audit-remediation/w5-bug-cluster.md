# w5 — bug cluster: triage of the "works, but not really" bugs

## Scope

Triage of the seven open bugs named in the delivery audit (`aria.fm-9est`,
`aria.fm-31dr`, `aria.fm-qdud`, `aria.fm-sfgf`, `aria.fm-al4i`, `aria.fm-3v0o`,
`aria.fm-h1td`) into delivery contracts C-1 (playback transport survives a real
session) and C-3 (session recovers from connection loss), grouped by root cause
rather than by symptom. This is a plan only: no code, config, `AGENTS.md` or
beads state was changed, and the app was never launched. Every current-state
claim below cites a file and line at `main @ 50be837`, or a command that was
actually run with its output. The headline result of the triage is that the
seven bugs are not seven pieces of work — **two are already fixed and are open
only because nobody produced a proof artifact, one is fixed on a branch that was
never merged, two share a single root cause in the librespot volume pin, and two
share a single root cause in React unmounting a subtree.** That regrouping is
the deliverable; the fixes that follow from it are mostly small.

## Current state

### The cluster is four root causes, not seven bugs

| Bug | Symptom as filed | Verified status | Root cause group |
|---|---|---|---|
| `aria.fm-9est` | 130 bearer-less 401s | **Fix exists, not on `main`** | G-1 stranded branch |
| `aria.fm-al4i` | Sign out has no confirmation | **Already fixed on `main`** | G-4 unproven-but-done |
| `aria.fm-h1td` | EQ presets clip | **Already fixed on `main`** | G-4 unproven-but-done |
| `aria.fm-sfgf` | MPRIS volume reverts to 1.0 | Open, root cause pinned | G-2 volume pin |
| `aria.fm-3v0o` | Source arrives full-scale and clips | Open, claims verified | G-2 volume pin |
| `aria.fm-31dr` | No now-playing bar on cold load | Open, root cause pinned | G-3 client never seeded |
| `aria.fm-qdud` | Connectivity loss blanks library | Open, mechanism pinned | G-3 React unmount |

### G-1 — `aria.fm-9est`'s fix is real, and is not in the shipping product

The bug description says "FIXED ea8873b". That commit exists and does what it
claims, but **it is not an ancestor of `main`**:

```
$ git merge-base --is-ancestor ea8873b HEAD; echo $?
1
$ git branch -a --contains ea8873b
  test/runner-verify
  develop
  remotes/origin/develop
```

`develop` is a stale branch: its tip *is* ea8873b, dated 2026-07-21, and it is
9 commits ahead of the merge base and 92 commits behind `main`.

```
$ git rev-list --left-right --count main...develop
92	9      (left = main-only, right = develop-only)
$ git log -1 --format='%ci' develop   → 2026-07-21 15:24:25 -0800
$ git log -1 --format='%ci' main      → 2026-09-09 21:34:36 -0800
```

The other 8 commits on `develop` are the DJ-companion feature set (`feat(dj):
…`), so the branch cannot be merged wholesale to recover one auth fix.

The guards are consequently absent from `main` today. `internal/auth/auth.go:195`,
`:211` and `:221` read `if !t.expired()` / `if !stored.expired()` with no
empty-token check, and `grep -n 'empty access token' internal/webapi/client.go`
returns nothing — `doOnce` at `internal/webapi/client.go:1255-1258` takes the
token and proceeds without inspecting it. The incident path the bug describes is
open in the shipping binary.

The patch still applies cleanly to `main`:

```
$ git show ea8873b -- internal/auth/auth.go internal/webapi/client.go | git apply --check -v
Checking patch internal/auth/auth.go...
Hunk #1 succeeded at 192 (offset 19 lines).
Hunk #2 succeeded at 212 (offset 19 lines).
Hunk #3 succeeded at 222 (offset 19 lines).
Checking patch internal/webapi/client.go...
Hunk #1 succeeded at 1256 (offset 30 lines).
```

Two further return sites that ea8873b did **not** guard still hand back an
unchecked token: `app/app.go:256` (`return cur.AccessToken` on the
authGen-changed path) and `app/app.go:264` (`return refreshed.AccessToken`,
where a refresh that answers with an empty access token is returned verbatim).
Restoring the commit alone therefore leaves the `webapi` guard as the only
backstop for those two, and a third consumer has no backstop at all:
`app/app.go:970` reads the librespot grant and passes it straight to
`a.librespot.StartWithToken(...)` at `app/app.go:1019` with no empty check.

### G-2 — the librespot volume pin is one root cause behind two bugs

`aria.fm-3v0o`'s claims are accurate; only its line numbers have drifted, since
`librespot-ffi` has since moved to 0.1.6 (`986d4e6 feat: zeroconf discovery +
reusable-credential start (0.1.6)`, `Cargo.toml:5`). At the current tip:

- `~/Projects/librespot-ffi/src/playback.rs:166` — `let player_cfg = PlayerConfig::default();`
- `~/Projects/librespot-ffi/src/playback.rs:167` — `let format = AudioFormat::S16;`
- `~/Projects/librespot-ffi/src/playback.rs:196` — `initial_volume: u16::MAX,`
- `~/Projects/librespot-patched/playback/src/config.rs:134` — `normalisation: false,`

So the source does arrive at full scale with normalisation off, exactly as
filed. Note that 0.1.6 has *already been published* for zeroconf — the version
number named in the bug's fix plan is spent, and the normalisation work needs
0.1.7.

`aria.fm-sfgf` is the same pin surfacing through D-Bus. Contrary to the bug's
own guess ("Proper fix: wire MPRIS Volume set -> actual playback volume"), the
write path **is** wired and has been since the original MPRIS commit:
`app/app.go:441-449` routes the D-Bus `Volume` write into `a.SetVolume(pct)`,
and `git log -S'SetVolume: func(v float64)' -- app/app.go` returns only
`34bf189`. The revert is a clobber on the publish side:

- `app/app.go:552` — `st.Volume = float64(ps.Device.VolumePercent) / 100.0`
- `app/app.go:534` — `Volume: 1.0` hard-coded in the `ps == nil` fallback state
- `internal/mpris/server.go:138` — `s.props.SetMust(playerIface, "Volume", st.Volume)` on every push

`ps.Device.VolumePercent` is the Spotify-cloud-side volume, which
`playback.rs:196` pins to maximum, so it is always 100 and always republishes as
`1.0`. The codebase already knows this and says so in a comment on the correct
accessor it fails to use here — `app/app.go:1866-1868`:

> "This is the value the slider should reflect — NOT
> `PlaybackState.Device.VolumePercent`, which is the Spotify-cloud-side volume
> that Aria pins to 100% per session."

`GetLocalVolume()` at `app/app.go:1868` is that accessor. The reported "~2s"
revert matches the poll period: `app/app.go:2851` documents a 2s ticker.

### G-3 — two UI bugs, both "state that only ever arrives by event"

`aria.fm-31dr`: `playback` is declared at `frontend/src/App.tsx:89` as
`useState<PlaybackState | null>(null)`. Of the twelve `setPlayback` call sites in
that file, nine are `(p) => (p ? … : p)` no-ops when the state is null, one is
the `link === "closed"` freeze at `:342`, and the only genuine seed is the
`playback:state` event handler at `:250`. There is no mount-time fetch: the
mount effect at `frontend/src/App.tsx:203-206` fetches version, signed-in state,
session state and cache stats, and no playback.

An RPC to do it already exists and has **zero callers**:

```
$ grep -rn 'GetPlaybackState' frontend/src/
frontend/src/lib/backend.ts:141:export async function GetPlaybackState(): Promise<PlaybackState | null> {
frontend/src/lib/backend.ts:142:  return rpc<PlaybackState | null>("GetPlaybackState");
```

It is backed by `app/app.go:1272` and reachable, since `cmd/aria-server/main.go:288`
("registerAPI reflectively wires POST /api/<MethodName> for every exported App
method"). The reason waiting does not help is server-side: `app/app.go:2851-2852`
— "pollPlayback fetches the current playback state and emits playback:state **if
it differs from the last snapshot**" — gated at `app/app.go:2949`
(`if !a.stateChanged(ps) { return }`). A client that connects between changes is
never told anything. The cached snapshot it should have been handed is
`a.lastState`, assigned at `app/app.go:2959`.

`aria.fm-qdud`: the bug's own ruling-out was correct — nothing in `LibraryPage`
clears `items`. Its four `setItems` sites are append (`:185`), prepend (`:251`),
the filter path (`:308`) and the initializer (`:105`); none resets to `[]`. The
list is destroyed by **unmount**, and there are two gates that unmount it:

- `frontend/src/App.tsx:939` — `if (!signedIn) { return ( … ) }` returns the
  sign-in screen for the whole tree, discarding every child's state.
- `frontend/src/App.tsx:1068-1078` — a ternary on
  `session?.state === "premium-required" || session?.state === "not-registered"`
  renders `AccountBlockedPrompt` **instead of** `LibraryPage`.

The second is the notable one because it is inconsistent with the idiom used
five lines below it: library-vs-search switching at `frontend/src/App.tsx:1081`
and `:1101` uses `style={{ display: … }}`, which keeps both mounted. The
account-blocked branch is the one place that swaps by unmount, and it takes
scroll position and the whole loaded page set with it.

The backend is not the culprit. `pollPlayback` deliberately holds state during a
dropout — `app/app.go:2865-2870` returns early when
`state != SessionConnected`, with the comment "Hold the last-known state instead
so the user sees uninterrupted playback metadata throughout the dropout."

What I could **not** establish by reading is which of the two gates actually
fires during a real WAN drop; see "Could not verify".

### G-4 — two bugs are finished work with no proof attached

`aria.fm-al4i` is implemented on `main`. `frontend/src/components/SignOutConfirm.tsx`
exists, and exactly four call sites set the dialog — matching the four entry
points the description claims:

| Line | Owning component |
|---|---|
| `frontend/src/App.tsx:968` | `Sidebar` (rail, opens at `:953`) |
| `frontend/src/App.tsx:1009` | `Sidebar` (drawer, opens at `:990`) |
| `frontend/src/App.tsx:1076` | `AccountBlockedPrompt` |
| `frontend/src/App.tsx:1208` | `CommandPalette` (opens at `:1196`) |

`handleSignOut` (`frontend/src/App.tsx:448`) is invoked from exactly one place,
the dialog's `onConfirm` at `frontend/src/App.tsx:1169`. The capture-phase
Escape claim also holds: `frontend/src/components/SignOutConfirm.tsx:31-32`
registers and removes `keydown` with the capture flag `true`.

`aria.fm-h1td` is implemented on `main`, and is the one bug in this cluster that
already has the kind of proof the audit asks for. `internal/audio/eq/eq.go:194-195`
applies `* c.makeup` to both channels before the int16 clamp; `makeupFor`
(`internal/audio/eq/eq.go:227`) derives the trim from the measured peak of the
whole cascade rather than the largest band gain — which is the stronger of the
two options the bug proposed. The clamp comment at `internal/audio/eq/eq.go:179-184`
records the change. Tests assert the property directly and pass:

```
$ go test ./internal/audio/eq/ -run 'TestPresetsNeverExceedUnity|TestFlatMakeupIsUnity|TestPresets' -v -count=1
=== RUN   TestPresets
--- PASS: TestPresets (0.00s)
=== RUN   TestPresetsNeverExceedUnity
--- PASS: TestPresetsNeverExceedUnity (0.01s)
=== RUN   TestFlatMakeupIsUnity
--- PASS: TestFlatMakeupIsUnity (0.00s)
PASS
ok  	aria.fm/internal/audio/eq	0.013s
```

`TestPresetsNeverExceedUnity` (`internal/audio/eq/eq_test.go:328`) walks every
shipped preset and asserts `peak * makeup <= 1.0001`, which is exactly h1td's
acceptance condition.

### Supporting facts

Base is green:

```
$ go build ./... → BUILD OK
$ go test ./internal/auth/ ./internal/webapi/ ./internal/mpris/ ./app/ -count=1
ok  	aria.fm/internal/auth	0.003s
ok  	aria.fm/internal/webapi	0.002s
?   	aria.fm/internal/mpris	[no test files]
ok  	aria.fm/app	0.040s
```

`internal/mpris` has no test files at all, so the sfgf fix has no existing unit
scaffolding to extend.

Frontend has no test runner of any kind — `find frontend/src -name '*.test.*' -o
-name '*.spec.*' | wc -l` → `0`, and `grep -n 'vitest\|playwright\|jest'
frontend/package.json` → no match. The available gates are `bun run typecheck`
(`tsc --noEmit`) and `bun run lint`, per `frontend/package.json`.

The outage rig `aria.fm-qdud` names exists and is well built —
`scripts/netcut.sh`, egress-only in its own nftables table `ariacut`, with
cleanup on every exit path, and an `ap` mode that drops only tcp/4070 for the
partial-failure case. **It requires root, and sudo on this machine requires a
password:**

```
$ sudo -n true
sudo: a password is required
```

Two bead IDs cited as authority do not exist in the database:
`bd show aria.fm-3wq` → `no issue found` (cited at `internal/audio/eq/eq.go:183`
as the reason for the makeup-gain change) and `bd show aria.fm-nrm` →
`no issue found` (cited inside `aria.fm-3v0o`'s own description).

One user-facing string breaks the product-name rule:
`app/app.go:964` emits `"Aria needs one more Spotify permission to play audio —
please sign in again."` This is on the `connect:revoked` path, which is one of
the two gates in G-3.

## Target state

Done, concretely:

1. **`aria.fm-9est` is fixed on `main`, not on a branch.** The three
   `internal/auth/auth.go` guards and the `internal/webapi/client.go` guard are
   present at `main`, the two unguarded return sites at `app/app.go:256`/`:264`
   are closed too, and `app/app.go:970` refuses to hand an empty token to
   `StartWithToken`. A Go unit test fails if any of them is removed again —
   which is the actual regression that happened here. `develop` is either merged,
   rebased onto `main`, or explicitly retired with its DJ commits re-homed, so
   the repo stops holding a second branch that looks authoritative.
2. **`aria.fm-sfgf` is fixed.** `busctl set-property … Volume 0.4` on
   `org.mpris.MediaPlayer2.aria` changes audible output and the value is still
   `0.4` sixty seconds and thirty poll ticks later. MPRIS publishes
   `GetLocalVolume()`, never `ps.Device.VolumePercent`.
3. **`aria.fm-31dr` is fixed.** A browser pointed at a running server while a
   track is playing renders the now-playing bar on first paint, with no
   playback event in between. This unblocks headless screenshot verification,
   which C-1's proof depends on.
4. **`aria.fm-qdud`'s symptom is structurally impossible.** `LibraryPage` is
   never unmounted by a session-state or connectivity transition; scroll position
   and loaded pages survive any state the app can enter short of sign-out. The
   remaining diagnostic question — which gate fires on a real drop — is answered
   with an observation from the `netcut.sh` rig, not a guess.
5. **`aria.fm-3v0o` is scoped and either done or explicitly deferred with a
   reason.** It is the only genuinely cross-repo item in the cluster and the only
   one that needs a `librespot-ffi` release; "done" means normalisation is
   enabled and exposed through the FFI start call at 0.1.7, the pin here is
   bumped, and a Preferences ▸ Playback toggle exists (default on).
6. **`aria.fm-al4i` and `aria.fm-h1td` are closed with proof artifacts**, not
   re-implemented. h1td's proof is the existing test run; al4i's is a short
   recording of all four entry points. Neither needs new code.
7. **No bead ID cited in a code comment is dangling.**

Explicitly not in scope: writing the C-1 and C-3 proof recordings themselves.
This plan makes them possible (item 3 in particular) and hands them off.

## Work items

| ID | Title | Size | Owner | Depends on | Proof artifact | Verification method |
|---|---|---|---|---|---|---|
| w5-bug-cluster-01 | Restore the empty-token guards on `main` (`aria.fm-9est`) | S | agent | — | `git log --oneline -1` on `main` showing the restored commit, plus a passing new unit test | `go test ./internal/auth/ ./internal/webapi/ -count=1 -run EmptyToken` run after the change, output pasted |
| w5-bug-cluster-02 | Close the two unguarded token return sites + the librespot consumer | S | agent | 01 | Diff plus test output covering `app/app.go:256`/`:264` and the `StartWithToken` path | `go test ./internal/auth/ ./app/ -count=1`; a table test asserting every return path rejects `""` |
| w5-bug-cluster-03 | Decide and execute the fate of the `develop` branch | S | human | 01 | The branch merged, rebased, or deleted, recorded in the bead close reason | `git branch -a --contains ea8873b` no longer lists a branch that is 92 commits behind `main` |
| w5-bug-cluster-04 | Publish local volume to MPRIS instead of the pinned cloud volume (`aria.fm-sfgf`) | S | agent | — | Terminal transcript: `busctl set-property` then two `busctl get-property` reads ≥60s apart | External D-Bus client (`busctl`/`playerctl`), never the app's own UI — per audit standing constraint 3 |
| w5-bug-cluster-05 | First unit tests for `internal/mpris` state mapping | M | agent | 04 | `go test ./internal/mpris/ -cover` output replacing today's `[no test files]` | Coverage report; a test that fails if `Volume` is sourced from `Device.VolumePercent` again |
| w5-bug-cluster-06 | Seed playback state on client mount (`aria.fm-31dr`) | S | agent | — | Headless-Chromium screenshot of a cold load with the now-playing bar populated, no playback event in the window | Screenshot plus the `/api/*` request log showing the seed call and no `playback:state` event before first paint |
| w5-bug-cluster-07 | Add `CurrentPlaybackSnapshot` returning the cached `lastState` | S | agent | — | Diff plus `go test ./app/ -count=1` | Unit test asserting it returns the held snapshot during a non-connected session state |
| w5-bug-cluster-08 | Stop unmounting `LibraryPage` on session-state change (`aria.fm-qdud`, structural half) | M | agent | — | Recording: scroll deep into Library, force the blocked state, return, scroll position intact | Observation against a running app with the state forced via the backend, not by editing React state |
| w5-bug-cluster-09 | Observe which gate actually fires on a real drop (`aria.fm-qdud`, diagnostic half) | M | human | 08 | `netcut.sh` run log alongside the frontend console showing whether `signedIn` or `session.state` moved | `sudo scripts/netcut.sh 60 ap` and `60 all`; both modes, since they fail differently |
| w5-bug-cluster-10 | Grant a scoped sudoers rule for `netcut.sh`, or accept human-run outages | S | human | — | The sudoers drop-in, or a written decision in the bead | `sudo -n scripts/netcut.sh 5 ap` succeeds without a prompt, or the decision is recorded |
| w5-bug-cluster-11 | Fix the user-facing bare "Aria" string at `app/app.go:964` | S | agent | — | Diff | `grep -rn '"Aria ' app/ internal/ cmd/` returns no user-facing string |
| w5-bug-cluster-12 | Repair the dangling bead references `aria.fm-3wq` and `aria.fm-nrm` | S | human | — | Updated comment/description citing a real ID | `bd show <id>` resolves for every ID cited in `internal/audio/eq/eq.go` and in `aria.fm-3v0o` |
| w5-bug-cluster-13 | Close `aria.fm-al4i` with a proof artifact | S | agent | — | Recording exercising all four entry points and confirming only the dialog signs out | Recording reviewed against the four call sites listed in Current state |
| w5-bug-cluster-14 | Close `aria.fm-h1td` with the existing test run as its proof | S | agent | — | The `TestPresetsNeverExceedUnity` output already captured above | Re-run at close time with `-count=1`; no new code |
| w5-bug-cluster-15 | Enable normalisation in `librespot-ffi` and expose it through the FFI start call (`aria.fm-3v0o`) | L | agent | 12 | `librespot-ffi` 0.1.7 diff plus a before/after peak measurement on the same loud master | Measured dBFS peak from a captured PCM sample, not a listening impression |
| w5-bug-cluster-16 | Bump the pin and add Preferences ▸ Playback normalisation toggle | M | agent | 15 | Screenshot of the toggle plus a served-hash check on the production build | Served bundle hash, per the project's own deploy rule — a build log is not evidence |
| w5-bug-cluster-17 | Regression test for `aria.fm-9est`'s real failure mode: a fix that leaves the repo | S | agent | 01, 03 | A CI step or test that fails when a known guard string is absent | Deliberately remove a guard locally, confirm the check goes red, restore |

## Detail

### w5-bug-cluster-01 — Restore the empty-token guards on `main`

**What changes.** Cherry-pick `ea8873b` onto `main`. It touches only
`internal/auth/auth.go` and `internal/webapi/client.go` and applies cleanly with
offsets (verified above with `git apply --check`).

**Why.** This is the single most consequential finding in my scope. `aria.fm-9est`
reads as a closed-loop success story — incident, diagnosis, fix, commit hash —
and the fix is not in the product. The audit's thesis is that work gets reported
complete without proof; this is the sharper version, where the work was genuinely
done *and still did not ship*, because the proof step that would have caught it
(check the fix on the branch that ships) was never required.

**Sharp edges.** Cherry-pick, do not merge `develop` — the other 8 commits are
the unrelated DJ-companion feature set, and dragging them into `main` behind an
auth fix would be a far larger change than anyone reviewing "restore the token
guard" expects. The commit message should say it is a restoration and name the
branch it came from, so the next reader does not think the bug recurred.

### w5-bug-cluster-02 — Close the two unguarded return sites and the librespot consumer

**What changes.** Add the same empty check to `app/app.go:256` and `:264`, and
refuse an empty token before `a.librespot.StartWithToken(...)` at `app/app.go:1019`.

**Why.** ea8873b guarded three of five return paths in `GetAccessToken`. The two
it missed are covered by the `webapi` guard only for Web API calls; the librespot
grant path at `app/app.go:970` has no equivalent backstop and would hand an empty
string to the FFI. The audit's standing constraint 5 applies directly: a path that
cannot succeed must say so.

**Sharp edges.** The `authGen != gen` path at `app/app.go:256` returns the *newer*
token deliberately — the guard must reject an empty one without discarding the
generation logic. Failing there should surface as a normal auth error that the
existing reconnect backoff already handles (`app/app.go:986` calls
`a.scheduleReconnect()` on transient errors), not as a new terminal state; getting
this wrong converts a recoverable blip into a sign-out prompt, which is exactly
the `aria.fm-qdud` failure mode.

### w5-bug-cluster-03 — Decide the fate of `develop`

**What changes.** Merge, rebase, or delete `develop` (and `origin/develop`).

**Why.** A branch 92 commits behind `main` whose tip is a real bug fix is a trap
that has already caught this project once. Leaving it is how the next fix gets
stranded.

**Sharp edges.** Human-owned because deleting a remote branch carrying 8 unmerged
feature commits is not an agent's call, and because the DJ work relates to the
BYODJ integration whose scheduling only the user knows. If the answer is "keep
it", it should be renamed to something that does not read as the integration
branch.

### w5-bug-cluster-04 — Publish local volume to MPRIS

**What changes.** `app/app.go:552` sources `st.Volume` from `a.GetLocalVolume()`
rather than `ps.Device.VolumePercent`, and the `ps == nil` fallback at
`app/app.go:534` does the same instead of hard-coding `1.0`.

**Why.** The clobber is `internal/mpris/server.go:138` republishing a value that
is pinned to maximum upstream. `GetLocalVolume()` already exists and its own
doc comment (`app/app.go:1866-1868`) says in as many words that
`Device.VolumePercent` is the wrong source. This is a two-line fix to a bug that
has been open since July and that another project (byodj) has already routed
around at the PipeWire layer.

**Sharp edges.** Check the loop before shipping: a D-Bus write calls
`cbs.SetVolume` → `a.SetVolume` → `scheduleVolumePersist` + `volume:local`, and
the next poll republishes `GetLocalVolume()`. godbus's `prop.Change` machinery
only emits `PropertiesChanged` when the value differs, so this converges rather
than oscillating — but that is reasoning, not an observation, and the 60-second
proof read is what settles it. Second edge: after this fix, a local volume change
does not reach MPRIS until the next 2s tick. That is acceptable, but if it reads
as laggy the follow-up is to push MPRIS state from `SetVolume` directly rather
than to shorten the poll.

### w5-bug-cluster-05 — First tests for `internal/mpris`

**What changes.** A `server_test.go` covering the `State` → property mapping,
including a case that fails if `Volume` is ever sourced from the cloud value again.

**Why.** `internal/mpris` is at 0.0% and `go test` reports `[no test files]`.
The audit's point about coverage going where testing was pleasant applies here;
the state mapping is pure and entirely pleasant to test, it just never was.

**Sharp edges.** `NewServer` connects to a real session bus and will fail in CI.
Test the mapping function, not the D-Bus server — which means the `State`
construction in `pushMPRISState` probably needs extracting into a pure function
first. That refactor is the actual work; the assertions are trivial once it exists.

### w5-bug-cluster-06 / -07 — Seed playback on mount

**What changes.** Add `CurrentPlaybackSnapshot()` to `App`, returning the cached
`a.lastState` (`app/app.go:2959`), and call it from the mount effect at
`frontend/src/App.tsx:203-206`.

**Why.** `GetPlaybackState` already exists on both sides and has zero frontend
callers — the wiring was built and never connected. But the *snapshot* is the
better source than the existing RPC: it is the exact value the events carry, it
costs no Spotify round-trip on every client mount, and it still answers during a
dropout, when `GetPlaybackState` would hit a Web API that has stopped reporting
this device. Using the existing RPC is the smaller diff and a legitimate fallback
if the new method is contentious; it is strictly worse on all three counts.

**Sharp edges.** Do **not** extend this to the `link === "open"` reopen path at
`frontend/src/App.tsx:363-370`. The comment there explains that a fresh backend
process genuinely has no playback and answers 204, and that the carried snapshot
is deliberately preserved — re-fetching would blank the bar. Mount and reopen are
different cases and the existing reasoning for reopen is correct. Second edge:
this is the bug the `aria.fm-31dr` description says "blocks headless screenshot
verification of the transport bar" — so C-1's proof artifact depends on this
item, and it should be sequenced before any C-1 work rather than alongside it.

### w5-bug-cluster-08 — Stop unmounting `LibraryPage`

**What changes.** Convert the ternary at `frontend/src/App.tsx:1068-1078` from a
swap to an overlay: keep `LibraryPage` and `SearchPage` mounted and render
`AccountBlockedPrompt` above them, or hide them with `style={{ display: "none" }}`
— the pattern already used at `frontend/src/App.tsx:1081` and `:1101` for the
library/search switch.

**Why.** This makes the reported symptom structurally impossible without needing
to first prove which transition causes it. `items` is never cleared by
`LibraryPage` itself, so the only way to lose it is unmount; remove the unmount
and both the list and the scroll position survive whatever the session state does.
The audit is explicit that C-3 must not depend on `aria.fm-qdud`, and this
ordering respects that: the structural fix lands first and independently.

**Sharp edges.** `LibraryPage` keeps fetching while hidden, so confirm it does not
start a paging storm behind the prompt — it takes a `visible` prop already
(`frontend/src/App.tsx:1086`), which is the hook for suppressing that. The
`!signedIn` gate at `frontend/src/App.tsx:939` is a *separate* unmount and is left
alone deliberately: dropping to the sign-in screen genuinely should discard
account-scoped state. If item 09 shows that gate is the one firing on a blip, the
fix is to stop flipping `signedIn` spuriously, not to preserve state across it.

### w5-bug-cluster-09 / -10 — Observe the real drop

**What changes.** Run `scripts/netcut.sh` in both modes with the frontend console
open, and record whether `signedIn` or `session.state` moves.

**Why.** Reading the code narrows it to two gates and no further. Both candidates
have arguments against them: `connect:revoked` is emitted at only two places
(`app/app.go:964` and `:980`), the second gated on `ErrRefreshTokenRevoked`; and
`preflightAccount` (`app/app.go:1041-1053`) is careful to proceed optimistically
on network/5xx/429. But `preflightAccount` has a hole worth checking during the
run — if `GetCurrentUser` *succeeds* with an empty or partial body, `me.Product`
is `""`, `EqualFold("", "premium")` is false, and it returns `SessionPremiumRequired`
(`app/app.go:1057`), walling the user out on a malformed 200. That is a plausible
blip-to-blocked path and it is testable during the same outage window.

**Sharp edges.** Human-owned only because of the sudo password; the observation
itself is fully scriptable. Item 10 exists to remove that constraint — a sudoers
drop-in scoped to `scripts/netcut.sh` would make this agent-ownable and would also
unblock C-3, which the audit assigns to an agent while its only rig needs root.
That is a real inconsistency in the audit's ownership assignment, not a quibble.
Run `ap` mode first: it is the partial failure (session dead, Web API alive) and
is the more likely production shape.

### w5-bug-cluster-11 / -12 — Naming and traceability

`app/app.go:964` is a user-visible toast reading "Aria needs one more Spotify
permission…". Product name is aria.fm. This string sits on the `connect:revoked`
path, so it will be re-read during item 09 anyway.

`aria.fm-3wq` is cited at `internal/audio/eq/eq.go:183` as the authority for the
makeup-gain design and does not resolve; `aria.fm-nrm` is cited inside
`aria.fm-3v0o`'s description and does not resolve. The convention here is to
attribute decisions to bead IDs, which only works if the IDs exist. Human-owned
because finding the intended ID needs knowledge of what got renamed or deleted,
and because the fix touches beads, which this session must not write to.

### w5-bug-cluster-13 / -14 — Close the two that are done

Neither needs code. `aria.fm-al4i` needs a recording showing all four entry points
routing through the dialog and only the dialog signing out. `aria.fm-h1td` needs
nothing but the test run already captured in Current state, re-run at close time.

**Sharp edges.** These are the cheapest items in the cluster and the most
important to the audit's actual complaint. Two of seven "open bugs" in the
headline count are finished work whose only defect is a missing close reason —
which means the open-bug count itself is one of the unverified claims. Resist
re-implementing either: read the code, produce the artifact, close.

### w5-bug-cluster-15 / -16 — Normalisation

**What changes.** In `librespot-ffi`: replace `PlayerConfig::default()`
(`src/playback.rs:166`) with a config that enables normalisation, and thread
`normalisation_type` / `normalisation_pregain_db` / `normalisation_threshold_dbfs`
through the FFI start call. Publish 0.1.7. Bump the pin here, add a Preferences ▸
Playback toggle defaulting to on.

**Why.** This is the only item in the cluster that is genuinely large and genuinely
cross-repo. It is also the one whose absence explains the *shape* of two other
bugs: the `u16::MAX` pin at `src/playback.rs:196` is why MPRIS sees 1.0, and the
missing headroom is why the EQ needed makeup gain at all.

**Sharp edges.** The bug's plan says "publish v0.1.6" — that number is already
spent on zeroconf (`986d4e6`), so this is 0.1.7. Use librespot's `dynamic`
method, which carries the limiter that stops normalised-up quiet tracks from
clipping; the `basic` method does not and would trade one clipping bug for
another. Do not pursue the F32 alternative the bug describes as a "structural
alternative" in the same change — it ripples through `pcm.go`,
`backend_alsa_linux.go` and the oto config, and bundling it makes the diff
unreviewable. Measure the result: the proof is a dBFS peak from captured PCM, not
a listening impression, because the whole failure mode is inaudible-until-it-isn't.
Note also that enabling normalisation interacts with item 04 — once the source is
attenuated, local volume and MPRIS volume are operating on a different signal, so
sequence 04 first and re-read the MPRIS value after 16 lands.

### w5-bug-cluster-17 — Regression test for the failure that actually happened

**What changes.** A check that fails if the empty-token guards are absent.

**Why.** The defect in `aria.fm-9est` was not the missing guard — someone wrote
that guard correctly in July. The defect was that the guard left the shipping
branch and nothing noticed for 92 commits. A unit test on `main` is what would
have caught it, and it is the only item here that addresses the *class*.

**Sharp edges.** Test the behaviour (a manager holding a blank token with a valid
expiry must not serve it), never the presence of a string — a grep-for-source
check would pass on a rewritten-but-still-broken implementation, and would be
exactly the kind of proof-shaped non-proof this audit exists to catch.

## Proposed diffs

Not applied. Line numbers are against `main @ 50be837`.

### w5-bug-cluster-01 — restore the guards (equivalent to cherry-picking `ea8873b`)

```diff
--- a/internal/auth/auth.go
+++ b/internal/auth/auth.go
@@ -192,7 +192,11 @@ func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
 	if t == nil {
 		return "", ErrNotSignedIn
 	}
-	if !t.expired() {
+	// An empty access token is never servable regardless of expiry — a
+	// half-persisted keyring entry (SIGKILL mid-save) can look "fresh"
+	// while holding nothing; serving it spams Spotify with bearer-less
+	// requests ("Access token missing", aria.fm-9est).
+	if t.AccessToken != "" && !t.expired() {
 		return t.AccessToken, nil
 	}
 
@@ -208,7 +212,7 @@ func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
 	if t == nil {
 		return "", ErrNotSignedIn
 	}
-	if !t.expired() {
+	if t.AccessToken != "" && !t.expired() {
 		return t.AccessToken, nil
 	}
 
@@ -218,7 +222,7 @@ func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
 	// present a consumed token; on a load error fall back to the
 	// in-memory copy rather than failing a refresh that could work.
 	if stored, err := m.store.load(); err == nil && stored.RefreshToken != "" {
-		if !stored.expired() {
+		if stored.AccessToken != "" && !stored.expired() {
 			m.mu.Lock()
 			if m.authGen == gen {
 				m.token = stored
```

```diff
--- a/internal/webapi/client.go
+++ b/internal/webapi/client.go
@@ -1255,6 +1255,11 @@ func (c *Client) doOnce(ctx context.Context, method, path string, body []byte, o
 	if err != nil {
 		return 0, fmt.Errorf("webapi: get token: %w", err)
 	}
+	if token == "" {
+		// Never send a bearer-less request — Spotify 401s it as "Access
+		// token missing" and 130 of those look like being signed out
+		// (aria.fm-9est).
+		return 0, fmt.Errorf("webapi: empty access token")
+	}
 
 	var reqBody io.Reader
 	if body != nil {
```

### w5-bug-cluster-02 — the two return sites ea8873b missed

```diff
--- a/internal/auth/auth.go
+++ b/internal/auth/auth.go
@@ -249,13 +249,19 @@ func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
 	m.mu.Lock()
 	if m.authGen != gen {
 		cur := m.token
 		m.mu.Unlock()
 		if cur == nil {
 			return "", ErrNotSignedIn
 		}
+		if cur.AccessToken == "" {
+			return "", ErrNotSignedIn
+		}
 		return cur.AccessToken, nil
 	}
 	m.token = refreshed
 	err = m.store.save(refreshed)
 	m.mu.Unlock()
 	if err != nil {
 		return "", fmt.Errorf("auth: persist refreshed token: %w", err)
 	}
+	if refreshed.AccessToken == "" {
+		// A refresh that answers 200 with no access token is a failure,
+		// not a success with an empty value (aria.fm-9est).
+		return "", fmt.Errorf("auth: refresh returned an empty access token")
+	}
 	return refreshed.AccessToken, nil
 }
```

```diff
--- a/app/app.go
+++ b/app/app.go
@@ -986,6 +986,13 @@ func (a *App) startSession() {
 		log.Printf("aria: startSession: get access token: %v", err)
 		a.scheduleReconnect()
 		return
 	}
+	if token == "" {
+		// StartWithToken with an empty token fails at the AP handshake in a
+		// way that reads as a network problem. Treat it as the transient it
+		// is and let the backoff re-ask (aria.fm-9est).
+		log.Printf("aria: startSession: empty librespot access token — retrying")
+		a.scheduleReconnect()
+		return
+	}
```

### w5-bug-cluster-04 — MPRIS publishes local volume

```diff
--- a/app/app.go
+++ b/app/app.go
@@ -531,7 +531,7 @@ func (a *App) pushMPRISState(ps *types.PlaybackState) {
 	st := mpris.State{
 		PlaybackStatus: "Stopped",
 		LoopStatus:     "None",
-		Volume:         1.0,
+		Volume:         float64(a.GetLocalVolume()) / 100.0,
 		CanPlay:        true,
 		CanPause:       true,
 		CanGoNext:      true,
@@ -549,7 +549,11 @@ func (a *App) pushMPRISState(ps *types.PlaybackState) {
 	st.LoopStatus = repeatToLoopStatus(ps.RepeatState)
 	st.Shuffle = ps.ShuffleState
-	st.Volume = float64(ps.Device.VolumePercent) / 100.0
+	// Device.VolumePercent is the Spotify-cloud-side volume, which aria.fm
+	// pins to 100% per session (librespot-ffi initial_volume: u16::MAX), so
+	// publishing it here republished 1.0 on every 2s tick and clobbered
+	// external MPRIS writes within one poll (aria.fm-sfgf).
+	st.Volume = float64(a.GetLocalVolume()) / 100.0
 	st.PositionMicros = int64(ps.ProgressMs) * 1000
```

### w5-bug-cluster-07 — cached snapshot accessor

```diff
--- a/app/app.go
+++ b/app/app.go
@@ -1272,6 +1272,18 @@ func (a *App) GetPlaybackState() (*types.PlaybackState, error) {
 	return a.api.GetPlaybackState(a.ctx)
 }
 
+// CurrentPlaybackSnapshot returns the last state the poll loop emitted, or
+// nil if it has not emitted one. This is what a freshly-connected client
+// needs: pollPlayback only emits on change, so a client that mounts between
+// changes is never told what is playing (aria.fm-31dr). Preferred over
+// GetPlaybackState for seeding — no Spotify round-trip per client, and it
+// still answers during a dropout, when the Web API has stopped reporting
+// this device.
+func (a *App) CurrentPlaybackSnapshot() *types.PlaybackState {
+	a.mu.RLock()
+	defer a.mu.RUnlock()
+	return a.lastState
+}
+
```

### w5-bug-cluster-06 — seed on mount

```diff
--- a/frontend/src/lib/backend.ts
+++ b/frontend/src/lib/backend.ts
@@ -141,6 +141,12 @@ export async function GetPlaybackState(): Promise<PlaybackState | null> {
   return rpc<PlaybackState | null>("GetPlaybackState");
 }
 
+// The poll loop emits playback:state only on change, so a client that
+// connects between changes never learns what is playing. Seed from the
+// server's held snapshot on mount (aria.fm-31dr).
+export async function CurrentPlaybackSnapshot(): Promise<PlaybackState | null> {
+  return rpc<PlaybackState | null>("CurrentPlaybackSnapshot");
+}
+
```

```diff
--- a/frontend/src/App.tsx
+++ b/frontend/src/App.tsx
@@ -203,6 +203,10 @@
   useEffect(() => {
     backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
     backend.IsSignedIn().then(setSignedIn).catch(() => {});
+    // Seed the transport from the server's held snapshot. Without this the
+    // footer stays empty until the next playback change, which for a paused
+    // or steadily-playing session can be forever (aria.fm-31dr).
+    backend.CurrentPlaybackSnapshot().then(setPlayback).catch(() => {});
     backend.GetSessionState().then(setSession).catch(() => {});
```

### w5-bug-cluster-08 — overlay instead of swap

```diff
--- a/frontend/src/App.tsx
+++ b/frontend/src/App.tsx
@@ -1066,13 +1066,6 @@
-              {session?.state === "premium-required" ||
-              session?.state === "not-registered" ? (
-                // OAuth succeeded but the account can't drive aria — a
-                // terminal state (aria.fm-i31 / aria.fm-089). Block the whole
-                // pane with an explanation instead of letting every library
-                // fetch 403 into a broken-looking empty UI.
-                <AccountBlockedPrompt
-                  state={session.state}
-                  onSignOut={() => setConfirmSignOut(true)}
-                  busy={busy}
-                />
-              ) : (
-                <>
+              {/* Blocked account covers the pane; it must not REPLACE it.
+                  Swapping unmounted LibraryPage, discarding its loaded pages
+                  and scroll position, and a transient state change put the
+                  user back at the top of the Library (aria.fm-qdud). Same
+                  display-toggle idiom as the library/search switch below. */}
+              {blocked && (
+                <AccountBlockedPrompt
+                  state={session!.state}
+                  onSignOut={() => setConfirmSignOut(true)}
+                  busy={busy}
+                />
+              )}
+              <div style={{ display: blocked ? "none" : "contents" }}>
                   <div
                     style={{
                       display: nav.primary === "library" ? "block" : "none",
@@ -1080,7 +1073,7 @@
                     <LibraryPage
                       scrollRoot={mainRef}
-                      visible={nav.current.kind === "library"}
+                      visible={!blocked && nav.current.kind === "library"}
```

with, near the other derived flags around `frontend/src/App.tsx:177`:

```diff
+  // Terminal account states (aria.fm-i31 / aria.fm-089) cover the pane.
+  const blocked =
+    session?.state === "premium-required" || session?.state === "not-registered";
```

### w5-bug-cluster-11 — product name

```diff
--- a/app/app.go
+++ b/app/app.go
@@ -964,1 +964,1 @@
-			a.emitEvent("connect:revoked", "Aria needs one more Spotify permission to play audio — please sign in again.")
+			a.emitEvent("connect:revoked", "aria.fm needs one more Spotify permission to play audio — please sign in again.")
```

## Risks and open questions

1. **The `develop` discovery may not be the only one.** I checked branch
   membership for one commit because one bug description named a hash. Other
   closed bugs cite hashes I did not check. A sweep — every commit hash cited in
   a closed bead, tested with `git merge-base --is-ancestor … main` — is cheap
   and belongs in the orchestrator's scope rather than mine, but it is the
   highest-value follow-up I found.
2. **The audit assigns C-3 to an agent, and its only rig needs a password.**
   `scripts/netcut.sh` requires root; `sudo -n true` fails here. Either item 10
   lands or C-3 is human-owned in practice regardless of what the contract says.
   Reporting C-3 as agent-satisfiable without resolving this would be the exact
   failure the audit is about.
3. **The `qdud` structural fix cannot be proven by the same means as the
   diagnosis.** Item 08 makes the symptom impossible; item 09 finds the trigger.
   If 09 shows the `!signedIn` gate at `frontend/src/App.tsx:939` is what fires,
   then 08 fixed a real latent bug but not *this* user's report, and a third item
   is needed. I would rather say that now than discover it after closing qdud.
4. **`preflightAccount`'s empty-product path is a hypothesis.** `app/app.go:1057`
   returns `SessionPremiumRequired` whenever `me.Product` is not "premium",
   including when it is `""`. Whether a real blip can produce a 200 with an empty
   product I do not know; it is worth watching for during item 09 but I am not
   claiming it happens.
5. **Item 04 and item 15 interact.** Enabling normalisation changes the signal
   that local volume attenuates. Landing them in the wrong order means measuring
   MPRIS volume against a moving target. Sequence 04, then 15/16, then re-read.
6. **Three fixes here are frontend and the frontend has no test runner.** Items
   06, 08 and 16 can be gated only by `tsc --noEmit` and `eslint`, neither of
   which would catch any of these bugs. Their proof artifacts are therefore
   recordings and screenshots, which is weaker than a test, and this cluster is
   an argument for whoever owns the frontend-testing gap.
7. **Production-build verification applies to items 06, 08 and 16.** The
   production binary embeds the frontend; a passing `bun run build` proves
   nothing about what is served. Each of those items' proof must cite the served
   hash.

## Could not verify

- **Whether a real network drop actually triggers either unmount gate.** I proved
  `LibraryPage` cannot clear its own `items` and that two gates unmount it. Which
  one fires during an outage — or whether some third path does — needs the
  `netcut.sh` observation, which needs root, which needs a password. This is item
  09 and it is the reason `aria.fm-qdud` is split into a structural half and a
  diagnostic half rather than treated as one fix.
- **That the MPRIS fix converges rather than oscillates.** The godbus
  `prop.EmitTrue` machinery emitting only on change is my reading of the library's
  behaviour, not something I observed. Item 04's 60-second read is what settles it.
- **The audible effect of any of these fixes.** I did not launch the app, per
  instruction. Every claim about `aria.fm-3v0o` and `aria.fm-h1td` is about code
  and test output, never about sound. h1td's tests prove a mathematical property
  (trimmed peak ≤ 1.0), which is not the same as proving the reporter's "audible
  clipping with the Rock preset" is gone — the user's original complaint deserves
  a listening confirmation before close even though the property test passes.
- **That `librespot-ffi` 0.1.7 will behave as the bug predicts.** I read the
  config defaults and confirmed the flags exist and the values are as described.
  I did not build it, and I have not measured what enabling `dynamic`
  normalisation does to this signal chain. Item 15's peak measurement is the
  first real evidence.
- **The intended targets of `aria.fm-3wq` and `aria.fm-nrm`.** Both are cited as
  authority and neither resolves. I do not know whether they were renamed,
  deleted, or never existed.
- **Whether the four `aria.fm-al4i` entry points are the only ways to sign out
  from the UI.** I verified `handleSignOut` has exactly one caller in
  `frontend/src/App.tsx` and that four sites open the dialog. I did not audit for
  a sign-out reachable through a different mechanism — a keybinding, a menu item
  in the Electron shell, or a direct `/api/SignOut` call. Item 13's recording
  should look for one.
- **The 92/9 divergence figure's implications for anything outside this cluster.**
  I counted the commits and read their subject lines. I did not review what the 8
  DJ commits contain or whether anything else on `main` duplicates them.
