# Does the connection banner appear when you pull the network?

> **The rig now.** `scripts/outage-run.sh`, `outage-observe.mjs` and `outage-timeline.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh outage`, decided by `build/bin/live-proof outage DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

`aria.fm-a8t`, run 2026-09-18. Short answer: **no — and the banner is not the
part that is broken.**

Five live runs. The banner component works exactly as designed, and rendered
its own text verbatim on a real drop. But a network cable pulled mid-playback
does not produce a drop for six to nine minutes, or at all, so the banner has
nothing to render and the acceptance test as written fails.

## What was claimed

The acceptance test written when the work was done in May, lifted onto the
ticket by `aria.fm-t0si`:

> Pull the network cable mid-playback → banner appears within ~15s.
> Restore network → banner clears.

## How it was checked

A real `aria-server` built from this branch, a live authenticated librespot
session (`Authenticated as '31ely…'`), real playback started through the app's
own `ShuffleLibrary` RPC, and a real browser client on
`http://127.0.0.1:34115` scrolled 1500px into the Library, sampling itself
twice a second while every websocket frame was recorded.

```
scripts/live-lock.sh -- scripts/outage-run.sh <out.json> all <secs> --play \
    [--tail=N] [--restore-on-drop=N] [--cut-on-restart]
node scripts/outage-timeline.mjs <out.json>
```

`all` is the cable-pull analogue: tcp/4070 plus every Spotify address on 443,
blackholed in an nftables table of its own
(`/usr/local/sbin/aria-netcut`, installed by `aria.fm-n3vh`).

Every run is confirmed to have actually cut something, from the server's own
log rather than from the harness — `GET /v1/me/player → ERR (15.0s): context
deadline exceeded`, once per failed poll:

| run 1 | run 2 | run 3 | run 4 | run 5 |
|---|---|---|---|---|
| 40 | 72 | 120 | 34 | 2 |

Run 5's 2 is not a weak cut, it is a different one, and the reason matters:
`emitLoop` only polls the Web API while the session state is `connected`
(`app.go`), and run 5 spent its outage with the session down. So its
corroboration is elsewhere — attempt 1's connect hung from t+12.1s to
t+146.9s and only completed 36.6s after the restore, which no reachable
network produces.

## What happened

### The five runs

| | cut | what the app did | banner |
|---|---|---|---|
| 1 | 300s, playing | 300s of unbroken audio from cache; session reported down at **t+357.7s**, 57.7s *after* the network was back | none, 0/811 samples |
| 2 | 900s, restore on drop | session down at **t+530.8s**; `reconnecting` held 2.0s, then `connecting` for 69.8s | none seen — sampler was blind to `connecting` |
| 3 | 900s, playing | **no drop at all.** Zero `session:state` frames in fifteen minutes | none, in any sample |
| 4 | 300s, restart forced 45s in | `librespot.Stop()` stopped the player, then spirc never wound down. No `connect:ended`, no `session:state`, 175s later | none |
| 5 | teardown first, then cut | the whole lifecycle, on a real outage | **yes — see below** |

Runs 1–3 are the acceptance test as written, three times, at 300s, 900s and
900s. In none of them did a banner appear, because in none of them did the app
learn the network was gone while it was gone. Run 1's drop landed a minute
after the restore, so the reconnect it triggered succeeded instantly and
described nothing. Run 3's fifteen-minute total blackout produced no session
event of any kind.

That is the answer to the ticket's question, and it is the same answer
`aria.fm-tebo` got at 60s and 150s. Five outages, five silences.

### Why the app does not notice

Two layers hold the illusion up. Audio keeps playing from librespot's
read-ahead buffer and the on-disk cache — 300 seconds of it in run 1, across a
track change — so nothing stalls. And the session itself only dies when the
dealer's TCP retransmits finally time out; in run 2 that was
`librespot_core::dealer: Websocket connection failed ... peer closed
connection` at t+526.4s, followed 4.4s later by the first `session:state`.
Discovery latency measured three times: **357.7s, 530.8s, and never**.

### Run 5: the banner, reached deliberately

Since waiting for the drop could not produce the condition, run 5 inverted the
order: tear the session down through the app's own restart path with the link
still up (`UpdateCacheLimit` rewritten with the value it already held, so
`settings.json` does not change), then blackhole the network the instant the
teardown lands — 0.72s after the request, cut applied 90ms later. The bring-up
is then the half that meets the outage, which is precisely the state a cable
pull is supposed to create.

```
     t-0.1s  connecting
    t+10.1s  reconnecting attempt 1/4 next_retry 2000ms
    t+12.1s  connecting                     <- this attempt hangs for 134.8s
   t+110.3s  (network restored)
   t+146.9s  reconnecting attempt 2/4 next_retry 5000ms
   t+151.9s  connecting
   t+153.7s  connected
```

What was on the screen, from the 2 Hz DOM samples — 372 samples, 341 of them
after the cut, 280 carrying a banner:

