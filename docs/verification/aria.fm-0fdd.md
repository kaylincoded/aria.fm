# aria.fm-0fdd — a playback soak, because a two-minute proof cannot reach a thirty-minute stop

> **The rig now.** `scripts/soak-run.sh`, `soak-observe.mjs`, `soak-analyze.mjs` and `soak-verify.mjs` drove the 0.8.x app through a browser and went with it (aria.fm-i24e.4). The native rebuild records the same evidence from the app's rig log (`$ARIA_RIG_LOG`): `scripts/live-lock.sh -- scripts/live-proof-run.sh soak`, decided by `build/bin/live-proof soak DIR`, with `--dry-run` to rehearse it first (aria.fm-i24e.12). The commands below are this record's history, not instructions.

`docs/verification/backfill-triage.md` routed `aria.fm-2ve` into the
"contract-covered" bucket on the strength of C-1: *"a swallowed PlayerEvent
that silently stops playback after ~30min is the failure a real-session
transport proof exists to catch."* C-1 then produced its artifact
(`aria.fm-e45f`), and that artifact checked itself against the three closes it
was supposed to discharge rather than assuming it had. Two held.
**`aria.fm-2ve` did not**: a transport proof of C-1's shape runs for two
minutes, and this bug's defining property is a stop after about thirty. The
triage line was corrected in place; `aria.fm-0fdd` is the gap it left.

This is the coverage that issue asked for. **It is not a verdict on
`aria.fm-2ve`**, and the last section says exactly why not.

## What was asked for

> Either a soak run with the recording + PCM capture covering >=60 minutes of
> continuous playback and a written verdict on whether the stop reproduces, or
> a `WAIVED:` with a stated reason. Not another claim that some other contract
> covers it.

## The thing this run is most likely to get wrong

A soak fails differently from a transport proof, and worse.

C-1's rig issues a command and asks whether the right thing came back. When
that goes wrong it goes wrong loudly: the wrong track, the wrong position, an
exception. A soak issues nothing. It sits for an hour and reports that
everything stayed fine — and **a run whose checks were never wired up reports
exactly the same thing, in the same words, with the same exit code.** There is
no failing assertion whose absence anyone would notice. Every past failure in
this project's verification work is a version of that:

- `aria.fm-tebo`'s harness printed `playing=true` for all 152 seconds of a
  blackout in which no frame arrived. It was echoing the last thing it had
  heard, which is what the now-playing bar was doing, and what the run existed
  to catch. `scripts/outage-view.mjs` exists because of it.
- `aria.fm-e45f`'s run 1 recorded 95 seconds of **microphone** believing it was
  recording the player, and produced a completely plausible waveform.
  `scripts/audio-probe-selftest.sh` exists because of it.
- `aria.fm-e45f`'s run 1 also recorded a seek that never moved, and *every
  channel agreed the app had done what it was told*, because it had.

So the design of this run is falsifiability first, and the evidence that it is
falsifiable is presented before the result it produced.

## How the rig was made to fail before it was allowed to pass

### 1. The verdict is a pure function, and every check has a red test

All of the judging lives in `scripts/soak-analyze.mjs`: no I/O, no clock, no
browser. `scripts/soak-analyze.test.mjs` builds a synthetic 65-minute soak in
which everything is fine, asserts it comes out clean, and then breaks it one
way at a time. **Twenty-five cases. Every check has at least one.**

