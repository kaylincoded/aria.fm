import { test } from "node:test";
import assert from "node:assert/strict";

import { OUTAGE_BANNERS, bannerSpan, dropAt, outageEnd, reachTransitions, render, teardown, timeline, unreachableAt } from "./outage-timeline.mjs";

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

// === the reachability axis (aria.fm-o8dt) ===
//
// Runs 1-3 are the acceptance test as written, and all three produced the
// same reading for three different reasons: nothing on screen. Underneath it
// was always one reason — the only signal the UI had was the librespot
// session, which does not move during an outage. These pin the reduction of
// the signal that was added so that it can.

// RUN 3, the fifteen-minute total blackout with audio playing, as it was
// actually recorded: 120 timed-out polls in the server log, and not one
// session:state frame in the whole window.
const RUN_3_BEFORE_THE_FIX = {
  cutAt: 0,
  secs: 900,
  restoredAt: null,
  frames: [
    { t: 2_000, event: "aria:heartbeat", data: 1 },
    { t: 450_000, event: "aria:heartbeat", data: 2 },
    { t: 899_000, event: "aria:heartbeat", data: 3 },
  ],
  samples: [
    { t: 1_000, banner: null },
    { t: 450_000, banner: null },
    { t: 899_000, banner: null },
  ],
};

test("run 3, as it was: fifteen minutes of blackout and nothing said", () => {
  const tl = timeline(RUN_3_BEFORE_THE_FIX);
  assert.equal(tl.unreachableAt, null);
  assert.equal(tl.unreachableAfterCutMs, null);
  assert.equal(tl.banner.shown, false);
  assert.equal(tl.actionable.shown, false);
  // And the report says so in words rather than leaving a reader to notice an
  // absent row. A gate that renders silence as a blank is how this went
  // unnoticed for four months.
  assert.match(
    render(tl),
    /none — the backend never said anything about whether it could reach Spotify/,
  );
});

// The same cut, with the fix. The backend reports unreachable while the
// librespot session is still `connected`, and the strip goes up.
const RUN_3_WITH_THE_FIX = {
  cutAt: 0,
  secs: 900,
  restoredAt: null,
  frames: [
    { t: 2_000, event: "aria:heartbeat", data: 1 },
    { t: 11_400, event: "reach:state", data: { state: "lost", last_ok_unix_ms: -1_400, failures: 0, last_error: "context deadline exceeded" } },
    { t: 902_500, event: "reach:state", data: { state: "ok", last_ok_unix_ms: 902_400, failures: 0 } },
  ],
  samples: [
    { t: 1_000, banner: null, rows: 35, scrollTop: 1500, nowPlayingTime: "0:04 / 8:01" },
    { t: 11_500, banner: "unreachable", bannerText: "Can't reach Spotify — retrying. Last response 12s ago.", rows: 35, scrollTop: 1500, nowPlayingTime: "--:-- / 8:01" },
    { t: 450_000, banner: "unreachable", bannerText: "Can't reach Spotify — retrying. Last response 7m 30s ago.", rows: 35, scrollTop: 1500, nowPlayingTime: "--:-- / 8:01" },
    { t: 903_000, banner: null, rows: 35, scrollTop: 1500, nowPlayingTime: "0:06 / 8:01" },
  ],
};

test("the same cut, reported: inside the ticket's ~15s, measured from the cable", () => {
  const tl = timeline(RUN_3_WITH_THE_FIX);
  assert.equal(tl.unreachableAfterCutMs, 11_400);
  assert.ok(
    tl.unreachableAfterCutMs <= 15_000,
    `discovery was ${tl.unreachableAfterCutMs}ms, and the ticket says ~15s`,
  );
  // From the cable, which is what the ticket asks and what runs 1-3 could
  // never answer: their only candidate instant was a session drop that landed
  // 357.7s later, then 530.8s later, then never.
  assert.equal(tl.dropAfterCutMs, null);
  assert.equal(tl.banner.shown, true);
  assert.equal(tl.actionable.shown, true);
  assert.equal(tl.actionableAfterCutMs, 11_500);
  assert.match(render(tl), /REPORTED UNREACHABLE \.+ 11\.4s after the cut/);
});

test("the banner clears when the network comes back", () => {
  const tl = timeline(RUN_3_WITH_THE_FIX);
  assert.equal(tl.reachableAgainAt, 902_500);
  assert.equal(tl.banner.clearedAt, 903_000);
  assert.equal(tl.banner.clearReason, null);
});

test("the library survives, and the clock stops claiming a position", () => {
  // Two constraints in one fixture. aria.fm-qdud is the bug where a
  // connectivity loss blanks the surface and loses the library's scroll — a
  // fix that introduced it would be worse than the bug being fixed. And the
  // now-playing bar sitting on 0:04 of 8:01 with the network gone is the
  // other half of aria.fm-o8dt, in the same screenshot as the missing banner.
  for (const s of RUN_3_WITH_THE_FIX.samples) {
    assert.equal(s.rows, 35);
    assert.equal(s.scrollTop, 1500);
  }
  const duringOutage = RUN_3_WITH_THE_FIX.samples.filter((s) => s.banner === "unreachable");
  assert.ok(duringOutage.length > 0);
  for (const s of duringOutage) {
    assert.match(s.nowPlayingTime, /^--:--/, "the elapsed reading must be withheld, not echoed");
  }
});

