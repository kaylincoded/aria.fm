# Is a connectivity outage visible now?

> **The rig now.** `scripts/outage-run.sh`, `outage-observe.mjs` and `outage-timeline.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh outage`, decided by `build/bin/live-proof outage DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

`aria.fm-o8dt`, fixed and run 2026-09-19. Short answer: **yes — 9.8 seconds
after the cable, against a requirement of ~15.**

This is the counterpart to `docs/verification/aria.fm-a8t.md`, which measured
the same app before the fix across five live outages and got 357.7s, 530.8s,
and never. Nothing here re-derives that measurement; it is the baseline.

## What was wrong

`ConnectionBanner` rendered off `session:state`, which tracks the **librespot**
session. A pulled cable does not move that state for minutes, and sometimes not
at all — librespot's read-ahead buffer and the on-disk cache keep the audio
going, and the session only dies once the dealer's TCP retransmits time out. So
for the whole of an outage the app looked healthy, and the now-playing bar sat
on a track frozen at 0:04 of 8:01 while the network was gone.

`emitLoop` knew the entire time. Every 15 seconds, on every failed poll:

```
webapi: GET /v1/me/player → ERR (15.0s): context deadline exceeded
```

logged, and discarded. `decidePoll` folds every fetch error into `pollSkip` —
correct for the now-playing bar, which must hold its last state rather than
blank across a dropout, but that is also the line at which the knowledge that
the network was gone stopped.

## The fix

A second axis, `ReachState` (`app/reachability.go`): `unknown` / `ok` / `lost`.
Deliberately **not** folded into `SessionLifecycle` — a Web API outage with a
live librespot session is not a dropped session, and a UI claiming the wrong one
would be a different bug rather than a fix for this one. `aria.fm-tebo`
established the same from the other side: `connect:revoked` is not on this path,
because `postToken` classifies a network failure as transient.

Three values and not two, because "we are not asking" has to be distinguishable
from "we asked and got nothing": the axis stays `unknown` while signed out or
while the session is not connected, so it never reports an outage against
silence it caused itself.

Detection is a watchdog on its own goroutine, and that is load-bearing.
`pollPlayback` calls `GetPlaybackState` synchronously, so during an outage the
emit loop is blocked inside a 15s HTTP timeout — visible in `aria.fm-tebo`'s
frame log as 25 heartbeats in 100 seconds where there should be 50. A watchdog
living in that loop would inherit its blindness. The window is 10s, which fires
while the first poll is still hanging; waiting for that poll to *return* could
not meet ~15s at all, since the cut can land up to 2s before a poll starts.

The payload carries `last_ok_unix_ms` — an instant, not an age. An age is only
true at the moment it is sent, and a receiver rendering one as the present tense
is doing exactly what the now-playing bar did for 152 seconds in `aria.fm-tebo`'s
150s run, and what that run's own harness did. The renderer ages it against its
own clock, so one frame correctly describes a fifteen-minute outage.

## How it was checked

Same rig that proved the absence, on the same branch:

```
scripts/live-lock.sh -- scripts/outage-run.sh <out.json> all 120 --play
node scripts/outage-timeline.mjs <out.json>
```

A real `aria-server` built from this branch, a live authenticated librespot
session (`Authenticated as '31ely…'`, 2026-09-19T07:56:50Z), real playback
started through the app's own `ShuffleLibrary`, a real browser client on
`http://127.0.0.1:34115` scrolled 1500px into the Library, sampling itself twice
a second while every websocket frame was recorded. `all` is the cable-pull
analogue: tcp/4070 plus every Spotify address on 443, blackholed in an nftables
table of its own by a root-owned binary the harness cannot edit.

The cut is confirmed from the server's own log rather than from the harness —
**6** `context deadline exceeded` polls inside the window.

## What happened

