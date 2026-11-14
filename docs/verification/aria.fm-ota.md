# Lyrics, end to end, against a real signed-in session

> **The rig now.** `scripts/lyrics-live-run.sh` and `lyrics-live-probe.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh lyrics`, decided by `build/bin/live-proof lyrics DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

`aria.fm-ota` (does the backend return lyrics) and `aria.fm-b1h` (does the view
render them), run 2026-09-18. Short answer: **both, on the first try.** The
401 the ticket was written against did not happen.

One record for two issues because they share one run. `ota` asks what the
backend returns; `b1h` asks what the view does with it. A single track with
synced lyrics answers both, and splitting them would have meant signing in
twice to ask one question.

## What was claimed

That `app.App.GetLyrics` returns real synced lyrics for a real track through
librespot's `session.spclient().get_lyrics`, and that `LyricsPage` renders
them.

Both were closed in May 2026 with the literal reason `Closed`, each carrying
its own note saying it had never been tried. `aria.fm-t0si` reopened them.

**The thing under test is not what `aria.fm-ota`'s description describes.** The
description specifies a hand-rolled Go `GET` against
`spclient.wg.spotify.com/color-lyrics/v2` with a login5 bearer, plus an
`lrs_get_access_token` FFI export to obtain that bearer. That path is gone.
What ships is `internal/librespot.Session.GetLyricsJSON` → `lrs_get_lyrics` →
librespot's own spclient, which already carries the login5 bearer *and* the
`client-token` header that color-lyrics also requires. `internal/webapi/lyrics.go`
is down to a JSON unwrap; there is no HTTP call in it. The verified thing is
the replacement.

## The track, and why this one

**Queen — Bohemian Rhapsody**, `spotify:track:2JiDi0qAXsPwhPqA2qaKGt`
(A Night At The Opera, 355154 ms).

Confirmed to have line-synced lyrics *before* the run, from
[lrclib.net](https://lrclib.net) — an open synced-lyrics database that is not
Spotify and not Musixmatch's API:

```
$ curl -sG https://lrclib.net/api/get \
    --data-urlencode 'artist_name=Queen' --data-urlencode 'track_name=Bohemian Rhapsody'
id 19079 · instrumental False · duration 355.0 · 56 synced lines
[00:00.15] Is this the real life? Is this just fantasy?
[00:07.13] Caught in a landslide, no escape from reality
[00:14.77] Open your eyes, look up to the skies and see
```

This matters because **a track that simply has no lyrics looks exactly like a
broken token path from the UI** — both land on "No lyrics available". Picking
the track from an outside source first is what stops a 404 from being read as
a pass, a fail, or a 401, depending on what the reader was hoping for.

The opening line is also distinctive enough that "did the right words render"
is a real assertion rather than "some text appeared".

## How it was checked

```
scripts/live-lock.sh --timeout 1800 -- scripts/lyrics-live-run.sh <outdir>
```

`scripts/lyrics-live-run.sh` starts `task dev`, waits for
`127.0.0.1:34115`, waits 20s more for librespot to finish connecting (before
that, `GetLyricsJSON` returns `ErrSessionNotReady`, which would read as a
lyrics failure rather than as a question asked too early), then runs
`scripts/lyrics-live-probe.mjs` and tears the app down.

Both halves are inside one `live-lock.sh` invocation on purpose. Wrapping them
as two would deadlock — `task dev` holds the flock for as long as the app is
up, so a separately wrapped driver could never get it and would exit 75
against its own app. `outage-observe.mjs` does not hit this because it attaches
to a server someone else is already running.

The probe asks the two questions through two different surfaces:

- **ota** — `POST /api/GetLyrics` from inside the page, reading the
  *uninterpreted* status and body. Not through the view, so the answer is the
  backend's.
- **b1h** — plays the track for real, clicks the actual transport toggle
  (`button[aria-label="Toggle lyrics"]`), and reads the resulting DOM. The view
  calls `GetLyrics` itself; it does not reuse the first answer.

## What happened

```
signed-in: {"rpc":true,"signInScreen":false}
track:     spotify:track:2JiDi0qAXsPwhPqA2qaKGt  Bohemian Rhapsody / Queen
GetLyrics: status 200 · syncType LINE_SYNCED · provider MusixMatch · 55 lines
           280    Is this the real life? Is this just fantasy?
           7370   Caught in a landslide, no escape from reality
           14950  Open your eyes, look up to the skies and see
playing:   Bohemian Rhapsody (progress 331ms)
rendered:  open=true pressed=true emptyState=false errorState=false
           55 paragraphs, first: "Is this the real life? Is this just fantasy?"