| the break | what must go red |
|---|---|
| the recorder dies at minute three | `I0-audio` fails, and `C2` returns **inconclusive** — not pass, not fail |
| a five-minute hole mid-record | the hole is reported as UNKNOWN, not as silence |
| no heartbeats at all | `I1-socket` says the frame capture was never wired up |
| no DOM samples | `I2-dom` fails |
| 59 minutes instead of 60 | `C1-duration` fails |
| an hour of wall clock, 40 minutes of it paused | `C1` fails; asserted time is under 30 min |
| **the app goes silent at minute 40 while still claiming to play** | `C2` fails, and `C5-end-state` catches it independently |
| a 500 ms gap between tracks | `C2` **passes** — a threshold that fires on track boundaries is a threshold nobody reads |
| a 4-second dropout mid-track | `C2` fails |
| `progress_ms` frozen for 60 s with `is_playing` true | `C3-progress` fails |
| `playback:state` absent for 2 minutes | `C3b` fails |
| the bar frozen on a track the backend left | `C4-ui-truth` fails, problem `title` |
| the bar showing the play glyph while the backend plays | `C4` fails, problem `glyph` |
| **the `tebo` failure exactly** — 152 s with no frame, bar unchanged | the stale span is not counted as playback |
| the run ends paused | `C5-end-state` fails |
| the run's last frame is two minutes old | `C5` refuses to pass on an unvouchable reading |
| **a stop with no stop event on the wire** | `C6` fails with "the swallow, observed" |
| a stop that *did* emit `player:stopped` | `C6` passes |
| playback pausing itself mid-soak | `C2b-unrequested-halt` fails |

The span algebra those checks are built from is tested separately, because an
off-by-one in `subtractSpans` turns a coverage hole into full coverage and
makes every check above pass vacuously.

**Two of those red tests found real defects in the analyser, not in
themselves.** Both are fixed and both are worth naming:

- `C6` originally counted any of the three events `aria.fm-2ve` names as
  evidence that a stop had surfaced. But a soak fires `player:end-of-track` at
  every natural track boundary, so any window wide enough to contain a
  ten-minute outage contains two or three of them — and a **completely
  swallowed** outage scored as the recovery path working. A track ending is
  not a stop being reported. Only `player:stopped` and `player:unavailable`
  are, and only within 10 s of the halt. The test that caught it now places
  its injected stop exactly on a track boundary, so the distractor is present
  by construction.
- `trackTimeline` was computed over every frame and *then* filtered to the
  soak body, which silently dropped whichever track was already playing when
  the body opened. A run that played two tracks reported one.

### 2. The live tripwire's arithmetic is tested against known signals

`scripts/audio-probe-selftest.sh` proves the *route* — that the bytes reaching
the recorder came from the application's stream and not from a microphone. It
says nothing about what is computed from them, and the soak's central claim is
one number computed from them. `scripts/soak-rms.test.mjs` fixes that against
closed-form answers: a full-scale sine must read -3.01 dBFS, half scale must be
6.02 dB below it, digital silence must come back as `null` and not as a small
number, and window timestamps must come from the sample count rather than from
when the pipe happened to be read.

### 3. The whole rig was rehearsed end to end, twice each way, with no lock held

`scripts/soak-rehearse.sh` runs the *real* `soak-run.sh`, `soak-observe.mjs`
and `soak-verify.mjs` against a stub server and a tone generator — no Spotify
account, no aria.fm, no live lock. The stub is playing the role the 440 Hz tone
plays in `audio-probe-selftest.sh`: a known signal, so a wrong answer is
recognisable as wrong. No result below is computed from it.

- **Green** (5 min, then 2 min): a clean run comes out `PASS`; the two
  recorders agree on 1659/1659 aligned windows; both negative controls pass.
- **Red** (5 min, then 3 min): the tone is stopped mid-body while the stub keeps
  reporting `is_playing` with an advancing `progress_ms` — `aria.fm-2ve`'s exact
  shape, swallowed event and all. The harness caught it **live at +3.6 s**,
  took a screenshot of the moment (`00140s-incident-1.png`), logged it to
  `incidents.jsonl`, saw it clear when audio returned 43.7 s later, and
  `soak-verify.mjs` exited 1 with *"1 of 1 incident(s) reached the frontend as
  NO stop event at all — the swallow, observed"*.

The rehearsal script asserts both directions itself: green must not fail, red
must not pass. **A soak harness that has never produced a FAIL is a harness
whose clean result means nothing.**

### 4. One hour-destroying bug, found in a five-minute rehearsal

The first red rehearsal died the instant the observer finished:

