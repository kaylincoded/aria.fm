// soak-analyze.test.mjs — the red proofs for the soak verdict (aria.fm-0fdd).
//
// A soak is the run most exposed to the defect this whole audit was about: it
// sits for an hour and prints "no problem", and a run whose checks were never
// wired up prints exactly the same thing. There is no loud failure to notice
// its absence. So every check in soak-analyze.mjs gets a test that BREAKS the
// synthetic run in the specific way that check exists to catch, and asserts
// the check goes red. A check with no red test here is a check nobody has
// seen fail.
//
// The green baseline is deliberately a full-size run — 65 minutes of frames,
// samples and 100 ms RMS windows — because several of the checks are about
// duration and coverage and would be vacuous on a toy.
import { test } from "node:test";
import assert from "node:assert/strict";

import {
  analyze, audioCoverage, backendPlayingSpans, intersectSpans, mergeSpans,
  progressStalls, silentSpans, spanMs, subtractSpans, uiMismatches, unrequestedHalts,
  SILENT_DB, STATUSES, TRANSITION_GRACE_MS,
} from "./soak-analyze.mjs";

const T0 = 1789800000000;
const MIN = 60000;

// ---------------------------------------------------------------------------
// A synthetic 65-minute soak in which everything is fine. Every red test below
// is this, with one thing broken.
// ---------------------------------------------------------------------------
const TRACKS = ["Cutting Thru The Country", "Cheerleader", "Coyote", "Kiss Me Hard", "Wild Front"];
const TRACK_MS = 3.5 * MIN;

function goodRun({ minutes = 65 } = {}) {
  const startedAt = T0;
  const endedAt = T0 + minutes * MIN;
  const frames = [];
  const samples = [];
  const rms = [];

  const trackAt = (t) => TRACKS[Math.floor((t - T0) / TRACK_MS) % TRACKS.length];
  const progressAt = (t) => (t - T0) % TRACK_MS;

  for (let t = startedAt; t <= endedAt; t += 1000) frames.push({ t, event: "aria:heartbeat", data: Math.floor(t / 1000) });
  for (let t = startedAt; t <= endedAt; t += 2000) {
    const name = trackAt(t);
    frames.push({ t, event: "playback:state", data: { is_playing: true, progress_ms: progressAt(t), item: { name, uri: `spotify:track:${name.replace(/\W/g, "")}` } } });
  }
  // One player:end-of-track at each natural boundary, which is what a
  // non-swallowing build would do.
  for (let t = startedAt + TRACK_MS; t < endedAt; t += TRACK_MS) frames.push({ t: Math.round(t), event: "player:end-of-track", data: "{}" });

  for (let t = startedAt; t <= endedAt; t += 500) {
    samples.push({ t, barText: `${trackAt(t)} | Medium Build | 1:12 / 3:30`, playLabel: "Pause", seekValue: progressAt(t), volume: 100 });
  }
  for (let t = startedAt; t <= endedAt; t += 100) rms.push({ t, db: -26 + Math.sin(t / 5000) * 3 });

  return { startedAt, endedAt, frames, samples, rms, phases: [{ name: "soak", from: startedAt, to: endedAt }], requiredMinutes: 60 };
}

const statusOf = (r, id) => r.checks.find((c) => c.id === id)?.status;
const detailOf = (r, id) => r.checks.find((c) => c.id === id)?.detail;

// ---------------------------------------------------------------------------
// GREEN. If this does not pass, every red test below is meaningless: they
// would all be failing for the baseline's reasons rather than their own.
// ---------------------------------------------------------------------------
test("green: a clean 65-minute soak passes every check except the one nothing exercised", () => {
  const r = analyze(goodRun());
  const unexpected = r.checks.filter((c) => c.status !== STATUSES.PASS && c.id !== "C6-recovery");
  assert.deepEqual(unexpected.map((c) => `${c.id}: ${c.detail}`), [], "a clean run must be clean");
  assert.equal(r.verdict, STATUSES.PASS);
  assert.ok(r.assertedMinutes >= 60, `asserted ${r.assertedMinutes} min`);
  // And the one that must NOT read as a pass: nothing went wrong, so nothing
  // about recovery was shown. A soak that runs clean does not prove recovery.
  assert.equal(statusOf(r, "C6-recovery"), STATUSES.NOT_EXERCISED);
});

// ---------------------------------------------------------------------------
// RED, one per check.
// ---------------------------------------------------------------------------

