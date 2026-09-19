# Where does a teardown during an outage actually block?

`aria.fm-l4h5`, measured and fixed 2026-09-19. Short answer: **in `spirc`'s
shutdown handler, on a PUT to the access point that is never given a
deadline** — and the fix is one layer below this repository, in librespot.
Measured here, four live runs: a teardown that did not complete in 3m49s, and
one that took 2m11s and only finished 43 seconds after the network came back,
complete in **10.1s**. On a healthy link the teardown still takes 0.6s.

The fix is **not shipped**. It lands in the librespot fork, needs a
`librespot-ffi` release and a pin bump, and the last section says exactly what
is left. Until then `aria.fm-o8dt`'s guard is what the app has, and it is a
race.

## What was already known, and what was not

`aria.fm-a8t` run 4 recorded the symptom: `librespot.Stop()` stopped the
player — `CallbackSink::stop bytes_written=8623360` and `player:paused` both in
the log — and then `spirc_task` never completed, for the remaining 175s.
`aria.fm-o8dt` refused the entry (`requestSessionRestart` declines when
reachability is already `lost`) and left the hang itself open.

What nobody had was the blocking site. "spirc blocking inside the FFI on an
access point that is gone" was the right neighbourhood and not an address, and
four candidates fit the same evidence: spirc awaiting a dealer round-trip, the
player thread parked, the runtime blocked on a join, or a channel nobody
drains.

## Where it blocks

`SpircCommand::Shutdown`, in `connect/src/spirc.rs`, did three things in this
order:

```rust
self.handle_pause();            // local: stops the player
self.handle_disconnect().await?;   // <- network, unbounded, and `?`
self.shutdown = true;
```

`handle_disconnect`'s first act is `notify()` → `connect_state.send_state()` →
`spclient.put_connect_state_request()`. That is an HTTPS PUT to
`<region>-spclient.spotify.com`, through a client with **no timeout of its
own**, inside a retry loop of `RequestStrategy::TryTimes(10)` with **no per-try
deadline** (`core/src/spclient.rs`). Nothing on that path is bounded by
anything except the kernel.

Run 1 caught it with `RUST_LOG=librespot=debug,librespot_connect=trace`, which
run 4 did not have:

```
08:56:15Z TRACE spirc]        Received SpircCommand::Shutdown
08:56:15Z DEBUG state]        update position to 0:09 at 8:56:15.008
08:56:15Z DEBUG http_client]  Requesting https://guc3-spclient.spotify.com:443/connect-state/v1/devices/ca02696d-…
08:56:15Z DEBUG player]       command=Pause
08:56:15Z INFO  callback_sink] CallbackSink::stop bytes_written=1610496 (~9.1s)
00:56:15 librespot event: player:paused
   ↓ 3m49s, of which the last 52s had the network back
01:00:04 aria shutting down
```

One `Requesting` line and no second one. That is the whole hang: a single
request that did not return, and did not reach its own retry either.

Four things this rules out, each for its own reason:

- **Not the player thread.** `CallbackSink::stop` returned and `player:paused`
  was emitted *after* it. The audio side was finished before the block.
- **Not a channel nobody drains.** The command was dequeued — `handle_pause`
  only runs inside `handle_command`.
- **Not a dealer round-trip.** The dealer is not on this path; it is closed
  after the loop, and the loop was never re-entered.
- **Not past `handle_disconnect` either.** That function's last act is
  `emit_session_disconnected_event`, which surfaces as
  `connect:session-disconnected` in the host log. No such line appears for as
  long as the AP is unreachable — not in run 1, not in `aria.fm-a8t`'s run 4,
  and in run 2 only once the network was back, 2m11s in, immediately before
  everything else finished. So the block is inside `notify()` or
  `became_inactive()`, both `spclient` PUTs, both before that emit.

`Shutdown: Invalidating session` lands 60s in and changes nothing, which is its
own piece of evidence: the loop condition `!self.session.is_invalid()` is only
read at the top of the loop, and the task is parked inside `handle_command`. A
fix that invalidates the session from outside cannot reach this.

### How long it lasts, and what ends it

Not "forever", and the difference is worth being exact about.

**Only the network ends it.** In run 2 the stuck PUT returned at 09:05:26 —
**2m11s** after the Shutdown command, and **43 seconds after the blackhole was
lifted**. Everything then ran at once in the same second: the `/inactive` PUT,
`EmitSessionDisconnectedEvent`, the trailing `notify()`, the connect-state
delete, the dealer close, `connect:ended`, and a normal restart. In run 1 the
same request had still not returned 3m49s in, 52 seconds after the network was
back, when the run was stopped — by which point `PUT /v1/me/player/pause` was
answering `404` and `awaitAriaDevice` had given up, because the device was
gone from Spotify while the app still called the session `connected`.

