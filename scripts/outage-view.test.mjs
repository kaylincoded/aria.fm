import { test } from "node:test";
import assert from "node:assert/strict";

import {
  STALE_AFTER_MS,
  framesIn,
  lastFrame,
  onlyHeartbeats,
  playbackView,
  renderPlayback,
} from "./outage-view.mjs";

// The regression these tests exist for, in its own words:
//
// While observing aria.fm-tebo, the harness printed `playing=true` for all 152
// seconds of an outage in which no playback:state frame arrived. It was
// reading the last frame it had — exactly what the now-playing bar does, and
// exactly the behaviour the run was supposed to catch. The measuring
// instrument reproduced the defect it was measuring.
//
// Every test below is about one rule: a value older than the freshness window
// is not reported as current, under any name a caller could misread.

const frame = (t, isPlaying, progress = 0) => ({
  t,
  event: "playback:state",
  data: { is_playing: isPlaying, progress_ms: progress },
});

// THE REGRESSION, with the real numbers. These are the actual epoch
// timestamps recorded during the 150s outage on 2026-09-13: two frames two
// seconds apart, then a 152,006 ms silence, then the jump forward. Audio was
// genuinely playing the whole time — that is not the point. The point is that
// nothing had told the observer so for two and a half minutes.
const REAL_OUTAGE = [
  frame(1789342677659, true, 388),
  frame(1789342679526, true, 2386),
];
const REAL_NEXT_FRAME_AT = 1789342831532; // +152,006 ms

test("the recorded 152s silence is never reported as playing", () => {
  // Sampled one second before the next frame finally arrived — the moment the
  // old harness printed playing=true for the 30th time.
  const view = playbackView(REAL_OUTAGE, REAL_NEXT_FRAME_AT - 1000);

  assert.equal(view.isPlaying, null, "a 151s-old frame was reported as the current state");
  assert.equal(view.known, false);
  assert.equal(view.stale, true);
  // The last heard value is still available — under a name that cannot be
  // read as the present tense.
  assert.equal(view.lastKnownIsPlaying, true);
  assert.ok(view.ageMs > 150_000, `ageMs was ${view.ageMs}`);

  const line = renderPlayback(view);
  assert.match(line, /UNKNOWN/);
  assert.doesNotMatch(line, /playing=true/, `the log line still claimed playback: ${line}`);
});

test("a fresh frame is reported normally", () => {
  const now = 1_000_000;
  const view = playbackView([frame(now - 1500, true, 42)], now);
  assert.equal(view.isPlaying, true);
  assert.equal(view.known, true);
  assert.equal(view.stale, false);
  assert.match(renderPlayback(view), /playing=true \(1\.5s ago\)/);
});

test("a fresh frame saying paused is reported as paused, not withheld", () => {
  const now = 1_000_000;
  const view = playbackView([frame(now - 500, false)], now);
  assert.equal(view.isPlaying, false);
  assert.equal(view.known, true);
  assert.match(renderPlayback(view), /playing=false/);
});

// The boundary, so a later change to STALE_AFTER_MS has to move this
// deliberately rather than by accident.
test("the freshness boundary is exact", () => {
  const now = 1_000_000;
  const atLimit = playbackView([frame(now - STALE_AFTER_MS, true)], now);
  assert.equal(atLimit.stale, false, "exactly at the window must still count as fresh");
  assert.equal(atLimit.isPlaying, true);

  const overLimit = playbackView([frame(now - STALE_AFTER_MS - 1, true)], now);
  assert.equal(overLimit.stale, true, "one millisecond past the window must be stale");
  assert.equal(overLimit.isPlaying, null);
});

// "Never heard anything" and "heard something a long time ago" are different
// failures and must not render the same. The first means the socket or the
// fixture is wrong; the second means the backend went quiet.
test("having never received a frame is distinct from having a stale one", () => {
  const none = playbackView([], 1_000_000);
  assert.equal(none.isPlaying, null);
  assert.equal(none.stale, false);
  assert.equal(none.ageMs, null);
  assert.equal(none.lastKnownIsPlaying, null);
  assert.match(none.why, /never received/);
  assert.match(renderPlayback(none), /never received/);

  const stale = playbackView([frame(1_000_000 - 60_000, true)], 1_000_000);
  assert.equal(stale.stale, true);
  assert.notEqual(renderPlayback(stale), renderPlayback(none));
});

test("the newest frame wins regardless of array order", () => {
  const now = 1_000_000;
  const out = playbackView(
    [frame(now - 500, false), frame(now - 90_000, true)],
    now,
  );
  assert.equal(out.isPlaying, false, "an older frame overwrote a newer one");
  assert.equal(out.stale, false);
});

test("other topics do not stand in for playback:state", () => {
  const now = 1_000_000;
  const frames = [
    { t: now - 100, event: "aria:heartbeat", data: null },
    { t: now - 200, event: "queue:state", data: {} },
    frame(now - 120_000, true),
  ];
  const view = playbackView(frames, now);
  assert.equal(view.stale, true, "a heartbeat refreshed the playback reading");
  assert.equal(view.isPlaying, null);
  assert.equal(lastFrame(frames, "playback:state").t, now - 120_000);
});

// The other half of what the outage looked like: the socket stayed up and
// carried nothing but heartbeats. A harness that only watched for frames it
// expected would have seen an idle-looking but healthy connection.
test("a window of nothing but heartbeats is recognisable as such", () => {
  const base = 1_000_000;
  const frames = [
    frame(base, true),
    ...Array.from({ length: 25 }, (_, i) => ({
      t: base + 5000 * (i + 1),
      event: "aria:heartbeat",
      data: null,
    })),
  ];
  const during = framesIn(frames, base + 1, base + 130_000);
  assert.deepEqual(Object.keys(during), ["aria:heartbeat"]);
  assert.equal(onlyHeartbeats(during), true);

  // And a window that carried real traffic is not.
  assert.equal(onlyHeartbeats(framesIn(frames, base, base + 130_000)), false);
  // An empty window is neither — nothing was observed, which is not the same
  // as observing only heartbeats.
  assert.equal(onlyHeartbeats(framesIn(frames, base - 50_000, base - 1)), false);
});