```
cut applied .............. t+0
REPORTED UNREACHABLE ..... 9.8s after the cut   <- the ticket's "~15s"
session reported down .... 126.1s after the cut (the lagging indicator, again)
outage ended ............. 120.0s after the cut (the 120s cut expired)
drop happened during the outage: NO — it dropped after the network was back

banner appeared .......... YES (unreachable), in 224 samples
  ... vs the cut ......... 10.0s after it
  ... of which actionable  YES (unreachable), 10.0s after the cut
reachability recovered ... 1.8s after the outage ended
banner cleared ........... 7.7s BEFORE the reconnect

reach:state transitions:
     t+9.8s  lost
   t+121.8s  ok
   t+126.8s  unknown
   t+129.8s  ok

session:state transitions:
   t+126.1s  reconnecting attempt 1/4 next_retry 2000ms
   t+128.1s  connecting
   t+129.8s  connected
```

Two numbers, from two instruments that do not share a failure. **9.8s** is the
`reach:state` frame — what the backend sent. **10.0s** is the first 2 Hz DOM
sample carrying the banner — what a person would have seen. The server's own log
agrees independently:

```
reachLoop: Spotify unreachable — nothing has answered for 11s (0 failed polls so far)
```

"0 failed polls so far" is not a defect in the message. It is the ordering the
design predicts and a unit test pins: the watchdog fires at ~10s while the first
15s poll is still hanging, so the corroborating failure count arrives *after* the
banner does. A design that waited for the count could not have hit 15s.

### The session axis was useless again, and said so

`session:state` first moved at **t+126.1s** — 6.1 seconds *after* the network was
already back. Had the banner still depended on it, this run would have looked
like the five before it. The report names that explicitly rather than letting a
reader infer it from two adjacent numbers.

### The banner cleared, and the reconnect is not what cleared it

Reachability recovered at t+121.8s, 1.8s after the cut expired, and the strip
came down there — 7.7s *before* the session reconnected at t+129.8s. The sign is
real and the reduction prints it as "BEFORE" rather than as a negative duration,
for the same reason `aria.fm-a8t` did.

The brief `unknown` at t+126.8s is correct: the librespot session dropped, so
polling stopped and the axis stopped having an opinion. The session banner owns
that window.

### The frozen transport reading

The other half of this bug, and it is in the same frame as the banner.
`~/Projects/qa-workspace/sessions/aria-fm-o8dt-outage-visible-2026-09-18/run1.json.banner-unreachable.png`
(`sha256 4030b386…`) is the screen during the outage: the strip reading
`Can't reach Spotify — retrying. Last response 15s ago.`, the library holding 791
tracks at its scroll position, the sidebar still `AUTH:OK · READY` — and the
now-playing bar reading **`--:-- / 2:29`**.

From the samples: the clock counted 0:04 → 0:13 through the first ten seconds
(correct — reachability was still `ok` and the reading was still vouched for),
then went to `--:--` and stayed there for **220 of the 240 samples** inside the
cut. The duration is kept, because a track's length does not rot; only the
position does.

The glide is stopped too. Left running it would not merely hold a stale number —
it manufactures new ones at a second per second, counting confidently through a
track that stopped streaming minutes ago, which is what happens by default when
the last frame said `is_playing`.

### Nothing blanked, again

332 post-cut samples. Every one: `rows=35`, `scrollTop=1500`, no sign-in screen.
`connect:revoked` did not fire. `aria.fm-qdud` did not reproduce, which now makes
eight live outages across three records in which it has not.

## The regression coverage

The reason `aria.fm-a8t` sat unproven for four months is that nothing automated
could tell a healthy app from an app that had not noticed. A live run needs a
cable and a shared lock; these run on every commit.

- `app/reachability_test.go` — `TestOutageIsReportedWithinFifteenSeconds` replays
  run 3's shape (session `connected`, every poll timing out) and fails on its
  first assertion without the fix, because the defect's signature is silence and
  a test for silence has to assert that something was said. Four quiet cases are
  pinned beside it — signed out, session reconnecting, cold start, and an
  idle-but-reachable Spotify — since a banner that cries outage in any of those
  claims the wrong condition.