```
scripts/soak-run.sh: line 213: syntax error near unexpected token `('
```

`bash -n` passed on the file. The script was not malformed — it had been
**edited while it was running**, and bash reads a script incrementally by byte
offset, so the next read landed mid-line. Everything up to that point had
succeeded; the post-run steps — stopping the recorders, resolving the sink,
reducing the wav to `rms.txt` — simply never ran, and the artifact came out
with its authoritative audio channel missing and no indication anything had
gone wrong beyond one line of stderr.

In a five-minute rehearsal that is an annoyance. In a sixty-minute run under a
lock three agents queue on it costs the hour twice. `soak-run.sh` now copies
itself to a temporary file and `exec`s the copy before doing anything else.
This is exactly the class of failure the rehearsal existed to find.

## What the run does

One command, one lock window:

```
scripts/live-lock.sh --timeout 5400 -- scripts/soak-run.sh <outdir> 62
node scripts/soak-verify.mjs <outdir>
```

Phases: `boot` → `seed` → `control-open` → **`soak` (62 minutes, no commands
issued)** → `control-close` → `done`. Only the `soak` phase is asserted on.

### Four channels

1. **The websocket frame log.** Every frame the frontend received, captured by
   patching `WebSocket` before the app loads. Generated *by* the system under
   test; it says what the backend believes.
2. **The now-playing bar**, sampled from the DOM at 2 Hz, plus a still every
   30 seconds with an on-screen clock overlay carrying the same epoch
   milliseconds everything else is stamped with. It says what the user is
   shown, and on its own it cannot tell a correct UI from a stale one.
3. **The PCM leaving aria-server**, captured by PipeWire through a null sink
   the run creates for itself, with aria-server's stream moved onto it — *not*
   `pw-record --target=<node>`, which falls back to the default source without
   saying so. Not generated by the system under test at all.
4. **`app.log`**, which carries `librespot event: <name>` for every FFI event
   the Go side receives (`app/app.go` `handleLibrespotEvent`) before it emits
   it. This is what localises a swallow: present here but not on the wire means
   it was lost above the FFI boundary; absent from both, while playback
   demonstrably stopped, means it never crossed it.

### Why there are two recorders on one monitor

`audio.wav` is written by one `parec` and reduced afterwards by the same
`ffmpeg` pipeline the C-1 artifact used. That is the authoritative channel and
the file anyone can re-reduce. A second `parec` streams raw PCM into
`scripts/soak-rms.mjs`, which prints a dBFS figure per 100 ms window as it
goes. The live one exists because a tripwire that only fires after the run is
not a tripwire — the screenshot and the log tail that make an incident
diagnosable have to be taken while it is happening. They are built differently
and `soak-verify.mjs` cross-checks them, because an instrument that agrees with
a *differently built* instrument is much harder to be wrong about than one that
agrees with itself.

### Why the negative control runs at both ends

`SetVolume(0)` drives `applyGain` to zero inside `internal/audio`: the decoder
still runs, librespot still streams, the session stays up, `playback:state`
still says `is_playing`, the bar still shows the pause glyph. Channels 1 and 2
pass a silent pipeline; channel 3 must not. It is the app silencing itself
through a code path it ships, not the harness muting something downstream.

The control at the **start** proves the audio channel is measuring this app
before the body begins. The control at the **end** is the load-bearing one: it
is the only thing that separates *"the audio channel heard sixty minutes of
music"* from *"the audio channel died at minute three and nothing noticed"*.
An hour of quiet evidence is worth nothing without it.

### Why a dead recorder is not a quiet app

Audio coverage is computed before anything is said about silence. Spans where
the recorder was not producing windows are **UNKNOWN**, and a check that needs
them returns `inconclusive` — never `pass`, and never `fail` either. A dead
recorder and a silent app produce byte-identical evidence: no loud samples.

### Why the body issues no commands

The bug is about playback left alone. Poking the transport every few minutes
would keep waking paths the bug may depend on being idle, and would make "it
stopped" ambiguous between the app and the harness. Between the two controls
this process only reads.

### Why stills and not a video

C-1's artifact is a screen recording, which is right for two minutes. An hour
of 1280×800 video is a large file that Playwright assembles at context
close — the one moment where losing it costs the whole run, and the moment
`aria.fm-tebo`'s run 2 already lost eight minutes of lock to. Stills every 30
seconds, plus one at every incident and every phase edge, are reviewable,
cheap, and on disk the instant they are taken. The clock overlay is kept, so
any still still names its own row in the log.

## What happened

```
scripts/live-lock.sh --timeout 5400 -- scripts/soak-run.sh <outdir> 62
```

One run, one lock window, 2026-09-19 09:40:51Z – 10:43:40Z (62.8 min wall).
The asserted body is **62.0 minutes**, 09:41:21Z – 10:43:23Z. Commit `39592d7`,
binary `build/bin/aria-server` built from this worktree.

**The session was real.** `Liked Songs · 791 tracks` on screen, real Spotify
URIs, `connect:playing {"format":"s16le_44k1_stereo"}`, librespot's own
`active device is <>` and one `Authenticated as` in `app.log`. Twenty tracks
played end to end. **One unbroken session**: exactly one `connect:connected`,
zero `connect:session-disconnected`, zero `connect:error`, zero reconnect
attempts, no `freezePlayback`. No fixture, no mock, no stub in the path.

| | |
|---|---|
| asserted playback under all three channels | **62.02 min** (required 60) |
| tracks played | 20 |
| websocket frames captured | 3,915 |
| DOM samples | 7,537 |
| 100 ms RMS windows, from `audio.wav` | 37,691 |
| 100 ms RMS windows, live, from the second recorder | 37,708 |
| stills | 131 |
| PCM recorded | 691 MB, 3769.0 s |

### The checks

| check | | |
|---|---|---|
| `I0-audio` | PASS | 37,691 windows covering 3721.5 s of 3721.5 s — no holes |
| `I1-socket` | PASS | heartbeats throughout, no gap over 10 s |
| `I2-dom` | PASS | 7,537 samples, no gap over 10 s |
| `C1-duration` | PASS | 62.02 min in which a *fresh* `playback:state` said `is_playing` **and** the recorder was live |
| `C2-silent-while-playing` | PASS | 0 mid-track spans ≥ 3 s below −80 dBFS; 3 further spans of that length sat on track boundaries |
| `C3-progress` | PASS | no `progress_ms` stall ≥ 15 s on one track |
| `C3b-state-liveness` | PASS | no `playback:state` gap over 30 s |
| `C4-ui-truth` | PASS | no bar/backend disagreement outlasting 5 s, over 7,537 samples |
| `C5-end-state` | PASS | see below |
| `C2b-unrequested-halt` | PASS | no `is_playing` true→false in a body that issued no command |
| `C6-recovery` | **NOT EXERCISED** | nothing stopped, so nothing about surfacing or recovery was shown |

### Both negative controls passed, and the closing one is the point

```
open   PASS  muted: 0/59 windows audible   restored: 44/44 audible   09:41:07Z
close  PASS  muted: 0/58 windows audible   restored: 44/44 audible   10:43:23Z
```

At minute 62, after an hour of evidence that the audio channel had been
hearing music, the app was told to silence its own pipeline and the channel
went to digital silence, then came back when it was told to. That is what
entitles the hour in between to mean anything.

### The two recorders agreed on every window

**37,691 of 37,691** aligned 100 ms windows agree on audible-vs-silent and to
within 6 dB — a `parec` reduced afterwards by `ffmpeg` and a separate `parec`
analysed live by hand-written arithmetic, 100.0 %.

### The end state, asserted rather than assumed

`frames/03752s-soak-end.png`, at minute 62: the bar reads *Dior Flow-
Understand — 2RQ, Hailey Knox*, `1:46 / 5:28`, pause glyph, progress advancing.
The final `playback:state` landed **338 ms** before the body closed and said
`is_playing`. All **300 of 300** RMS windows in the last 30 seconds were above
−80 dBFS. Audio was still coming out and the frontend still described it
correctly. That is the claim `aria.fm-0fdd` asked for, and it is three channels
agreeing, not an absence of crashes.

## Did `aria.fm-2ve` reproduce? No.

**It did not.** In 62 minutes of continuous playback:

- **The longest mid-track silence was 0.5 seconds.** Every one of the 17 silent
  spans of ≥ 0.5 s except that one sat on a track boundary.
- Total silence ≥ 0.5 s: **37.2 s, 1.000 % of the run**, essentially all of it
  transitions.
- `player:stopped`: **never fired**, in `app.log` or on the wire.
  `player:unavailable`: **never fired**, in either.
- `player:end-of-track` fired **19 times in `app.log` and 19 times on the
  websocket** against **19 track changes**. Every track that ended announced
  itself, the Go side received every one, and every one reached the frontend.
  Nothing was swallowed in this run.
- Playback never stopped, never paused itself, never stalled, and never
  required recovery.

The one measurement that is genuinely new: **this app's track transitions cost
0.6 s to 5.0 s of digital silence**, median ≈ 2.1 s, in the middle of otherwise
continuous playback. `frames/01039s-incident-1.png` catches the longest of them
on screen — *I'm Here — Freyr*, `2:12 / 2:12`, pause glyph showing, nothing at
all leaving the audio device. That is audible dead air between tracks, and it
is not `aria.fm-2ve`; it is worth its own issue if anybody cares about it.

### One correction to this rig, made after seeing the data, reported in full

The first verdict this run produced was **FAIL**, on `C2` and `C6`, over three
incidents of 3.2 s, 3.8 s and 5.0 s. All three were track transitions.

`C2`'s 3-second tolerance had been set from a comment in this repo's own
harness asserting that a track change "reads as a few hundred milliseconds of
silence". **The measurement falsified that.** The fix is not a bigger
tolerance — that would blind the check to the very stop it exists to catch. It
is that a gap at a track boundary and a gap in the middle of a track are
different phenomena and must be counted separately.

Anchoring that distinction took a second measurement, and it went the opposite
way to the obvious guess. `player:end-of-track` does not fire when the audio
stops; across all 15 measured gaps it fired when the silence **ended**, within
±0.4 s every time, simultaneous with `player:track-changed`, while its offset
from the silence *start* ranged over 0.8–4.8 s. So a transition is a gap that
something **terminated**, and that is exactly the property a swallowed stop
lacks — `aria.fm-2ve` is a track ending and the next one never coming.

Guarded by four new red tests, including the one that matters: **a silence that
begins at a track boundary and never ends still fails**, as does one that
outlives the 10-second grace. And the change was checked against the saved
rehearsal artifacts: the red rehearsal still fails and still names the swallow;
the green one still passes. The split made `C2` more specific, not weaker.

Both verdicts are kept in the artifact — `verify-before-transition-split.txt`
and `verdict-before-transition-split.json` alongside the current ones — because
a change made after seeing which way it moves a result deserves more suspicion
than usual, and hiding the first answer would be the thing to be suspicious of.

## What this does NOT prove, and what closing this issue does not mean

**A clean soak does not close `aria.fm-2ve`, and this record must not be read
as if it does.** `aria.fm-0fdd` asked for coverage, not for a verdict on the
bug, and the distinction is the whole reason this issue exists: the backfill
triage had to be corrected once already for claiming a contract covered
something it had not reached.

- **`aria.fm-2ve` is intermittent.** Its title says *random*. One hour in which
  it did not appear is one sample. It bounds nothing: a failure that happens
  once every few hours has a perfectly ordinary chance of missing a
  62-minute window, and this run cannot distinguish "rare" from "fixed" from
  "absent on this machine today". **It has not been disproven.**
- **The recovery path was never exercised.** `C6` reads NOT EXERCISED, not
  PASS. Nothing stopped, so nothing is known about whether a stop would
  surface or whether anything would recover. The rig is *able* to judge
  this — the red rehearsal proves it — and this run gave it nothing to judge.
- **`player:stopped` and `player:unavailable` were never observed at all**,
  here or in `aria.fm-e45f`. Both remain entirely unexercised in any live run
  on this project. The only one of the three named events with any evidence
  behind it is `player:end-of-track`, which this run showed working 19 times.
- **One host, one account, one region, one library, one hour, one build.**
  librespot-ffi is pinned at v0.1.7 from a separate repo; a different pin is a
  different experiment.
- **This is not the shipped Electron window.** Same bundle, same origin, same
  `/api` and `/ws`, same sidecar, with the shell running and owning it — but
  the driven client is a Chromium page. The preload bridge, `shell-guard`,
  window chrome, media keys and MPRIS are untouched, as in `aria.fm-e45f`.
- **Nothing was commanded during the body**, by design. Transport behaviour
  over a long session — a seek at minute 50, a pause and resume at minute 30 —
  is not covered here and is not covered by C-1 either.
- **Token refresh was not observed to occur.** A 62-minute window may or may
  not have crossed one; nothing in this run pins it.
- The bar's `innerText` carries a stray `Nothing playing` alongside the real
  track for the whole run (see the `C5` detail line). It is not visible in any
  still and is presumably an off-screen element. Noted, not diagnosed.

## The artifact

`~/Projects/qa-workspace/sessions/aria-fm-0fdd-soak-2026-09-19/run1/`, on this
machine. Recordings stay out of git.

| file | sha256 |
|---|---|
| `audio.wav` (691 MB, 3769.0 s, s16le 48 kHz stereo) | `c7613e3d87d730d2071d502c92964182c20ed32c1386c1e149dcd2bbcbbb6555` |
| `rms.txt` (37,691 × 100 ms windows, authoritative) | `a36c887c88200bb7f5347a5f5a73c7383d180eae5913d94648ab65c6ae55e2b8` |
| `rms-live.jsonl` (37,708 windows, the second recorder) | `dfcc6ae552b746170b024b3ee2af84786f303c460062d85a61307eda8d5799f5` |
| `events.jsonl` (frames + DOM samples + ws events) | `7c4d51c66648609e1592281e09cc87149f7c02c869fb6cef88bb94cdcc23715d` |
| `soak-log.jsonl` (the 30-second ticks) | `c40fbf1d50cbe1c8524d61e63d0dcfbd942976ca5d9923f4076a4083bd14bb77` |
| `incidents.jsonl` | `e8d15073fde59a44900899cfde09db191c6e258fc5b4912c7da5b1a03b7ab432` |
| `run.json` (phases, controls, counters) | `50bb49df0ce8e991431386e9fe914ada2a2ea89b8b3c73d3f5d22b750230bf58` |
| `verdict.json` | `c3a52a41c7d62dc7a15a3da2669d9f0b885e7d24b90afa3ce349a12ff7ee106b` |
| `verdict-before-transition-split.json` (the first, FAIL) | `b3ea07160a15f8ffe8c14b9c0397a4bf19b267002da565b9b463621f5172c4fb` |
| `app.log` (aria-server + librespot, same window) | `3760a19c521ac61f18c910cdcbf3dc7680ab28ff5a6a481ff35f5f1b7ee702df` |
| `audio.json` (capture route, `audioStartedAtMs`) | `2a3eca97f94ce4ea16c6501563e8216928056e514443f4bd73150ad9b36ad896` |
| `frames/01039s-incident-1.png` (the 5.0 s transition, on screen) | `76188fcd2855e87a7c2e4dbd9806267635f84624970c5122e2263ac4d449f02a` |
| `frames/03752s-soak-end.png` (minute 62, still playing) | `3c133fb1947579ae6c8529c21cc49933dc53fcef8e99c857dc0266b82d5da4fd` |
| 131 stills in `frames/` | 15 MB |

To review them together: pick any still, read `epoch_ms` off the overlay, and
grep that number in `events.jsonl`. The audio timeline is `audioStartedAtMs`
(1789810849254) plus `pts_time` from `rms.txt`; the body opened 32.3 s after the
capture did.

## If someone runs this again

- Take the lock **once**. `scripts/live-lock.sh --timeout 5400 -- scripts/soak-run.sh <out> 62`.
- Rehearse first, both ways, with no lock held:
  `scripts/soak-rehearse.sh <out> --mode green --minutes 2` and
  `--mode red --minutes 3 --fault-at 150 --fault-for 45`. It takes about nine
  minutes and it is the difference between spending the hour and spending it
  twice.
- **Do not edit any script while a run is in progress.** `soak-run.sh` now
  snapshots itself, but the habit is cheaper than the guard.
- `~700 MB` per hour of capture.
- Several runs would say more than one long one. The thing that would actually
  settle `aria.fm-2ve` is repetition, and this rig is now the cheap part.
