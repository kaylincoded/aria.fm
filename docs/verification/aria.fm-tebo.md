# Which gate fires on a real connectivity drop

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
