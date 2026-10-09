import { test } from "node:test";
import assert from "node:assert/strict";

import { OUTAGE_BANNERS, bannerSpan, dropAt, outageEnd, reachTransitions, render, timeline, unreachableAt } from "./outage-timeline.mjs";

// A run that never showed a banner and one that showed it instantly must not
// produce the same numbers, and a run that ended mid-banner must not read as
// one whose banner went away (aria.fm-a8t).

// A real recording: a 300s blackout with audio playing, where the session
// reported itself down only after the network was back. No sample carried a
// banner.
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

// Real durations: a reconnect into a dead network sits in `connecting` (its
// token fetch hangs) while `reconnecting` lasts less than the 4000ms reveal
// delay. The reduction must carry the `connecting` kind through untouched.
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

// Both negatives are from a real run: the banner was raised by something
// other than the drop and cleared by something other than the reconnect. They
// must render in words, not as bare negative durations.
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
  // Only the summary block: a transition timestamp may be signed ("t-0.1s"),
  // but a DURATION must never render with a leading minus.
  const summary = out.split("session:state transitions:")[0];
  assert.ok(!/-\d/.test(summary), `no bare negative durations in the summary, got:\n${summary}`);
  assert.match(out, /t-0\.1s\s+connecting/); // the signed timestamp survives
});

// === the reachability axis (aria.fm-o8dt) ===
//
// The librespot session does not move during an outage, so reach:state is the
// signal these pin.

// A real fifteen-minute blackout with audio playing, recorded without
// reach:state: not one session:state frame in the whole window.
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
  // The report states the silence in words, not as an absent row.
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
  // Measured from the cut, with no session drop at all.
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
  // Two constraints: a connectivity loss must not blank the library or lose
  // its scroll (aria.fm-qdud), and the clock must not keep claiming a
  // position during the outage (aria.fm-o8dt).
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
  // A bare "Connecting to Spotify…" has no attempt count, countdown or
  // retry, so it must not score as "the banner appeared".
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
