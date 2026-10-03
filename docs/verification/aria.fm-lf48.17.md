# aria.fm-lf48.17 — the perf gate measures aria.fm's own time

## Why

M2a's gate failed warm search twice, at +14.1% (p 0.013) and +11.6%
(p 0.004), on a phase that touched nothing on the search path. Splitting
each call into Spotify's time and the rest showed aria.fm's share flat:
11.2 ms against 11.5 ms over 60 calls each (`aria.fm-lf48.3.1.md`).

The gate was timing round trips that are about 98% the service's. It was
also testing six metrics at p < 0.05 each, with no correction for doing so.

## What was claimed

- **`internal/upstream` tracks upstream busy time.** It is the time at least
  one Web API request is in flight: a union of intervals, so concurrent
  pages count once, from send until the body is read to the end or closed.
  The Web API client's transport is tracked.
- **`ARIA_TIMING=1` makes the server log one line per `/api` call**, with
  the call's server-side wall time and the upstream busy time inside it.
  It is off by default.
- **The harness gates on aria.fm's own time** (wall minus upstream) for:
  - cold and warm search;
  - the four library calls made one at a time, since calls running
    together share busy time.

  First audio, cold and warm, gates end to end: librespot's traffic isn't
  the Web API's. Everything else, including every end-to-end time, is a
  diagnostic.
- **The budget is still the listener's: 10% of the base's end-to-end median**
  for that operation. A metric regresses only when it grows past budget and
  a one-sided Mann-Whitney test confirms it, after Holm's correction across
  the five gated metrics at a family-wise 0.05. Past budget but not
  confirmed means INCONCLUSIVE.
- **The plan's D12 and gate (5) describe this.**

Both builds in a `--base` comparison need the timing lines. Any base from
this commit on has them.

## Failing first, by assertion

`go test ./cmd/perf-harness` covers the decision rules. Two mutations:

- **Holm replaced by a flat 0.05:** a fixture at p 0.011 became REGRESSION
  (`p 0.011 is significant alone but not across five`).
- **Local time budgeted against itself instead of the end-to-end:** a +5 ms
  local change on a 600 ms call failed the gate (`status = 1, want 0`), and
  so did a diagnostic-only slowdown.

`internal/upstream` is tested with a fake clock: the union of overlapping
requests, idle gaps not counted, an open interval counted, and EOF then
Close not ending a request twice.

## On real runs

All runs used `--base HEAD` on `251c40a`, 7 samples per side, on the
signed-in account.

**A/A #1: passed.**

```
first_audio.cold     2364.3  1980.2  -16.2%  p 0.937  ok
first_audio.warm     1171.2  1160.5   -0.9%  p 0.814  ok
library.local           4.9     4.7   -4.7%  p 0.814  ok
search.cold.local       0.7     0.6   -9.2%  p 0.847  ok
search.warm.local       0.6     0.6   -5.9%  p 0.875  ok
```

**A/B with 200 ms injected inside the timing window, after the timing
middleware: failed.** Placement matters here. A sleep placed among the API
guards, as in lf48.13, would sit outside the measured window. That is
correctly not counted as aria.fm's handler time, but it proves nothing.

```
first_audio.cold     2061.1  2496.1  +21.1%  p 0.080  INCONCLUSIVE
first_audio.warm     1160.6  1371.9  +18.2%  p 0.001  REGRESSION
library.local           5.0   750.1          p 0.001  REGRESSION
search.cold.local       0.7   201.1          p 0.001  REGRESSION
search.warm.local       0.6   199.9          p 0.001  REGRESSION
```

**A/A #2: passed.** `library.local` moved 3.1 → 4.9 ms (p 0.037), against
a 303 ms budget. That is the point of budgeting against the end-to-end time:
a 2 ms change in the part aria.fm controls is not a 10% regression in what
the listener waits for.

```
first_audio.cold     2226.0  2064.5   -7.3%  p 0.551  ok
first_audio.warm     1187.2  1165.9   -1.8%  p 0.952  ok
library.local           3.1     4.9  +55.7%  p 0.037  ok
search.cold.local       0.6     0.6   -2.6%  p 0.649  ok
search.warm.local       0.6     0.6   +3.3%  p 0.222  ok
```

`git diff` was empty after the injection was restored.

## What this does not prove

- **aria.fm's own time on a search is about 0.6 ms server-side.** The
  ~11 ms in the M2a decomposition was mostly the loopback HTTP round trip and
  client parsing, which aren't aria.fm's handler time. The gate leaves them
  out; a regression there would show in the end-to-end diagnostics.
- **Background requests overlap some calls.** The playback poll and the
  reachability probe can be in flight during a call, which makes its local
  time read low. That affects both sides alike and can only hide time, never
  add it.
- **Upstream calls that bypass the Web API client aren't tracked.** Today
  that is librespot, which gates end to end through first audio. When roles
  move into providers (M4 and on), the host's `Services.HTTP` must be
  tracked too, or local time will start to include their network time.