So the duration is the kernel's, not the app's, and the two runs disagreeing
(131s vs >229s) is what an unbounded retransmit looks like. What is consistent
across both, and across `aria.fm-a8t`'s run 4, is the part that matters: **for
the whole of the outage the teardown does not progress.** No `connect:ended`,
no restart, no transport command — the spirc select loop is not running at all
— and `pendingApplyRestart` stays true the whole time.

The likely mechanism, stated as the inference it is: the PUT went out on a
pooled, already-open connection, making it a data retransmit rather than a
refused connect — `tcp_retries2` is 15 on this host, roughly 15 minutes,
against `tcp_syn_retries` 6 (~127s) for a fresh connect. No socket state was
captured to confirm it.

**One branch does lose the teardown outright**, and that one is a code reading
rather than something a run here reached: `handle_disconnect().await?` returns
through `?` **before** `self.shutdown = true`. Run 2 took the other branch — the
request eventually succeeded — so the flag got set. Had it errored instead, the
loop would have kept running with the player already stopped and nothing left
to end it. The fix removes both cases by setting the flag first.

And the same command then fell through to the trailing `notify()` at the end of
`handle_command` — a second unbounded request to the same AP, reached only once
the first one returned. Run 2's log shows it firing, 2m11s late.

## The fix

In librespot, `connect/src/spirc.rs` (branch
`fix/aria-l4h5-teardown-without-ap` in `librespot-patched`, commit `3112248`):

- **Commit to the shutdown before touching the network.** `self.shutdown =
  true` and the command channel close now happen first, so no failure of the
  courtesy call can lose the teardown.
- **Bound the courtesy call.** `timeout(SHUTDOWN_NOTIFY_TIMEOUT,
  self.handle_disconnect())`, 5s — far above the ~200ms this takes on a working
  link, so a reachable AP is always told.
- **Return instead of falling through** to the trailing `notify()`.
- **Bound the two post-loop calls the same way**: `delete_connect_state_request`
  and the `unexpected shutdown` disconnect. That path is reached precisely when
  `session.is_invalid()`, which usually means the AP is what went away — the
  same bug with a different trigger, which is the other half of what this
  ticket asked for.

Worst case is therefore two sequential 5s waits, and that is what run 3
measured: 10.1s.

### What happens to the abandoned work

Nothing is abandoned, and that is the point of fixing it here rather than a
layer up.

What the timeout drops is one in-flight `hyper` request future. Dropping it
closes the socket; no thread is involved, no lock is held across it, and the
audio device is not in the picture — `CallbackSink::stop` ran before any of
this. The task then finishes normally and drops `SpircTask` → `Player` →
`Session` in its own time, on its own thread. Run 3's log shows exactly that,
in order: `closing dealer`, `drop Spirc[0]`, `Shutting down player thread ...`,
`PlayerInternal thread finished.`, `drop Session`, then `connect:ended`.

What is given up is telling the cloud promptly that the device has gone. Two
reasons that is the cheap half to lose:

1. It is already lost in any outage. A cable pull leaves exactly this state and
   Spotify handles it — the connect-state entry is tied to the dealer
   connection and expires.
2. **It cannot produce a second device.** The ticket's worry was that
   "librespot derives the device id from the name", so a half-dead session
   could double-register. It does not: `SessionConfig::default()` generates
   `uuid::Uuid::new_v4()`, and `librespot-ffi` fixes one `SessionConfig` per
   process in `lrs_init`. Every run here confirms it — one id per process,
   unchanged across a teardown and restart (run 4:
   `c2c11260-2113-49ec-a1b8-5baa286803c4`, before and after). The next session
   re-registers as the same device and overwrites the stale entry.

### Why not fix it in librespot-ffi instead

The tempting version is a `select!` in `run_playback` that gives up on
`spirc_task` and abandons it. That one really would abandon work, and the
constraint against it is not hypothetical:

```rust
impl Drop for Player {            // playback/src/player.rs
    fn drop(&mut self) { ... handle.join() ... }      // the player thread
}
impl Drop for PlayerInternal {
    fn drop(&mut self) { for handle in handles { let _ = handle.join(); } }   // every in-flight load
}
```

Abandoning the task runs both joins on a Tokio worker thread, on threads that
may themselves be blocked fetching audio keys or chunks from the network that
just went away. That is the "second session fighting the first" shape, bought
to avoid a hang. Bounding the awaits inside spirc gets the same completion with
none of it.