test("red I0: a recorder that dies at minute three cannot read as a quiet app", () => {
  const b = goodRun();
  b.rms = b.rms.filter((r) => r.t < T0 + 3 * MIN);
  const r = analyze(b);
  assert.equal(statusOf(r, "I0-audio"), STATUSES.FAIL);
  // And the consequence that matters: the silence check must NOT claim a pass
  // off an instrument that was not running, and must not claim a fail either.
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.INCONCLUSIVE);
  assert.equal(r.verdict, STATUSES.FAIL);
});

test("red I0: a mid-run hole in the PCM record is UNKNOWN, not silence", () => {
  const b = goodRun();
  b.rms = b.rms.filter((r) => !(r.t > T0 + 20 * MIN && r.t < T0 + 25 * MIN));
  const r = analyze(b);
  assert.equal(statusOf(r, "I0-audio"), STATUSES.FAIL);
  assert.match(detailOf(r, "I0-audio"), /UNKNOWN, not silent/);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.INCONCLUSIVE);
});

test("red I1: no heartbeats at all means the frame capture was never wired up", () => {
  const b = goodRun();
  b.frames = b.frames.filter((f) => f.event !== "aria:heartbeat");
  const r = analyze(b);
  assert.equal(statusOf(r, "I1-socket"), STATUSES.FAIL);
  assert.match(detailOf(r, "I1-socket"), /not wired up/);
});

test("red I1: a socket that drops mid-run is a gap, not a quiet hour", () => {
  const b = goodRun();
  b.frames = b.frames.filter((f) => !(f.event === "aria:heartbeat" && f.t > T0 + 30 * MIN && f.t < T0 + 31 * MIN));
  assert.equal(statusOf(analyze(b), "I1-socket"), STATUSES.FAIL);
});

test("red I2: no DOM samples means channel 2 did not run", () => {
  const b = goodRun();
  b.samples = [];
  const r = analyze(b);
  assert.equal(statusOf(r, "I2-dom"), STATUSES.FAIL);
  assert.equal(r.verdict, STATUSES.FAIL);
});

test("red C1: fifty-nine minutes does not satisfy a sixty-minute requirement", () => {
  const r = analyze(goodRun({ minutes: 59 }));
  assert.equal(statusOf(r, "C1-duration"), STATUSES.FAIL);
  assert.ok(r.assertedMinutes < 60);
});

test("red C1: an hour of wall clock with the backend paused half of it is not an hour of playback", () => {
  const b = goodRun();
  // Backend says paused for the middle 40 minutes. Wall clock unchanged.
  b.frames = b.frames.map((f) =>
    f.event === "playback:state" && f.t > T0 + 10 * MIN && f.t < T0 + 50 * MIN
      ? { ...f, data: { ...f.data, is_playing: false } } : f);
  const r = analyze(b);
  assert.equal(statusOf(r, "C1-duration"), STATUSES.FAIL);
  assert.ok(r.assertedMinutes < 30, `asserted ${r.assertedMinutes}`);
});

