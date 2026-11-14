# Which gate fires on a real connectivity drop

> **The rig now.** `scripts/outage-run.sh`, `outage-observe.mjs` and `outage-timeline.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh outage`, decided by `build/bin/live-proof outage DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

`aria.fm-tebo`, run 2026-09-13. Short answer: **none of them.**

## What was run

A real `aria-server` with a live, authenticated librespot session
(`Authenticated as '31ely…'`, `Country: "US"`, AP `ap-guc3.spotify.com:4070`),
and a real browser client on `http://127.0.0.1:34115` scrolled 1500px into the
Library with 35 rows rendered.

```
sudo -n /usr/local/sbin/aria-netcut 100 all    # every Spotify host, 100s
sudo -n /usr/local/sbin/aria-netcut 120 ap     # tcp/4070 only, 120s
```

The page sampled itself twice a second — sign-in screen present, banner text,
rendered row count, scroll position — and recorded every websocket frame by
wrapping `WebSocket` before the app loaded.

## What happened

| | `all`, 100s | `ap`, 120s |
|---|---|---|
| frames received | `aria:heartbeat` ×25 | `aria:heartbeat` ×70 |
| `session:state` | none | none |
| `connect:revoked` | did not fire | did not fire |
| ConnectionBanner | never appeared | never appeared |
| sign-in screen | never appeared | never appeared |
| library rows | 35 throughout | 35 throughout |
| scroll position | 1500 throughout | 1500 throughout |

The server knew. During the `all` cut it logged, every 15 seconds:

```
webapi: GET /v1/me/player → ERR (15.008s): context deadline exceeded
emitLoop: GetPlaybackState: … context deadline exceeded
```

and told the frontend nothing. That is `aria.fm-o8dt`.

## Why nothing fired

`connect:revoked` is not on this path, and the code says so: `postToken`
returns `ErrRefreshTokenRevoked` only for a 400 with `invalid_grant`, while a
network failure is status 0 and transient. Confirmed by observation, not just
by reading — it never fired.

The banner did not fire for a different reason. `ConnectionBanner` renders off
`session:state`, which tracks the **librespot** session. A Web API outage
cannot move it. And a blackholed access point did not move it either, because
with nothing playing there is no traffic to fail — nothing was reading from
that socket, so nothing noticed it was gone.

## What this does not show

`aria.fm-qdud`'s blanking **did not reproduce**. Nothing unmounted, no scroll
was lost. The remaining candidate is a drop during **active playback**, where
the audio stream stalls and librespot actually notices. That run has not been
done.

## Two false starts, both mine

- The first harness polled through Playwright locators with 5s timeouts, so one
  sample cost ~35s and the first landed *after* the 30s outage ended. It
  observed the recovery and reported "nothing happened" — the same words as the
  real result, for the opposite reason.
- The second used a 25s cut, too short for anything to notice with the app idle.

Neither would have looked like a mistake if the first "nothing happened" had
been written down as the answer. The fix was to sample inside the page at 2 Hz
and to record frames rather than infer from the DOM.

## Addendum: with playback active

Run the same day, after the idle runs. `ShuffleLibrary` started real playback,
then the same cuts. Both cuts are confirmed applied from the server log — 8 and
20 timed-out `/v1/me/player` polls respectively — so neither is a check that
quietly did nothing.

### 150s, every host blackholed, audio playing

The buffer covered the whole outage, so the session never dropped. What the
frontend received:

```
playback:state  t+10.9s   progress=388
playback:state  t+12.8s   progress=2386
        ... 152 seconds of nothing ...
playback:state  t+164.8s  progress=154396
```

The now-playing bar showed a track frozen at 2 seconds while it was really
2m34s in, then jumped forward 152s. No banner, no `session:state`, no toast.
0 of 237 samples at 2Hz showed a banner. The library held 35 rows at scroll
1500 throughout.

This is worse than the idle case: the app is not merely silent about the
outage, it is actively displaying state it knows is stale.

### 60s, every host blackholed, audio playing

Here the buffer did run dry, and the session genuinely dropped:

```
t+81.0s  player:end-of-track
t+83.6s  connect:session-disconnected
t+86.5s  session:state  reconnecting attempt 1/4 next_retry 2000ms
t+88.5s  session:state  connecting
t+90.1s  session:state  connected
```

Recovery took 3.6s end to end. **The banner still never appeared, and that part
is correct**: `ConnectionBanner.tsx` delays `reconnecting` by 4000ms on purpose,
so a fast reconnect stays invisible. The consequence is that the banner is
unreachable for anything the reconnect handles — it can only ever describe a
recovery that is already failing.

Note `player:end-of-track` for a track that stalled at 1m11s of ~3 minutes.
A dead stream is indistinguishable from a finished one (`aria.fm-9f4n`).

### The library still did not blank

Four shapes now — idle/`all`, idle/`ap`, playing/60s, playing/150s — and after
the scroll, 215 consecutive samples held `scrollTop=1500` and `rows=35`.
`aria.fm-qdud` does not reproduce this way.

### The harness repeated the bug it was measuring

Its own progress line printed `playing=true` for the entire outage, because it
read the last `playback:state` frame it had received — which is exactly what
the UI does. A harness reporting that everything looks fine, for the same
reason the thing under test reports that everything looks fine.

**Fixed.** The harness now lives at `scripts/outage-observe.mjs` and every
frame-derived reading goes through `scripts/outage-view.mjs`, which age-stamps
a value and withholds one it cannot vouch for. Past the freshness window
(6s — three missed 2s polls, well before the 15s HTTP timeout that produces
the gap) `isPlaying` is `null` and the log line reads
`playing=UNKNOWN (last playback:state was 151.0s ago; last known true)`. The
last heard value survives, under a name no caller can read as the present
tense.

DOM readings — the sign-in screen, the banner, row count, scroll position —
are read live on every sample and were never at risk; only the frame-derived
one could go stale silently, and it is the only one that did.

`scripts/outage-view.test.mjs` pins it, using the real epoch timestamps from
the 150s run: two frames 1,867 ms apart, then the 152,006 ms silence. Red-proved
three ways, each restoring a different piece of the original mistake:

| mutation | result |
|---|---|
| report the last frame's `is_playing` regardless of age (the original) | 3 failed |
| render the last known value confidently in the log line | 1 failed |
| a freshness window nothing can exceed | 3 failed |

Restored: 8 passed. It runs in CI's `check` job, so the harness cannot quietly
regress to lying while nobody is running an outage.