- `frontend/src/lib/reachability.test.ts` — 31 specs over the strip decision, the
  sentence, the age arithmetic and the withheld reading.
- `scripts/outage-timeline.test.mjs` — the CI gate, extended with run 3 before
  and after, and with the malformed-frame case so a bad frame cannot manufacture
  a discovery time.

**Red-proved, sixteen mutations, each restoring a different piece of the bug:**

| mutation | result |
|---|---|
| emitLoop keeps its knowledge (the original bug) | 2 failed |
| reachability tracks only the session, never reports lost | 5 failed |
| window widened past the 15s HTTP timeout | 2 failed |
| watchdog ticks too slowly to make the window | 2 failed |
| `ErrNoActiveDevice` counted as an outage | 2 failed |
| no grace for a session that has just connected | 3 failed |
| claims an outage when nothing is polling | 1 failed |
| restart accepted into a known outage | 1 failed |
| strip ignores reachability (the pre-fix banner) | 2 failed |
| outage rendered as a dropped session | 3 failed |
| unreachable strip put behind a reveal delay | 2 failed |
| now-playing bar echoes the position it cannot vouch for | 1 failed |
| transport stays `live` through an outage | 1 failed |
| age derived from a counter instead of the clock | 2 failed |
| harness cannot classify the unreachable strip | 2 failed |
| timeline ignores `reach:state` frames | 3 failed |

Restored: green.

## Run 4, and what was and was not done about it

`aria.fm-a8t`'s run 4 is folded into this bug and is **not** fully resolved. A
session restart requested *during* an outage stopped the player and then hung —
`librespot.Stop()` ran, `CallbackSink::stop` and `player:paused` are both in the
log, and then `spirc_task` never completed. 175 seconds later there was no
`connect:ended`, no `session:state`, and nothing on screen.

Two halves, and only one is fixable here.

**The silence is fixed.** With the session still reporting `connected` the poll
keeps running, so the outage is on screen from ~10s after the cut and stays there
through the whole hang. Run 4's "nothing on screen" cannot recur.

**The entry is refused.** `requestSessionRestart` now returns an error instead of
`nil` and declines when reachability is already `lost`, so Apply / Clear Cache /
autoplay / normalisation report "can't reach Spotify right now" instead of HTTP
200 followed by nothing forever. That is standing constraint 5 applied to the
same signal: a path that cannot succeed must say so.

**The hang itself is NOT fixed, and is scoped out explicitly.** It is spirc
blocking inside the FFI on an access point that is gone. Unblocking it means
either abandoning a spirc task mid-teardown — which risks a ghost Connect device
on the account, since librespot derives the device id from the name — or work in
the pinned `librespot-ffi` cdylib. Filed as **`aria.fm-l4h5`** with the evidence
and a reproduction, rather than attempted on the way past. The refusal above is a
guard, not a cure: the cut can still land in the window between the check and
`librespot.Stop()`, and an outage that *begins* after a restart was requested is
not covered at all. The test says so.

## What this does not prove

- **That a Spotify-initiated websocket close behaves this way.** Still untested,
  as in `aria.fm-a8t`. That case reaches `scheduleReconnect` and is the session
  axis's job, not this one.
- **That the reconnect schedule is correct.** Unit-tested against an injected
  clock in `aria.fm-ymmw`, and untouched here.
- **That 9.8s is portable.** One Linux host, one account, one AP region
  (`ap-guc3`). Unlike the pre-fix number, this one does not depend on TCP timeout
  behaviour — it is a local 10s timer against a 2s poll — so it should be far more
  stable than the 357.7s/530.8s/never it replaces. But it was measured once, here.
- **That the outage window is the right length for every network.** 10s is chosen
  against a 2s poll and a 15s HTTP timeout, both of which are this app's own
  constants. A flaky link that answers every 12s would flap the banner; no such
  link was tested.
- **Anything about the run-4 hang.** See above. One live run reproduced it, once,
  before the fix; nothing here re-ran it.