## How it was checked

Four live runs, one Linux host, one account, region `ap-guc3`, all under
`scripts/live-lock.sh`. Runs 2–4 were one lock hold. `all` is the cable-pull
analogue — tcp/4070 plus every Spotify address on 443, blackholed in an
nftables table of its own by a root-owned binary the harness cannot edit.

```
scripts/live-lock.sh -- scripts/outage-run.sh <out.json> all <secs> --play --drop-at=1
node scripts/outage-timeline.mjs <out.json>
```

`--drop-at=1` is what makes this reproducible **with `aria.fm-o8dt`'s guard
still in place and no product code weakened to reach it**. The forced restart
fires at the first 5s tick after the cut; reachability does not report `lost`
until ~10s. The restart is therefore accepted by a guard that is telling the
truth at the moment it is asked — which is the race the o8dt report named, now
driven on purpose.

Which cdylib each run loaded is in its own server log
(`librespot: using cdylib override …`), and the artifacts are beside the runs:

| run | cdylib | sha256 |
|---|---|---|
| 1 | released 0.1.7, the embedded one | `bc14450c…` |
| 2 | control build: same worktrees, spirc **unpatched** | `11cc8444…` |
| 3, 4 | fixed build: identical but for `spirc-fix.patch` | `16241219…` |

Run 2 exists so the result is not "a locally built cdylib behaves differently
from CI's". Same tree, same toolchain, same command, one patch of difference.

Rebuilding either cdylib, from worktrees that leave both sibling checkouts
untouched:

```
git -C ~/Projects/librespot-patched worktree add -b <branch> ../librespot-patched.fix-l4h5 HEAD
git -C ~/Projects/librespot-ffi     worktree add -b <branch> ../librespot-ffi.fix-l4h5 HEAD   # = the 0.1.7 tag
# in the librespot-ffi worktree's Cargo.toml, a local-only [patch.crates-io]
# pointing all six librespot crates at ../librespot-patched.fix-l4h5/<crate>
cargo build --release      # target/release/liblibrespot_ffi.so
ARIA_LIBRESPOT_FFI=<that .so> scripts/live-lock.sh -- scripts/outage-run.sh …
```

The control is that tree with `connect/src/spirc.rs` reverted; the fix is
`spirc-fix.patch`, archived beside the runs. The fork differs from crates.io
`librespot 0.8.0` only in `core/src/login5.rs` (an added method nothing on
this path calls) and, for the fixed build, `connect/src/spirc.rs` — verified
with `diff -rq` against the registry sources, per crate.

## What happened

| run | build | teardown requested | session ended |
|---|---|---|---|
| 1 | released 0.1.7 | t+5.0s into a 180s cut | **not in 3m49s**, when the run was stopped |
| 2 | control (unpatched) | t+5.0s into a 90s cut | **2m11s later** — 43s after the network came back |
| 3 | fixed | t+5.0s into a 90s cut | **10.1s later**, during the outage |
| 4 | fixed, AP reachable | 0.7s before a 30s cut | **0.6s later** |

The reduction prints runs 1 and 2 as `NEVER — no connect:ended in the 220.9s /
130.0s the run kept watching`, and that wording is load-bearing: run 2's
`connect:ended` landed about a second and a half *after* the browser stopped
recording, so the harness is right about what it saw and the server log is what
says the rest. An observation window that closes while a teardown is
outstanding is a limitation of the rig, not a finding.

Run 3, from the server's own log:

```
09:05:56Z  Received SpircCommand::Shutdown          (the request)
09:05:56Z  Requesting https://guc3-spclient…/connect-state/v1/devices/d999c02c-…
09:05:56Z  CallbackSink::stop bytes_written=1536768
09:06:01Z  WARN shutdown: the access point did not answer within 5s — winding down without it
09:06:06Z  WARN connect state deletion timed out after 5s — leaving the entry to expire
09:06:06Z  closing dealer / drop Spirc[0] / Shutting down player thread … /
           PlayerInternal thread finished. / drop Session
01:06:06   librespot event: connect:ended          ← the event that never came
01:06:06   … new Session / new Spirc[1]: fastRestart, into the outage
```

`session:state` then moves to `connecting` at t+15.1s. Before the fix that axis
recorded nothing at all, in either hang run — the session sat at `connected`
describing something that was not happening, which is the sentence this ticket
was opened with.

Run 4 is the no-regression half: with the AP reachable the bound never fires,
the teardown still takes 0.6s, and the session is back at `connected` 31.0s
later — 1.0s after the outage that followed it ended.

### The instrument had to learn the word