test("an unreachable strip counts as actionable; a bare connecting strip does not", () => {
  // The distinction the a8t record is emphatic about. For almost the whole of
  // run 5 the screen read "Connecting to Spotify…" — no attempt count, no
  // countdown, no retry. Scoring that as "the banner appeared" is how a run
  // that told the user nothing would pass.
  assert.ok(OUTAGE_BANNERS.has("unreachable"));
  assert.ok(!OUTAGE_BANNERS.has("connecting"));

  const samples = [
    { t: 1_000, banner: "connecting", bannerText: "Connecting to Spotify…" },
    { t: 2_000, banner: "unreachable", bannerText: "Can't reach Spotify — retrying. Last response 12s ago." },
  ];
  assert.equal(bannerSpan(samples).firstAt, 1_000);
  assert.equal(bannerSpan(samples, OUTAGE_BANNERS).firstAt, 2_000);
});

test("unreachableAt takes the first `lost`, not any reach:state at all", () => {
  const frames = [
    { t: 100, event: "reach:state", data: { state: "ok", last_ok_unix_ms: 90 } },
    { t: 200, event: "reach:state", data: { state: "lost", last_ok_unix_ms: 90 } },
    { t: 300, event: "reach:state", data: { state: "lost", last_ok_unix_ms: 90 } },
  ];
  assert.equal(unreachableAt(frames), 200);
  assert.equal(reachTransitions(frames).length, 3);
  assert.equal(unreachableAt([]), null);
});

test("a malformed reach:state frame is not a transition", () => {
  // The recorder keeps whatever arrived. A frame with no payload must not be
  // able to manufacture a discovery time that never happened.
  const frames = [
    { t: 100, event: "reach:state", data: null },
    { t: 200, event: "reach:state" },
    { t: 300, event: "reach:state", data: { failures: 3 } },
  ];
  assert.equal(reachTransitions(frames).length, 0);
  assert.equal(unreachableAt(frames), null);
});

// === The teardown axis (aria.fm-l4h5) ===
//
// The defect here is a teardown that was asked for and never finished, and the
// instrument's job is to be unable to print that as anything else. A reduction
// that had only the session axis reported run 1 of aria.fm-l4h5 as "no drop was
// ever reported" — true, and the opposite of what happened.

// Run 1, 2026-09-19, with its real epoch timestamps: 180s blackout with audio
// playing, restart forced 5s in. The player stopped and `connect:ended` never
// came, through the restore and until the run was stopped 220.9s later.
const L4H5_CUT = 1789801565161;
const L4H5_RUN_1 = {
  cutAt: L4H5_CUT,
  secs: 180,
  restoredAt: null,
  frames: [
    { t: L4H5_CUT + 4_990, event: "player:paused", data: { track: "spotify:track:570PsD2mn0krXEO6eG25SF", position_ms: "9106" } },
    { t: L4H5_CUT + 10_700, event: "reach:state", data: { state: "lost", last_ok_unix_ms: L4H5_CUT - 2_000 } },
    { t: L4H5_CUT + 182_700, event: "reach:state", data: { state: "ok", last_ok_unix_ms: L4H5_CUT + 182_000 } },
  ],
  samples: [{ t: L4H5_CUT + 225_900, banner: null, rows: 35, scrollTop: 1500 }],
};

test("a teardown that never ended is reported as never, not as zero and not as the length of the cut", () => {
  const tl = timeline(L4H5_RUN_1);
  assert.equal(tl.teardown.finished, false);
  assert.equal(tl.teardown.endedAt, null);
  assert.equal(tl.teardown.ms, null);
  assert.equal(tl.teardownRequestedAfterCutMs, 4_990);
  // Measured against how long the run kept watching, NOT against the 180s cut:
  // the hang outlived the outage and the number has to be able to say so.
  assert.equal(tl.teardownUnfinishedForMs, 220_910);
  assert.match(render(tl), /session ended \.+ NEVER/);
});

test("a teardown that finished is timed from the request, and says which anchor it used", () => {
  const run = {
    cutAt: 1_000_000,
    secs: 90,
    restartRequestedAt: 1_005_000,
    frames: [
      { t: 1_005_100, event: "player:paused", data: {} },
      { t: 1_009_300, event: "connect:ended", data: {} },
    ],
    samples: [{ t: 1_090_000, banner: "unreachable" }],
  };
  const tl = timeline(run);
  assert.equal(tl.teardown.finished, true);
  assert.equal(tl.teardown.ms, 4_300);
  assert.equal(tl.teardown.anchor, "the harness recorded when it asked");
  assert.equal(tl.teardownUnfinishedForMs, null);
  assert.match(render(tl), /session ended \.+ 4\.3s later/);
});

test("the harness's own record of the request beats the inferred anchor", () => {
  // The pause frame lands a beat after the POST returns; when the harness
  // recorded the request, that is the instant the wait is measured from.
  const run = {
    restartRequestedAt: 500,
    frames: [
      { t: 700, event: "player:paused", data: {} },
      { t: 900, event: "connect:ended", data: {} },
    ],
  };
  assert.equal(teardown(run).requestedAt, 500);
  assert.equal(teardown(run).ms, 400);
});

test("a run with no teardown in it does not invent one", () => {
  const td = teardown({ frames: [{ t: 10, event: "reach:state", data: { state: "lost" } }] });
  assert.equal(td.requestedAt, null);
  assert.equal(td.finished, null);
  assert.equal(td.ms, null);
});

test("a connect:ended from BEFORE the request is not this teardown's ending", () => {
  // Restarts happen more than once in a long run. Pairing a request with an
  // older ending would report a hang as a teardown that finished instantly.
  const run = {
    restartRequestedAt: 5_000,
    frames: [
      { t: 1_000, event: "connect:ended", data: {} },
      { t: 5_100, event: "player:paused", data: {} },
    ],
  };
  assert.equal(teardown(run).finished, false);
  assert.equal(teardown(run).endedAt, null);
});
