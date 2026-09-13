# Memory caveat sweep — the wider pass

The delivery audit found five features closed while their implementation notes
still named a test nobody had run. Those notes live in `bd`'s memory store
(`kv.memory.*`) — outside the repo, outside any ticket's lifecycle, and so
outside anything that would make them resurface.

`scripts/memory-caveat-sweep.sh` searches that store and **prints its own
patterns with the results**. The audit's original regex matched six blobs and
was written by someone who already knew what the five looked like; the
`aria-fm-g5sw-*` blob literally contains "OPEN SPIKE" and did not match it. A
search shaped around its expected answer finds its expected answer
(aria.fm-f7n4, w6-proof-enforcement-07).

## The pass, 2026-09-13

Corpus: 66 blobs, ~50,000 characters. Eighteen patterns, deliberately wider
than the audit's and deliberately noisy: `not yet verified`, `not verified`,
`unverified`, `needs testing`, `needs retest`, `retest`, `needs interactive`,
`todo`, `open spike`, `assumed`, `should work`, `if it still`, `untested`,
`could not verify`, `never tested`, `not confirmed`, `needs a real`,
`needs manual`.

**7 of 66 blobs matched. Three carried a live caveat; all three are fixed.**

| blob | what it was carrying | verdict |
|---|---|---|
| `aria-fm-u8g-m4-3-lyrics-timing-highlight` | "NOT YET VERIFIED in browser" + a `wails3 dev` recipe | **stale** — the ticket's close post-dates it and cites verification. Blob rewritten; scope note added to `aria.fm-u8g` |
| `aria-fm-m4-1-lyrics-token-gotcha-2026` | "NOT verified yet — needs wails3 dev retest. If still 401…" | **live** — now on `aria.fm-ota`, reopened and gated |
| `aria-fm-g5sw-spotify-radio-live-verify-2026` | "OPEN SPIKE: find the endpoint that yields the station's actual track URIs" | **answered, and the answer is no** — `aria.fm-wxaa` resolved it: station tracks are not statically enumerable, no GET-only path exists |
| `aria-fm-a8t-*`, `aria-fm-80l-*`, `aria-fm-b1h-*`, `aria-fm-ota-*` | — | pointer text added by the `aria.fm-t0si` rewrites |

## The limitation, stated because the count is misleading

Re-running the sweep after the fixes still reports **7 of 66**. Every match is
now the remediation's own prose — "do not re-add a 'NOT YET VERIFIED' caveat
here", "the caveat that was here is now on…". The sweep cannot tell a blob
that *carries* a caveat from one that *explains that it used to*.

That is not worth fixing with a cleverer regex; it is worth knowing. A future
pass should read the matches rather than count them, which is what the script
says at the bottom of its own output.

## The other finding

`u8g`'s blob listed four checks. Its close reason names one — "Pause/play
stays locked on active line" — and asserts "Verified end-to-end" over the
rest. Unclaimed: the manual-scroll 5-second read window, and unsynced tracks
rendering as a uniform list.

It stays closed: a positive claim that post-dates the note is not contradicted
by the note. But nothing automated covers lyric timing, highlight or
auto-scroll at all — the CSP sweep opens the Lyrics surface and asserts lines
render, which is rendering, not timing. If that regresses, no gate catches it.
