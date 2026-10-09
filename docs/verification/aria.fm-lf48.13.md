# aria.fm-lf48.13 — a repeatable performance harness, and a gate it can't fool

## What was claimed

`scripts/perf-harness.sh` measures six headline numbers on the signed-in
account through the server's HTTP API:

- **Library load**, cold and warm: the four calls the library surfaces make
  together on first open (`GetSavedTracks(50,0)`, `GetSavedAlbumsAll`,
  `GetFollowedArtistsAll`, `GetMyPlaylistsAll`), timed as one wall clock
  with each call as a diagnostic row.
- **Search**, cold and warm: every kind, one page of 20, as the search page
  asks for it.
- **Time to first audio**, cold and warm: from the Play request to the
  first non-silent sample at the audio output.

How a sample is taken:

- Each sample is a fresh `-tags production` server on a scratch port, with
  empty cache, config and data dirs. "Cold" is that process's first call,
  and "warm" is the same call again.
- Audio goes to a temporary PipeWire null sink (`PULSE_SINK`; the ALSA
  backend's "default" device goes through the pulse plugin). Nothing is
  audible.
- Time to first audio is read off the sink's monitor by `parec`, from
  outside the app. After each play, the harness checks that the server
  reports the requested track as playing.

The phase gate is `--base <ref>`. It builds the base commit (via
`git archive`) and the working tree side by side, samples them
alternately, seven each, flipping which goes first every round, and runs
`perf-harness compare`. A headline metric fails only when it's more than
10% slower and a one-sided Mann-Whitney test confirms it (p < 0.05). A
slowdown past 10% that the test can't confirm is INCONCLUSIVE, which exits 4
and doesn't pass.

The harness refuses to start while aria.fm is running. A second server would
register a second Connect device with the same name.

## How the design got here

The first design was the one the bead describes: runs saved to files, a
baseline from two runs with the run-to-run jitter recorded, and later runs
compared with it. It met the acceptance as written:

- **Two runs on one build (A, B):** jitter recorded per metric, for example
  first audio warm 4.3 ms, library cold 44 ms, saved tracks cold 179 ms.
- **Injected 200 ms:** a run with a 200 ms sleep added to every `/api`
  request failed the comparison, exit 1. Warm first audio went from 1155 to
  1361 ms.

It also failed as a gate:

- **A clean run D on the same build failed too.** The warm playlists call
  was +12%, while search was −40%. Search had drifted 40% within the hour.
- **The injected run hid the delay in places.** Search came in 170–340 ms
  *faster* than the baseline despite +200 ms, because the network had moved.

With the user, the gate became interleaved A/B. The first interleaved
version compared medians only:

- **A/A run 1:** passed.
- **A/B with 200 ms injected:** failed on first audio and search. Library
  showed only +4.7% and +1.6%.
- **A/A run 2:** *failed*, with library cold +17.8% on identical builds.

Per-sample spread on these metrics runs 20–100% (library cold 1361–2304 ms
within one seven-sample side). At seven samples, a median difference can't
resolve 10% on that. The Mann-Whitney test was added so that only confirmed
slowdowns fail, and an unconfirmed one is reported as INCONCLUSIVE.

## The gate, failing first

The same three-run sequence, with the significance test (artifacts
`gate2-*`, base and head both `9ce95ff`; the A/B head had the 200 ms
injected):

A/A run 1, passed (exit 0):

```
first_audio.cold    2050.9   1995.7   -2.7%   p 0.399  ok
first_audio.warm    1157.5   1157.5   +0.0%   p 0.500  ok
library.cold        1717.8   1769.6   +3.0%   p 0.222  ok
library.warm        1617.9   1583.6   -2.1%   p 0.695  ok
search.cold          681.7    672.5   -1.3%   p 0.351  ok
search.warm          713.4    659.8   -7.5%   p 0.875  ok
```

A/B with 200 ms injected into every `/api` request, failed (exit 1):

```
first_audio.cold    1972.6   1816.7   -7.9%   p 0.351  ok
first_audio.warm    1157.6   1367.5  +18.1%   p 0.001  REGRESSION
library.cold        1624.4   2041.1  +25.7%   p 0.005  REGRESSION
library.warm        1620.3   1794.0  +10.7%   p 0.020  REGRESSION
search.cold          629.5    940.4  +49.4%   p 0.001  REGRESSION
search.warm          619.8    979.3  +58.0%   p 0.001  REGRESSION
```

A/A run 2, passed (exit 0). Search drifted −16% to −19% in head's favor,
with p 0.98, which a median rule would also have passed:

```
first_audio.cold    2114.0   1661.9  -21.4%   p 0.649  ok
first_audio.warm    1162.9   1159.6   -0.3%   p 0.649  ok
library.cold        1889.8   1956.3   +3.5%   p 0.351  ok
library.warm        1613.3   1691.3   +4.8%   p 0.551  ok
search.cold          791.9    640.5  -19.1%   p 0.985  ok
search.warm          702.9    588.7  -16.2%   p 0.980  ok
```

The injection was a one-line change to `apiGuards` in
`cmd/aria-server/main.go`, made by the proof script and restored from a
saved copy afterwards. `git diff` was empty after each restore.

`go test ./cmd/perf-harness` covers the decision rules on synthetic
samples:
- unchanged, faster, a 200 ms shift on a tight metric, and just inside 10%;
- a noisy median past 10% by chance (INCONCLUSIVE, p 0.35);
- a noisy metric 600 ms slower (REGRESSION);
- a regression outranking an inconclusive result;
- the per-call rows not gating;
- the jitter widening the budget;
- missing metrics and mismatched inputs.

## Found along the way

- **The Connect device outlives its server.** `App.Shutdown` never stops
  the playback session, and the device id is derived from the device name.
  A fresh server can therefore find its Play delivered to the previous
  server's dead connection: Play returns 200, `is_playing` stays false, and
  nothing sounds. The harness treats this as a delivery failure, not a
  latency. It retries the sample on a fresh server after 15 s, at most
  twice, and lists every retry in the output. The three runs above needed
  4, 7 and 8 retries over 14 samples each, spread across base and head;
  each succeeded on its second attempt. Filed as aria.fm-kb8g.
- **Warm first audio is 1155 ms with almost no spread** (±5 ms across
  dozens of samples). That looks like a fixed wait in the Play path rather
  than network time. Not investigated here.

## What this does not prove

- **Cold first audio didn't register the 200 ms injection** (−7.9%, p 0.35).
  It is dominated by the audio fetch, which varies by several hundred ms. A
  regression there smaller than that variance passes, or comes back
  INCONCLUSIVE when it crosses 10%.
- **One account, one machine, one network.** Spread will differ elsewhere.
- **Linux only.** The capture is PipeWire/PulseAudio.
- **The frontend isn't measured.** Both builds embed the working tree's
  `frontend/dist`; the gate times the API, not paint.
- **Seven samples per side is a starting point.** INCONCLUSIVE is the
  signal to raise `--samples`.