cross-check: openingMatches=true
VERDICT:   {"verdict":"both-pass","ota":"pass","b1h":"pass"}
```

No 401. No `get_token_with_client_id` was needed — the suggested fix on the
ticket was a contingency for a failure that did not occur, and the reason it
did not is that the path it was written about no longer exists.

The screenshot shows the synced half working too, which is `aria.fm-u8g`'s
territory rather than this one's: at 0:18 the highlighted line is
"Open your eyes, look up to the skies and see", whose `startTimeMs` is 14950.

## Three outcomes, kept apart

A 404, a 401 and a render failure all look like "no lyrics" from the UI. The
probe separates them at the transport, and two negative controls in every run
establish that it can in fact say something other than "here are your lyrics":

| probe | result | what it pins down |
|---|---|---|
| `GetLyrics("spotify:album:4LH4…")` | `500` + `{"error":"app: bad track uri …"}` | errors propagate as non-2xx with a body. A 401 could not hide. |
| `GetLyrics("spotify:track:0000…")` | `200` + `null` | the 404 path is reachable and is *distinct* from an error. |
| `GetLyrics(<the real track>)` | `200` + 55 lines | neither of the above. |

Code path for the middle row: spclient 404 → `librespot.ErrLyricsNotFound` →
`App.GetLyrics` returns `(nil, nil)` → HTTP 200 with body `null` → the view's
`empty` state. A 401 is not mapped to `ErrLyricsNotFound`, so it would come
back as a non-2xx carrying `ffi: internal error`, and the view would show
"Lyrics failed to load" with a Retry button — not "No lyrics available".

## Who checked it, from outside

- The line text was compared against **lrclib.net**, a different database
  fetched by a different process before the app was started. The probe fails
  on a mismatch, not on absence.
- The **backend** answer and the **view** answer were obtained through
  different surfaces, in different steps, with the view issuing its own call.
- **Red run.** With `ARIA_LYRICS_OPENING` set to a string that appears in no
  lyric, the same run against the same track reports
  `{"verdict":"defect","ota":"pass","b1h":"fail"}` and exits 1, with the note
  naming the actual discrepancy (55 lines rendered, opening did not match). So
  the green run is not a check that cannot fail — and the failure it produces
  is attributed to the right half.

## Artifacts

Out of git, per this directory's rules:

```
~/Projects/qa-workspace/sessions/aria-fm-lyrics-live-2026-09-18/
  green/lyrics-probe.json           sha256 d08a09e80992a5a3790afdd29996692fe2816caaf688290462a595bc47dd14e3
  green/20-lyrics-rendered.png      sha256 6377378f820aba5391ef53d4ea98b6cd4c2ce0d1db4393a075b1c8085ef41a77
  green/task-dev.log                sha256 acefb9f80a1ed44a1000e6deb66e4b2f09881ef3818c53c083c0fd165ceeb8fd
  red/lyrics-probe.json             sha256 ded4235730fdc4e06a1e08417b06de16d4327c7aee6f4e16e97ca3e5c46dce9e
  red/20-lyrics-rendered.png        sha256 afaf311bd08828b140f7d1cd7819bf845efb659008548bdec6532f9c6d8024a2
```

`lyrics-probe.json` carries every line the backend returned and every
paragraph the DOM held, so the comparison can be redone without the app.

## What this does not prove

- **One track, one account, one market.** `market=from_token` is implicit in
  the spclient call; a track whose lyrics exist in one market and not another
  would not show up here. Nor would a Premium/Free difference — this account is
  Premium.
- **Nothing about the UNSYNCED path.** `LyricsPage` has a separate branch for
  `syncType != "LINE_SYNCED"` (no auto-scroll, no highlight, a
  `provider · unsynced` footer). This track is `LINE_SYNCED`, so that branch
  was never entered. The CSP-sweep fixture does not cover it either.
- **Nothing about the 404 path *in the view*.** The 404 was exercised at the
  transport with a nonexistent track id; the "No lyrics available" empty state
  was not rendered in this run.
- **Nothing about the 401 path at all.** No 401 was produced, so the claim that
  it would surface as the error state rather than the empty state is read from
  the code, not observed. If the token path rots later, that reading is the
  thing to re-check first.
- **Timing accuracy is not measured.** The highlighted line matched the
  progress at one sampled instant. `aria.fm-u8g` owns that claim, and this is
  not a substitute for it.
- **The cdylib is pinned.** `librespot-ffi.version` is `v0.1.7`. The Rust side
  of `lrs_get_lyrics` lives in another repo and was not read; what is verified
  is the behaviour of the pinned binary through the Go boundary.
