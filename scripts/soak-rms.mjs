#!/usr/bin/env node
// soak-rms.mjs — turn a raw PCM stream into per-window RMS, live, on stdout.
//
//   parec --raw ... | node scripts/soak-rms.mjs --t0=<epochMs> > rms-live.jsonl
//
// WHY THIS EXISTS RATHER THAN ffmpeg. The C-1 rig computes RMS from the
// finished wav after the run (scripts/transport-proof-run.sh step 5), which is
// the right thing for the artifact and useless during it. A soak needs to know
// at minute 34 that the app has gone silent, because that is when the
// screenshot and the log tail are worth taking — an hour later the moment is
// gone. ffmpeg can print astats metadata to a file, but it buffers it through
// avio, so a tail of that file lags by an unbounded amount and can be empty
// for minutes. This writes a line per window and flushes it.
//
// It is NOT the authoritative measurement. audio.wav is recorded by a separate
// parec and reduced by the same ffmpeg pipeline the C-1 artifact used; that is
// what the verdict is computed from. This stream is the live tripwire, and
// soak-verify.mjs cross-checks the two against each other — an instrument that
// agrees with a differently-built instrument is much harder to be wrong about
// than one that agrees with itself.
//
// THE CLOCK. Window timestamps come from --t0 plus the number of samples
// consumed, NOT from Date.now() at the moment a chunk is read. A pipe read can
// be late by a scheduling quantum; the PCM cannot. Stamping by sample count
// means a window's time is where it sits in the recording, which is the only
// thing the other channels can be lined up against.
import process from "node:process";

const arg = (k, d) => {
  const a = process.argv.find((x) => x.startsWith(`--${k}=`));
  return a ? a.split("=")[1] : d;
};
const T0 = Number(arg("t0", Date.now()));
const RATE = Number(arg("rate", 48000));
const CHANNELS = Number(arg("channels", 2));
const WINDOW_MS = Number(arg("window", 100));

const FRAMES_PER_WINDOW = Math.round((RATE * WINDOW_MS) / 1000);
const BYTES_PER_FRAME = 2 * CHANNELS; // s16le
const WINDOW_BYTES = FRAMES_PER_WINDOW * BYTES_PER_FRAME;

let carry = Buffer.alloc(0);
let windows = 0;

/** dBFS RMS of one window, or null for digital silence (log(0) is -inf, which JSON cannot hold). */
function windowDb(buf) {
  let acc = 0;
  const n = buf.length / 2;
  for (let i = 0; i < buf.length; i += 2) {
    const v = buf.readInt16LE(i) / 32768;
    acc += v * v;
  }
  const rms = Math.sqrt(acc / n);
  return rms === 0 ? null : 20 * Math.log10(rms);
}

// A downstream that goes away (the run ended, the shell pipeline closed) is
// an ordinary end, not a crash. Without this the recorder's last act is an
// unhandled EPIPE stack trace in the middle of the artifact's logs.
process.stdout.on("error", (e) => { if (e.code === "EPIPE") process.exit(0); throw e; });

process.stdin.on("data", (chunk) => {
  carry = carry.length ? Buffer.concat([carry, chunk]) : chunk;
  let off = 0;
  while (carry.length - off >= WINDOW_BYTES) {
    const db = windowDb(carry.subarray(off, off + WINDOW_BYTES));
    const t = T0 + Math.round((windows * FRAMES_PER_WINDOW * 1000) / RATE);
    process.stdout.write(`${JSON.stringify({ t, db: db === null ? null : Number(db.toFixed(2)), w: windows })}\n`);
    windows++;
    off += WINDOW_BYTES;
  }
  carry = off ? carry.subarray(off) : carry;
});
process.stdin.on("end", () => process.exit(0));