| t+ | banner |
|---|---|
| 3.2s | `Connecting to Spotify…` |
| 10.2s | *gone* |
| 15.2s | `Connecting to Spotify…` |
| 147.2s | *gone* |
| **151.2s** | **`Reconnecting to Spotify · attempt 2/4 · next try in 5s`** |
| 152.2s | *gone* |

`~/Projects/qa-workspace/sessions/aria-fm-a8t-reconnect-2026-09-18/run5-banner-connecting.png`
(`sha256 a28815c6…`) is the screen during the outage: the strip at the top, the
sidebar reading `AUTH:OK · CONNECTING`, the library still holding 791 tracks at
its scroll position — and the now-playing bar frozen at 0:04 of 8:01, which is
`aria.fm-o8dt` in the same frame.

**The component is fine.** Handed a `reconnecting` state it renders exactly
what the ticket specifies, attempt counter and countdown included. Three things
about when it gets to:

- The banner visible for almost the whole outage is `Connecting to Spotify…` —
  no attempt count, no countdown, no retry button. The one with the affordances
  was on screen for **1.0 second**.
- It appeared at t+151.2s, **41 seconds after the network was already back**.
  It describes the recovery, not the outage.
- `reconnecting` is nearly unreachable by design. `ConnectionBanner` delays it
  by 4000ms and the first backoff step is 2000ms, so attempt 1 can never be
  shown. Attempt 2 only became visible because attempt 1's connect hung for
  134.8s; had it failed promptly, its 5s window would have been the only
  candidate and the following steps never ran. `disconnected` — the terminal
  state with "Retry now" — was never reached in any run, because attempts that
  hang for minutes cannot exhaust a four-step budget.

### The clear

The banner did clear, and the reconnect is not what cleared it. It came down at
t+152.2s, **1.5s before** `connected` at t+153.7s — entering `reconnecting`
hides the strip again under the same 4000ms delay. The end state is correct
either way: at t+153.7s the session was back, and all 33 samples taken after
that show no banner.

### What did not happen, again

`aria.fm-qdud`'s blanking did not reproduce, in any of the five runs. Across
run 1, run 2 and run 5 alone, every post-cut sample — 783, 1337 and 341 — held
`rows=35` and `scrollTop=1500`. Nothing unmounted, no scroll was lost, and the
sign-in screen never appeared. `connect:revoked` never fired.

## Who checked it, from outside

Three instruments that do not share a failure:

- **The browser.** Banner text, sign-in screen, row count and scroll position
  are read live from the DOM at 2 Hz, in the page, by a process that is not the
  app. The banner reading is the rendered sentence, kept verbatim, not an
  inference from a frame.
- **The server's own log.** The `context deadline exceeded` lines, the dealer
  websocket failure, `reconnect attempt n/4`, and `Authenticated as` are
  written by the Go and Rust sides independently of anything the harness
  records, and are what confirm each cut actually bit.
- **nftables.** The outage is a rule installed by a root-owned binary the
  harness cannot edit, in a table of its own.

Neither the timings nor the banner text depends on the harness agreeing with
the app about anything.

## What this does not prove

- **That the reconnect schedule is correct.** It is asserted against an
  injected clock in `aria.fm-ymmw`, and that is a different claim from this
  one. Nothing here re-tests it, and it was never the open question — the
  ticket was reopened precisely because a schedule against a fake clock had
  been mistaken for a banner on a real drop.
- **That a cable pull cannot ever raise the banner.** Five outages of 300s to
  900s did not, and the mechanism explains why, but this is a measurement of
  behaviour and not a proof about all networks. A drop that Spotify itself
  initiates — the case `aria.fm-a8t`'s description is actually about, where the
  server closes the websocket — reaches `scheduleReconnect` the same way and
  was not tested here.
- **That run 5's drop is a cable pull.** It is not, and it is not offered as
  one. The session was torn down deliberately so that the bring-up would meet a
  real outage; what it establishes is what the banner does *once a drop is
  reported*, which is the half the first three runs could never reach. The
  cable-pull half is answered by runs 1–3, separately, and the answer is
  silence.
- **That the app recovers from every outage.** Run 4 says otherwise and is not
  resolved here: a session restart requested *during* an outage stopped the
  player and then hung with no teardown, no state change and nothing on screen,
  for the remaining 175s of the run. Folded into `aria.fm-o8dt`.
- **Anything about a machine that is not this one.** One Linux host, one
  account, one AP region (`ap-guc3`). TCP timeout behaviour is the load-bearing
  variable in the discovery latency, and it is not portable.

## Why `aria.fm-a8t` stays open

The test named on the ticket was run, five times, and the app failed it. Not
because the banner is broken — it works, and there is a screenshot and a
verbatim string to show for it — but because the state that drives it does not
arrive while a user is looking at a dead network.

The fix is `aria.fm-o8dt`'s: a state the banner can render for "the backend
cannot reach Spotify", distinct from "the librespot session dropped".
`emitLoop` already knows, 15 seconds in, on every failed poll. Until something
tells the frontend, this ticket cannot pass its own acceptance test, and the
gate it carried is discharged by having finally been run rather than by having
been satisfied.
