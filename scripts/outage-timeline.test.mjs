import { test } from "node:test";
import assert from "node:assert/strict";

import { bannerSpan, dropAt, outageEnd, render, timeline } from "./outage-timeline.mjs";

// What these tests are defending, in one sentence: a run that never showed a
// banner and a run that showed one instantly must not produce the same
// numbers, and a run that ended mid-banner must not be read as a run whose
// banner went away.
//
// aria.fm-a8t was closed once on the strength of nobody having looked. The
// second way to close it wrongly is to look through an instrument that reports
// "fine" for a shape it cannot represent, which is how the first three
// observation runs (aria.fm-tebo's two, and run 1 here) each produced the
// words "nothing happened" for three different reasons.

// THE REAL RUN, with its real epoch timestamps. 2026-09-18, 300s total
// blackout with audio playing: the librespot session did not report itself
// down until 357.7s after the cut — 57.7s AFTER the network was already back —
// so what the reconnect then did says nothing about behaviour during an
// outage. 811 samples at 2Hz, not one of them carrying a banner.
const CUT_AT = 1789792071057;
const REAL_RUN_1 = {
  cutAt: CUT_AT,
  secs: 300,
  restoredAt: null,
  frames: [
    { t: 1789792428768, event: "session:state", data: { state: "reconnecting", attempt: 1, max_attempts: 4, next_retry_in_ms: 2000 } },
    { t: 1789792430769, event: "session:state", data: { state: "connecting", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
    { t: 1789792432713, event: "session:state", data: { state: "connected", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
  ],
  samples: [
    { t: 1789792057479, banner: null, rows: 35, scrollTop: 1500 },
    { t: 1789792428000, banner: null, rows: 35, scrollTop: 1500 },
    { t: 1789792462479, banner: null, rows: 35, scrollTop: 1500 },
  ],
};

test("a banner that never appeared yields no timings at all, not zero ones", () => {
  const tl = timeline(REAL_RUN_1);
  assert.equal(tl.banner.shown, false);
  assert.equal(tl.bannerAfterCutMs, null);
  assert.equal(tl.bannerAfterDropMs, null);
  assert.equal(tl.banner.clearedAt, null);
});

test("the session dropping after the network is back is reported as such", () => {
  const tl = timeline(REAL_RUN_1);
  assert.equal(tl.dropAfterCutMs, 357711);
  assert.equal(tl.outageEndedHow, "the 300s cut expired");
  assert.equal(tl.dropWasInsideOutage, false);
});

test("an expired cut ends the outage just as a restore does", () => {
  assert.equal(outageEnd({ cutAt: CUT_AT, secs: 300 }).t, CUT_AT + 300_000);
  assert.equal(outageEnd({ cutAt: CUT_AT, secs: 300, restoredAt: CUT_AT + 120_000 }).t, CUT_AT + 120_000);
});

test("the drop is the first DOWN state, not the first session:state of any kind", () => {
  const frames = [
    { t: 10, event: "session:state", data: { state: "connected" } },
    { t: 20, event: "session:state", data: { state: "reconnecting" } },
    { t: 30, event: "session:state", data: { state: "connecting" } },
  ];
  assert.equal(dropAt(frames), 20);
});

// The shape aria.fm-a8t needs in order to pass: a drop inside the outage, a
// banner on screen while the network is still down, and a sample that saw it
// go away again afterwards.
const PASSING_SHAPE = {
  cutAt: 0,
  secs: 900,
  restoredAt: 200_000,
  frames: [
    { t: 100_000, event: "session:state", data: { state: "reconnecting", attempt: 1, max_attempts: 4, next_retry_in_ms: 2000 } },
    { t: 210_000, event: "session:state", data: { state: "connected", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
  ],
  samples: [
    { t: 99_000, banner: null },
    { t: 107_000, banner: "reconnecting" },
    { t: 205_000, banner: "reconnecting" },
    { t: 212_000, banner: null },
  ],
};

test("the two timings are measured from different instants and stay apart", () => {
  const tl = timeline(PASSING_SHAPE);
  assert.equal(tl.bannerAfterCutMs, 107_000);   // from the cable
  assert.equal(tl.bannerAfterDropMs, 7_000);    // from when the app was told
  assert.equal(tl.dropWasInsideOutage, true);
  assert.equal(tl.bannerClearedAfterReconnectMs, 2_000);
});

test("a run that ended with the banner still up did not observe it clear", () => {
  const span = bannerSpan([
    { t: 1, banner: null },
    { t: 2, banner: "reconnecting" },
    { t: 3, banner: "disconnected" },
  ]);
  assert.equal(span.shown, true);
  assert.equal(span.clearedAt, null);
  assert.match(span.clearReason, /still on screen/);
  assert.deepEqual(span.kinds, ["reconnecting", "disconnected"]);
});

test("the banner reading comes from the DOM, not from what the backend sent", () => {
  // The backend said reconnecting; the screen showed nothing, because
  // ConnectionBanner delays the reconnecting state by 4000ms. Reading the
  // frames instead of the samples would turn that silence into a pass.
  const tl = timeline({
    cutAt: 0,
    secs: 900,
    restoredAt: 100_000,
    frames: [{ t: 50_000, event: "session:state", data: { state: "reconnecting", attempt: 1, max_attempts: 4, next_retry_in_ms: 2000 } }],
    samples: [{ t: 51_000, banner: null }, { t: 53_000, banner: null }],
  });
  assert.equal(tl.dropAfterCutMs, 50_000);
  assert.equal(tl.banner.shown, false);
});

// THE SECOND BLIND SPOT, from run 2 on 2026-09-18, with its real durations.
//
// ConnectionBanner can render three things, and the sampler looked for two.
// When the reconnect attempt ran into a dead network it did not sit in
// `reconnecting` — it sat in `connecting` for 69.8 seconds, because the token
// fetch it starts with hangs until the network comes back. `reconnecting` held
// for 2.0s, well under the component's own 4000ms reveal delay, so the state
// with the attempt counter was never going to be shown at all.
//
// A run that cannot see `connecting` therefore reports a clean "no banner" for
// a screen that may have had one on it for over a minute. The reduction must
// carry that kind through untouched rather than recognising a fixed pair.
test("a connecting banner counts, and survives the reduction under its own name", () => {
  const DROP = 530_800;
  const tl = timeline({
    cutAt: 0,
    secs: 900,
    restoredAt: 577_900,
    frames: [
      { t: DROP, event: "session:state", data: { state: "reconnecting", attempt: 1, max_attempts: 4, next_retry_in_ms: 2000 } },
      { t: DROP + 2_000, event: "session:state", data: { state: "connecting", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
      { t: DROP + 71_800, event: "session:state", data: { state: "connected", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
    ],
    samples: [
      { t: DROP - 500, banner: null, bannerText: null },
      { t: DROP + 5_500, banner: "connecting", bannerText: "Connecting to Spotify…" },
      { t: DROP + 71_500, banner: "connecting", bannerText: "Connecting to Spotify…" },
      { t: DROP + 72_500, banner: null, bannerText: null },
    ],
  });
  assert.equal(tl.banner.shown, true);
  assert.deepEqual(tl.banner.kinds, ["connecting"]);
  assert.equal(tl.bannerAfterDropMs, 5_500);
  assert.equal(tl.bannerAfterCutMs, 536_300); // nowhere near the ticket's ~15s
  assert.equal(tl.bannerClearedAfterReconnectMs, 700);
});

// Both negatives below are real, and both come from run 5 on 2026-09-18.
// A negative offset here is not a glitch to be swallowed: it says the banner
// was raised by something other than the drop, and cleared by something other
// than the reconnect. Rendering either as a plain negative duration invites a
// reader to dismiss it as a measurement error.
test("a banner raised before the drop, and cleared before the reconnect, both read as such", () => {
  const tl = timeline({
    cutAt: 0,
    secs: 240,
    restoredAt: 110_300,
    frames: [
      { t: -100, event: "session:state", data: { state: "connecting", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
      { t: 10_100, event: "session:state", data: { state: "reconnecting", attempt: 1, max_attempts: 4, next_retry_in_ms: 2000 } },
      { t: 153_700, event: "session:state", data: { state: "connected", attempt: 0, max_attempts: 4, next_retry_in_ms: 0 } },
    ],
    samples: [
      { t: 3_200, banner: "connecting", bannerText: "Connecting to Spotify…" },
      { t: 151_200, banner: "reconnecting", bannerText: "Reconnecting to Spotify · attempt 2/4 · next try in 5s" },
      { t: 152_200, banner: null, bannerText: null },
    ],
  });
  assert.equal(tl.bannerAfterDropMs, -6_900);          // up before the drop was reported
  assert.equal(tl.bannerClearedAfterReconnectMs, -1_500); // down before the reconnect landed
  const out = render(tl);
  assert.match(out, /6\.9s BEFORE the drop was reported/);
  assert.match(out, /1\.5s BEFORE the reconnect — so the reconnect is not what cleared it/);
  // Only the summary block: a transition timestamp is legitimately signed
  // ("t-0.1s" — the teardown happens a moment before the cut), but a DURATION
  // must never render with a leading minus.
  const summary = out.split("session:state transitions:")[0];
  assert.ok(!/-\d/.test(summary), `no bare negative durations in the summary, got:\n${summary}`);
  assert.match(out, /t-0\.1s\s+connecting/); // the signed timestamp survives
});