The old reduction rendered run 1 as `no session drop was ever reported`, which
is true and the opposite of what happened. A defect whose signature is an
absence needs an instrument that can name the absence, so
`scripts/outage-timeline.mjs` now carries a teardown axis and
`outage-observe.mjs` records `restartRequestedAt` to measure it from (falling
back to the `player:paused` the teardown emits, and saying which anchor it
used). Five specs beside the existing sixteen, red-proved four ways:

| mutation | result |
|---|---|
| any `connect:ended` counts as the ending, regardless of order | 1 failed |
| an unfinished teardown measured against the cut, not the watch | 1 failed |
| the harness's own record of the request ignored | 3 failed |
| a teardown invented for a run that never asked for one | 1 failed |

Restored: 21 pass.

## What is left, and what the app does until then

The fix is in `librespot-patched`, which `librespot-ffi`'s **released** 0.1.7
does not use — its `Cargo.toml` at that tag has no `[patch.crates-io]`, so the
shipped cdylib builds against crates.io `librespot-connect 0.8.0`. (That source
is byte-identical to the fork's for both `spirc.rs` and `spclient.rs`, so the
diagnosis above is about the code the app is actually running.) Shipping it
needs, in order:

1. `librespot-ffi` to build against the fork — the redirect is already in
   flight on that repo's working branch for `aria.fm-dakj`.
2. A `librespot-ffi` release (0.1.8) and a bump of `librespot-ffi.version`
   here.
3. Ideally, the same change upstream in librespot, where it belongs: nothing in
   it is aria-specific.

Until the pin moves, the app on this branch still hangs the same way, and what
stands between a user and it is `aria.fm-o8dt`'s guard — which refuses a
restart into a *known* outage and cannot refuse one into an outage that starts
five seconds later. That is exactly how runs 1 and 2 were produced. No Go-side
change is offered here: the FFI call returns immediately and the Go side has
nothing to cancel, so anything it could do would be a nicer way to report the
wedge rather than a way out of it.

## Is `aria.fm-pak` the same defect?

**No.** Same family, different bug, and neither fix touches the other.

| | `aria.fm-l4h5` | `aria.fm-pak` |
|---|---|---|
| where | Tokio task inside the cdylib | Go, the SIGTERM cleanup path |
| what it waits on | an HTTPS PUT to spclient with no deadline | `oto`'s mux, on the audio device |
| trigger | a teardown requested while the AP is unreachable | SIGTERM while playing, sink-less device |
| what is stuck | the Connect session and every later transport command | the process, with :34115 held and /health 200 |

They do not interact. The interrupt path never waits on the librespot session —
`App.Shutdown` does not call `librespot.Stop()` — and a wedged spirc task holds
nothing `audioPlayer.Close` needs: `CallbackSink::stop` has already returned by
then, in every run recorded here. Fixing one leaves the other exactly as it
was.

One observation for whoever picks `pak` up, recorded because it was in front of
me and not chased: on this host a SIGTERM to a live authenticated `aria-server`
exits in **3ms with status 0**, so pak's hang did not reproduce — but neither of
`runBoundedShutdown`'s two outcome lines ("shutdown complete after …" /
"…exiting hard") is in the log, in that probe or in any of the four runs.
Something ends the process before that branch logs. That is a loose thread on
`pak`'s own path, not evidence about this one.

## What this does not prove

- **That 10.1s is the number everywhere.** It is two 5s bounds, so it is a
  property of the constant, not of the network. What the network decides is
  only whether the bound is reached at all.
- **That the shipped app is fixed.** It is not, and cannot be until the pin
  moves. Runs 3 and 4 measured a cdylib built here, loaded through
  `ARIA_LIBRESPOT_FFI`.
- **That the hang has only this trigger.** Two other unbounded calls on the
  same path are now bounded on the reasoning above, not because a run reached
  them. `delete_connect_state_request` was reached and did time out in run 3;
  the `unexpected shutdown` disconnect was not exercised.
- **Anything about the bring-up that meets an outage.** Run 3's restart was
  still `connecting` when the run ended, which is `aria.fm-a8t` run 5's
  134.8s-connect behaviour and untouched here.
- **That the retransmit story is the mechanism.** The kernel's timers explain
  the observed silence and the single `Requesting` line; no socket state was
  captured to confirm it.
- **That the teardown is lost rather than delayed.** Run 2 shows it completing
  once the network returns. The `?`-before-`shutdown = true` branch that would
  lose it outright is read from the source, not reached by a run here.
- **Anything about another machine.** One Linux host, one account, one AP
  region, `tcp_retries2 = 15`.
