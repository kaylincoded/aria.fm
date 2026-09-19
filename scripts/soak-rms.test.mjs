// soak-rms.test.mjs — prove the live audio tripwire measures amplitude
// (aria.fm-0fdd).
//
// scripts/audio-probe-selftest.sh proves the ROUTE: that the bytes reaching
// the recorder came from the application's stream and not from a microphone.
// It does not prove the arithmetic downstream of it. This does, against
// signals whose correct answer is known in closed form, because a soak's
// central claim ("the app was still emitting audio at minute sixty") is
// exactly one number produced by this file.
//
// A full-scale sine has RMS 1/sqrt(2), i.e. -3.01 dBFS. Half scale is -9.03.
// Digital silence has no logarithm and must come back as null, not as 0 and
// not as a very small negative number.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import path from "node:path";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const RMS = path.join(HERE, "soak-rms.mjs");

/** Synthesise raw s16le stereo at 48 kHz, no ffmpeg, no temp files. */
function pcm({ seconds, amplitude, freq = 440, rate = 48000 }) {
  const frames = Math.round(seconds * rate);
  const buf = Buffer.alloc(frames * 4);
  for (let i = 0; i < frames; i++) {
    const v = Math.round(amplitude * 32767 * Math.sin((2 * Math.PI * freq * i) / rate));
    buf.writeInt16LE(v, i * 4);
    buf.writeInt16LE(v, i * 4 + 2);
  }
  return buf;
}

const run = (input, t0 = 1000000) =>
  execFileSync("node", [RMS, `--t0=${t0}`], { input, maxBuffer: 64 * 1024 * 1024 })
    .toString().trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));

test("a full-scale tone reads -3.0 dBFS", () => {
  const out = run(pcm({ seconds: 1, amplitude: 1.0 }));
  assert.equal(out.length, 10, "one second at 100ms windows");
  for (const w of out) assert.ok(Math.abs(w.db - -3.01) < 0.1, `got ${w.db}`);
});

test("half scale is 6 dB down, which is the property the volume clause rests on", () => {
  const full = run(pcm({ seconds: 0.5, amplitude: 1.0 }));
  const half = run(pcm({ seconds: 0.5, amplitude: 0.5 }));
  const d = half[2].db - full[2].db;
  assert.ok(Math.abs(d - -6.02) < 0.1, `expected -6.02 dB, got ${d.toFixed(2)}`);
});

test("digital silence is null, not a number — a silent window must not average like a quiet one", () => {
  const out = run(pcm({ seconds: 0.3, amplitude: 0 }));
  assert.equal(out.length, 3);
  for (const w of out) assert.equal(w.db, null);
});

test("timestamps come from the sample count, so they are evenly spaced regardless of pipe timing", () => {
  const out = run(Buffer.concat([pcm({ seconds: 0.5, amplitude: 1 }), pcm({ seconds: 0.5, amplitude: 0 })]), 1789800000000);
  assert.deepEqual(out.map((w) => w.t - 1789800000000), [0, 100, 200, 300, 400, 500, 600, 700, 800, 900]);
  // And the transition lands where it was put, not where the reader noticed.
  assert.ok(out[4].db < 0);
  assert.equal(out[5].db, null);
});

test("a window is only emitted when a whole window of bytes has arrived", () => {
  // 150 ms of audio yields one 100 ms window; the remaining 50 ms is carried.
  assert.equal(run(pcm({ seconds: 0.15, amplitude: 1 })).length, 1);
});