test("red C2: THE BUG — the app goes silent at minute forty while still claiming to play", () => {
  const b = goodRun();
  const from = T0 + 40 * MIN;
  b.rms = b.rms.map((r) => (r.t >= from ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.FAIL);
  const inc = r.checks.find((c) => c.id === "C2-silent-while-playing").incidents;
  assert.equal(inc.length, 1);
  assert.ok(inc[0].to - inc[0].from > 20 * MIN, "the incident should run to the end of the soak");
  assert.equal(r.verdict, STATUSES.FAIL);
  // And the end-state assertion has to catch it independently — the soak must
  // not be able to end silent and still report a good ending.
  assert.equal(statusOf(r, "C5-end-state"), STATUSES.FAIL);
});

test("red C2: a three-second dropout counts; a half-second track gap does not", () => {
  const short = goodRun();
  const gapAt = T0 + 30 * MIN;
  short.rms = short.rms.map((r) => (r.t >= gapAt && r.t < gapAt + 500 ? { ...r, db: -Infinity } : r));
  assert.equal(statusOf(analyze(short), "C2-silent-while-playing"), STATUSES.PASS,
    "a 500ms fade between tracks is not an incident");

  const real = goodRun();
  real.rms = real.rms.map((r) => (r.t >= gapAt && r.t < gapAt + 4000 ? { ...r, db: -Infinity } : r));
  assert.equal(statusOf(analyze(real), "C2-silent-while-playing"), STATUSES.FAIL,
    "four seconds of digital silence mid-track is");
});

// ---------------------------------------------------------------------------
// The track-transition split, added AFTER the 62-minute soak of 2026-09-19
// measured what a transition on this app actually costs: 0.6s to 5.0s of
// digital silence across nineteen of them, against a threshold whose comment
// had asserted "a few hundred milliseconds". Three transitions therefore
// tripped a check meant for a thirty-minute stop.
//
// A change made after seeing which way it moves a verdict deserves more
// suspicion than usual, so the tests below spend most of their effort on the
// case where the change could do damage: a stop that BEGINS at a track
// boundary and never ends is the canonical shape of aria.fm-2ve ("the track
// ended and the next one never came"), and it must still fail.
// ---------------------------------------------------------------------------

test("transition split: a five-second gap ENDED by player:end-of-track is a transition, not a stop", () => {
  const b = goodRun();
  const eot = T0 + 11 * TRACK_MS; // a boundary the fixture already emits
  // The event lands at the END of the gap, which is where the real thing
  // lands: measured within +/-0.4s of the silence ending, fifteen times.
  b.rms = b.rms.map((r) => (r.t > eot - 5000 && r.t <= eot ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.PASS);
  const c = r.checks.find((x) => x.id === "C2-silent-while-playing");
  assert.equal(c.transitions.length, 1);
  assert.equal(c.incidents.length, 0);
  assert.match(c.detail, /sat on a track boundary/);
});

test("transition split: an identical gap with NOTHING at its end still fails", () => {
  // The control for the test above. If this passed too, the split would have
  // turned C2 off rather than made it more specific.
  const b = goodRun();
  const mid = T0 + 11 * TRACK_MS + 60000; // a minute into the next track
  b.rms = b.rms.map((r) => (r.t >= mid && r.t < mid + 5000 ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.FAIL);
  assert.equal(r.checks.find((x) => x.id === "C2-silent-while-playing").transitions.length, 0);
});

test("transition split: a stop that begins at a track boundary and never ends is NOT excused", () => {
  // aria.fm-2ve in its own words: the track ended and the next one never
  // came. Nothing terminates this gap, and it outlasts the grace twice over.
  const b = goodRun();
  const eot = T0 + 11 * TRACK_MS;
  b.rms = b.rms.map((r) => (r.t >= eot - 300 ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.FAIL);
  assert.equal(r.checks.find((x) => x.id === "C2-silent-while-playing").transitions.length, 0,
    "a gap longer than the grace is never a transition, wherever it started");
  assert.equal(statusOf(r, "C6-recovery"), STATUSES.FAIL);
  assert.equal(statusOf(r, "C5-end-state"), STATUSES.FAIL);
});

test("transition split: the grace bound is a duration, not just a position", () => {
  const b = goodRun();
  const eot = T0 + 11 * TRACK_MS;
  const justOver = TRANSITION_GRACE_MS + 1000;
  b.rms = b.rms.map((r) => (r.t > eot - justOver && r.t <= eot ? { ...r, db: -Infinity } : r));
  assert.equal(statusOf(analyze(b), "C2-silent-while-playing"), STATUSES.FAIL);
});

test("red C3: a frozen progress counter with is_playing true is a stall", () => {
  const b = goodRun();
  const from = T0 + 20 * MIN;
  b.frames = b.frames.map((f) =>
    f.event === "playback:state" && f.t >= from && f.t < from + 60000
      ? { ...f, data: { ...f.data, progress_ms: 12345, item: { name: "Coyote", uri: "spotify:track:Coyote" } } } : f);
  const r = analyze(b);
  assert.equal(statusOf(r, "C3-progress"), STATUSES.FAIL);
});

test("red C3b: a backend that stops describing itself is a gap, not a pass", () => {
  const b = goodRun();
  b.frames = b.frames.filter((f) => !(f.event === "playback:state" && f.t > T0 + 15 * MIN && f.t < T0 + 17 * MIN));
  assert.equal(statusOf(analyze(b), "C3b-state-liveness"), STATUSES.FAIL);
});

test("red C4: a bar frozen on a track the backend has moved off is caught", () => {
  const b = goodRun();
  const from = T0 + 25 * MIN;
  b.samples = b.samples.map((s) => (s.t >= from && s.t < from + 60000
    ? { ...s, barText: "Some Other Song | Nobody | 0:03 / 3:30" } : s));
  const r = analyze(b);
  assert.equal(statusOf(r, "C4-ui-truth"), STATUSES.FAIL);
  assert.ok(r.checks.find((c) => c.id === "C4-ui-truth").mismatches[0].problems.includes("title"));
});

test("red C4: a bar showing the play glyph while the backend plays is caught", () => {
  const b = goodRun();
  const from = T0 + 25 * MIN;
  b.samples = b.samples.map((s) => (s.t >= from && s.t < from + 60000 ? { ...s, playLabel: "Resume" } : s));
  const r = analyze(b);
  assert.equal(statusOf(r, "C4-ui-truth"), STATUSES.FAIL);
  assert.ok(r.checks.find((c) => c.id === "C4-ui-truth").mismatches[0].problems.includes("glyph"));
});

test("red C4: the tebo failure itself — a bar that echoes a backend which went quiet is NOT scored as agreement", () => {
  // aria.fm-tebo: the harness printed playing=true for 152s in which no frame
  // arrived. Here the backend goes quiet and the bar keeps showing the last
  // track. The UI check must not award a pass by comparing the bar to a stale
  // frame; the liveness check is what must catch this.
  const b = goodRun();
  const from = T0 + 35 * MIN;
  b.frames = b.frames.filter((f) => !(f.event === "playback:state" && f.t > from && f.t < from + 152000));
  const r = analyze(b);
  assert.equal(statusOf(r, "C3b-state-liveness"), STATUSES.FAIL);
  // The substance: the 152 seconds nobody vouched for are NOT in the asserted
  // total. They are not scored as playback merely because a frame before them
  // and a frame after them both said playing. (They do not drag a 65-minute
  // run under the 60-minute bar, which is why this is asserted on the total
  // rather than on C1's verdict — the earlier draft of this test asserted the
  // latter and passed for the wrong reason.)
  const clean = analyze(goodRun()).assertedMinutes;
  assert.ok(clean - r.assertedMinutes > 2.3,
    `stale span still counted: clean ${clean} min vs ${r.assertedMinutes} min`);
});

test("red C5: a run that ends paused has not shown that audio was still being emitted", () => {
  const b = goodRun();
  const from = b.endedAt - 20000;
  b.frames = b.frames.map((f) => (f.event === "playback:state" && f.t >= from ? { ...f, data: { ...f.data, is_playing: false } } : f));
  b.samples = b.samples.map((s) => (s.t >= from ? { ...s, playLabel: "Resume" } : s));
  b.rms = b.rms.map((r) => (r.t >= from ? { ...r, db: -Infinity } : r));
  assert.equal(statusOf(analyze(b), "C5-end-state"), STATUSES.FAIL);
});

test("red C5: a run whose last frame is two minutes old ends on an unvouchable reading", () => {
  const b = goodRun();
  b.frames = b.frames.filter((f) => !(f.event === "playback:state" && f.t > b.endedAt - 120000));
  const r = analyze(b);
  assert.notEqual(statusOf(r, "C5-end-state"), STATUSES.PASS);
  assert.match(detailOf(r, "C5-end-state"), /STALE or absent/);
});

test("red C6: an incident with no STOP event on the wire IS the swallow, and end-of-track does not rescue it", () => {
  // This is the case the first draft of soak-analyze.mjs got wrong. The
  // synthetic run fires player:end-of-track at every natural boundary, so a
  // ten-minute outage window contains two or three of them. Counting any of
  // the three named events as "the stop surfaced" scored a completely silent
  // swallow as the recovery path working.
  const b = goodRun();
  // The stop lands exactly on a track boundary, so a player:end-of-track sits
  // right at its start. That is both the realistic shape (the track ended and
  // the next one never came) and the hardest case for the check.
  const from = T0 + 11 * TRACK_MS, to = from + 10 * MIN;
  b.rms = b.rms.map((r) => (r.t >= from && r.t < to ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  const d = r.checks.find((c) => c.id === "C6-recovery").details[0];
  assert.ok(d.endOfTrackNearby > 0, "the fixture must contain the distractor for this test to mean anything");
  assert.equal(d.surfacedEvents.length, 0);
  assert.equal(statusOf(r, "C6-recovery"), STATUSES.FAIL);
  assert.match(detailOf(r, "C6-recovery"), /NO stop event at all — the swallow, observed/);
});

test("red C2b: playback pausing itself mid-soak is an unrequested halt", () => {
  // The OTHER shape of aria.fm-2ve: the FFI event does arrive, freezePlayback
  // runs, and the backend honestly reports is_playing=false. C2 cannot see
  // this at all — the backend is no longer claiming to play — so a check that
  // only looked for "silent while claiming to play" would call this clean.
  const b = goodRun();
  const from = T0 + 45 * MIN;
  b.frames = b.frames.map((f) => (f.event === "playback:state" && f.t >= from
    ? { ...f, data: { ...f.data, is_playing: false } } : f));
  b.samples = b.samples.map((s) => (s.t >= from ? { ...s, playLabel: "Resume" } : s));
  b.rms = b.rms.map((r) => (r.t >= from ? { ...r, db: -Infinity } : r));
  const r = analyze(b);
  assert.equal(statusOf(r, "C2-silent-while-playing"), STATUSES.PASS, "C2 is blind to this by construction");
  assert.equal(statusOf(r, "C2b-unrequested-halt"), STATUSES.FAIL);
  assert.equal(statusOf(r, "C6-recovery"), STATUSES.FAIL, "and it surfaced no stop event either");
  assert.equal(r.verdict, STATUSES.FAIL);
});

test("unrequestedHalts sees a blanked snapshot as well as a pause", () => {
  const body = { from: 0, to: 10000 };
  const f = (t, data) => ({ t, event: "playback:state", data });
  const halts = unrequestedHalts([
    f(0, { is_playing: true, item: { name: "A" }, progress_ms: 1 }),
    f(1000, { is_playing: true, item: { name: "A" }, progress_ms: 1000 }),
    f(2000, {}),
  ], body);
  assert.equal(halts.length, 1);
  assert.equal(halts[0].kind, "blanked");
});

test("green C6: an incident that DID surface as player:stopped reads as the recovery path working", () => {
  const b = goodRun();
  const from = T0 + 40 * MIN, to = from + 20000;
  b.rms = b.rms.map((r) => (r.t >= from && r.t < to ? { ...r, db: -Infinity } : r));
  b.frames.push({ t: from + 100, event: "player:stopped", data: "{}" });
  const r = analyze(b);
  assert.equal(statusOf(r, "C6-recovery"), STATUSES.PASS);
  const d = r.checks.find((c) => c.id === "C6-recovery").details[0];
  assert.equal(d.surfacedEvents[0].event, "player:stopped");
  assert.equal(d.audioReturnedWithin60s, true);
});

// ---------------------------------------------------------------------------
// The span algebra the checks are built out of. Cheap to get subtly wrong and
// invisible when it is: an off-by-one in subtractSpans turns a coverage hole
// into full coverage, which is the failure that would make everything above
// pass vacuously.
// ---------------------------------------------------------------------------
test("span algebra", () => {
  assert.deepEqual(mergeSpans([{ from: 0, to: 10 }, { from: 5, to: 20 }, { from: 40, to: 50 }]),
    [{ from: 0, to: 20 }, { from: 40, to: 50 }]);
  assert.deepEqual(mergeSpans([{ from: 5, to: 5 }]), []);
  assert.deepEqual(intersectSpans([{ from: 0, to: 100 }], [{ from: 50, to: 150 }]), [{ from: 50, to: 100 }]);
  assert.deepEqual(subtractSpans([{ from: 0, to: 100 }], [{ from: 40, to: 60 }]),
    [{ from: 0, to: 40 }, { from: 60, to: 100 }]);
  assert.equal(spanMs([{ from: 0, to: 100 }, { from: 90, to: 200 }]), 200);
});

test("silentSpans treats -Infinity and a below-threshold float alike, and NaN as not-audible", () => {
  const rms = [
    { t: 0, db: -20 }, { t: 100, db: -Infinity }, { t: 200, db: -95 },
    { t: 300, db: NaN }, { t: 400, db: -20 },
  ];
  assert.deepEqual(silentSpans(rms), [{ from: 100, to: 400 }]);
});

test("backendPlayingSpans stops vouching STALE_AFTER_MS past the last frame", () => {
  const frames = [{ t: 1000, event: "playback:state", data: { is_playing: true, progress_ms: 0 } }];
  const spans = backendPlayingSpans(frames);
  assert.deepEqual(spans, [{ from: 1000, to: 7000 }]);
});

test("audioCoverage reports the hole rather than bridging it", () => {
  const rms = [{ t: 0, db: -20 }, { t: 100, db: -20 }, { t: 10000, db: -20 }];
  assert.deepEqual(audioCoverage(rms), [{ from: 0, to: 200 }, { from: 10000, to: 10100 }]);
});
