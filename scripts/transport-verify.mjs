// transport-verify.mjs — read the three channels of a C-1 run back as one
// table (aria.fm-e45f).
//
//   node scripts/transport-verify.mjs <outdir>
//
// It answers, per transport command: what the backend said (the websocket
// frame log), when the now-playing bar showed it (the DOM samples, which the
// screen recording is the human-reviewable form of), and what the audio
// device was actually emitting across the same window (the PipeWire capture,
// which no code in aria.fm touches).
//
// The last column is the one C-1's "no test that passes when the audio
// pipeline is silent" constraint is about, and it is not decoration: SetVolume
// is local-only by design (app/app.go), so the volume clause of the delivery
// statement has NO observable in the other two channels at all — `volume:local`
// is the request echoed back, and the slider is the request drawn.
import fs from "node:fs";
import path from "node:path";

const DIR = process.argv[2] || "docs/verification/artifacts/aria.fm-e45f";
const ev = JSON.parse(fs.readFileSync(path.join(DIR, "events.json"), "utf8"));
const audio = JSON.parse(fs.readFileSync(path.join(DIR, "audio.json"), "utf8"));

// rms.txt is ffmpeg's ametadata dump: alternating "frame:N pts_time:T" and
// "lavfi.astats.Overall.RMS_level=X" lines, one pair per 100ms window.
const rms = [];
{
  const lines = fs.readFileSync(path.join(DIR, "rms.txt"), "utf8").split("\n");
  let t = null;
  for (const l of lines) {
    const m = l.match(/pts_time:([\d.]+)/);
    if (m) { t = Number(m[1]); continue; }
    const v = l.match(/RMS_level=(-?[\d.]+|-inf)/);
    if (v && t !== null) {
      rms.push({ t: audio.audioStartedAtMs + t * 1000, db: v[1] === "-inf" ? -Infinity : Number(v[1]) });
      t = null;
    }
  }
}

// Mean power (not mean dB) over a window, reported back in dB. Averaging
// decibels would let one -inf window drag a loud second to negative infinity.
const bandDb = (from, to) => {
  const w = rms.filter((r) => r.t >= from && r.t < to);
  if (!w.length) return { db: null, n: 0 };
  const p = w.reduce((a, r) => a + (r.db === -Infinity ? 0 : 10 ** (r.db / 10)), 0) / w.length;
  return { db: p === 0 ? -Infinity : 10 * Math.log10(p), n: w.length, peak: Math.max(...w.map((r) => r.db)) };
};

const t0 = ev.startedAt;
const rel = (t) => `${((t - t0) / 1000).toFixed(2)}s`;
const steps = ev.steps;
const after = (t) => ev.frames.filter((f) => f.t >= t);
const sampAfter = (t) => ev.samples.filter((s) => s.t >= t);

// The first frame after the click that carries the state the command asked
// for — not merely the first frame, which against a 1 Hz heartbeat is noise.
const firstFrame = (t, pred) => after(t).find(pred);
const firstSample = (t, pred) => sampAfter(t).find(pred);
const barAt = (t) => ev.samples.filter((x) => x.t <= t).pop() || null;
const lastStateAt = (t) => ev.frames.filter((f) => f.event === "playback:state" && f.t <= t).pop()?.data ?? null;

// Indexed, not name-keyed. The volume ladder repeats "ladder-20" and
// "ladder-100", and a name lookup silently gave every repeat the first
// occurrence's window — four ladder rungs reporting two numbers between them,
// which reads as a stable measurement rather than as the same one twice.
const endOfStep = (i) => (steps[i + 1] ? steps[i + 1].at : ev.samples[ev.samples.length - 1].t);
// The settled part of a dwell: the head of the window is the command landing,
// and including it would let a pause window borrow loudness from before the
// pause. 1.5s normally, less on a deliberately short window (the two Previous
// steps are 3.5s apart by design) so a short step still reports something.
const settled = (i) => {
  const s = steps[i];
  const end = endOfStep(i) - 200;
  const lead = Math.min(1500, Math.max(300, (end - s.at) * 0.4));
  return { ...bandDb(s.at + lead, end), fromMs: Math.round(lead), windowMs: Math.round(end - s.at - lead) };
};

// A volume step measured across itself: 400ms of audio ending at the click
// against 400ms starting 200ms after it, so the two windows are as nearly the
// same passage of music as the transition allows. The 200ms guard covers the
// ALSA device queue the gain is applied in front of. Wider windows drift into
// the track's own dynamics; narrower ones run out of RMS windows to average.
const isVolume = (name) => name.startsWith("volume") || name.startsWith("ladder") || name.startsWith("silence-control");
const volumeStep = (s) => {
  if (!isVolume(s.step)) return null;
  const want = s.result?.set;
  if (typeof want !== "number") return null;
  const prevVol = [...steps].filter((x) => x.at < s.at && typeof x.result?.set === "number" &&
    isVolume(x.step)).pop()?.result?.set ?? ev.volumeAtStart ?? null;
  const pre = bandDb(s.at - 400, s.at);
  const post = bandDb(s.at + 200, s.at + 600);
  if (pre.db === null || post.db === null || !Number.isFinite(pre.db) || !Number.isFinite(post.db)) return null;
  // A step to or from zero has no decibel prediction — the ratio is 0 or
  // infinite — so it is reported as a level, not as a delta. That is the
  // negative control's whole point and it belongs in its own block.
  const predictable = prevVol !== null && prevVol > 0 && want > 0;
  return {
    from: prevVol, to: want,
    measuredDb: Number((post.db - pre.db).toFixed(2)),
    predictedDb: predictable ? Number((20 * Math.log10(want / prevVol)).toFixed(2)) : null,
  };
};

const rows = [];
for (let i = 0; i < steps.length; i++) {
  const s = steps[i];
  const t = s.at;
  let backend = null, ui = null;
  if (s.step === "pause") {
    const f = firstFrame(t, (f) => f.event === "player:paused" || (f.event === "playback:state" && f.data?.is_playing === false));
    const u = firstSample(t, (x) => x.playLabel === "Resume");
    backend = f && { at: f.t, dt: f.t - t, event: f.event, data: f.data };
    ui = u && { at: u.t, dt: u.t - t, playLabel: u.playLabel };
  } else if (s.step === "play") {
    const f = firstFrame(t, (f) => f.event === "player:playing" || (f.event === "playback:state" && f.data?.is_playing === true));
    const u = firstSample(t, (x) => x.playLabel === "Pause");
    backend = f && { at: f.t, dt: f.t - t, event: f.event, data: f.data };
    ui = u && { at: u.t, dt: u.t - t, playLabel: u.playLabel };
  } else if (s.step === "next" || s.step.startsWith("previous")) {
    const was = barAt(t);
    const prev = lastStateAt(t);
    const wasName = prev?.item?.name ?? null;
    const wasPos = prev?.progress_ms ?? 0;
    // A skip is EITHER a different track OR the same track restarted —
    // Previous restarts when more than a few seconds have elapsed, which is
    // Spotify's semantics and not a failure (app/app.go: "Previous may
    // restart the current track rather than move off it").
    const f = firstFrame(t, (f) => f.event === "playback:state" &&
      (f.data?.item?.name !== wasName || (f.data?.progress_ms ?? 0) + 1500 < wasPos));
    const u = firstSample(t, (x) => (wasName !== null && !x.barText.includes(wasName)) ||
      x.seekValue + 1500 < (was?.seekValue ?? 0));
    backend = f && { at: f.t, dt: f.t - t, track: f.data?.item?.name, progress_ms: f.data?.progress_ms,
      from: { track: wasName, progress_ms: wasPos } };
    ui = u && { at: u.t, dt: u.t - t, bar: u.barText, seekValue: u.seekValue };
  } else if (s.step === "seek") {
    const was = lastStateAt(t)?.progress_ms ?? 0;
    const target = s.result?.targetMs ?? s.result?.set ?? null;
    const f = firstFrame(t, (f) => f.event === "playback:state" && Math.abs((f.data?.progress_ms ?? 0) - was) > 4000);
    const u = firstSample(t, (x) => Math.abs(x.seekValue - was) > 4000);
    backend = f && { at: f.t, dt: f.t - t, progress_ms: f.data?.progress_ms, from_ms: was, target };
    ui = u && { at: u.t, dt: u.t - t, seekValue: u.seekValue };
  } else if (isVolume(s.step)) {
    const want = s.result?.set;
    const f = firstFrame(t, (f) => f.event === "volume:local" && f.data === want);
    const u = firstSample(t, (x) => x.volume === want);
    backend = f && { at: f.t, dt: f.t - t, volume: f.data };
    ui = u && { at: u.t, dt: u.t - t, volume: u.volume };
  }
  rows.push({ step: s.step, at: t, rel: rel(t), error: s.error ?? null, result: s.result ?? null,
    backend, ui, audio: settled(i), volumeStep: volumeStep(s) });
}

const fmt = (v) => v === null || v === undefined ? "--" : typeof v === "number" ? (Number.isFinite(v) ? v.toFixed(1) : "-inf") : String(v);
console.log(`run started ${new Date(t0).toISOString()}  audio t0 ${new Date(audio.audioStartedAtMs).toISOString()}  via ${audio.sink ?? audio.node}`);
console.log(`rms windows ${rms.length}  frames ${ev.frames.length}  dom samples ${ev.samples.length}`);
console.log("");
console.log("step                       at    backend           ui    settled RMS       peak");
for (const r of rows) {
  console.log(
    r.step.padEnd(21),
    r.rel.padStart(8),
    (r.backend ? `+${r.backend.dt}ms` : r.error ? "ERROR" : "--").padStart(10),
    (r.ui ? `+${r.ui.dt}ms` : "--").padStart(12),
    fmt(r.audio?.db).padStart(10), "dB",
    fmt(r.audio?.peak).padStart(7), "dB",
  );
}
// The negative control, read back as the three channels disagreeing on
// purpose. This block is the one that decides whether the rest of the table
// means anything.
const ctl = rows.findIndex((r) => r.step === "silence-control-volume-0");
if (ctl >= 0) {
  const s = steps[ctl];
  const end = endOfStep(ctl) - 200;
  const band = bandDb(s.at + 1500, end);
  const inWindow = (x) => x.t >= s.at + 1500 && x.t < end;
  const domSaid = ev.samples.filter(inWindow);
  const stateSaid = ev.frames.filter((f) => f.event === "playback:state" && inWindow(f));
  const playingFrames = stateSaid.filter((f) => f.data?.is_playing === true).length;
  const playingDom = domSaid.filter((x) => x.playLabel === "Pause").length;
  const progressed = stateSaid.length > 1 &&
    (stateSaid[stateSaid.length - 1].data?.progress_ms ?? 0) > (stateSaid[0].data?.progress_ms ?? 0);
  console.log("");
  console.log("negative control — app silences its own pipeline with SetVolume(0):");
  console.log(`  channel 1 (backend)   ${playingFrames}/${stateSaid.length} playback:state frames say is_playing, progress still advancing: ${progressed ? "yes" : "no"}`);
  console.log(`  channel 2 (the bar)   ${playingDom}/${domSaid.length} DOM samples still show the pause glyph, i.e. "playing"`);
  console.log(`  channel 3 (the PCM)   ${band.db === null ? "no windows" : band.db === -Infinity ? "digital silence" : band.db.toFixed(1) + " dB"} across ${band.n} windows`);
  const caught = band.db === -Infinity || (Number.isFinite(band.db) && band.db < -80);
  console.log(`  VERDICT: channels 1 and 2 pass a silent pipeline; channel 3 ${caught ? "CATCHES it" : "DID NOT CATCH IT — the audio channel is not measuring this app"}`);
}

// The ladder, read from the settled dwell of each rung rather than from a
// 400ms straddle of the click. The straddle is the only estimator available
// for a one-off step, but it is at the mercy of whatever the music is doing
// in those 800ms — run 4 has it reporting -0.56 dB for a 55 -> 100 step that
// the dwell levels show plainly. The ladder exists so the same gain change
// can be measured against a full two-second window on both sides, four times.
const rungs = rows.map((r, i) => ({ ...r, i })).filter((r) => r.step.startsWith("ladder"));
if (rungs.length > 1) {
  console.log("");
  console.log("volume ladder (level of each rung's settled dwell, rung to rung):");
  const errs = [];
  for (let k = 0; k < rungs.length; k++) {
    const r = rungs[k], prev = k ? rungs[k - 1] : null;
    const lvl = r.audio?.db;
    let line = `  ${String(r.result?.set ?? "?").padStart(3)}%  ${Number.isFinite(lvl) ? lvl.toFixed(1).padStart(7) : "     --"} dB`;
    if (prev && Number.isFinite(lvl) && Number.isFinite(prev.audio?.db)) {
      const measured = lvl - prev.audio.db;
      const predicted = 20 * Math.log10((r.result?.set || 1) / (prev.result?.set || 1));
      errs.push(measured - predicted);
      line += `   delta ${measured.toFixed(2).padStart(7)} dB   predicted ${predicted.toFixed(2).padStart(7)} dB   error ${(measured - predicted).toFixed(2).padStart(6)} dB`;
    }
    console.log(line);
  }
  if (errs.length) {
    const sorted = [...errs].sort((a, b) => a - b);
    console.log(`  ${errs.length} rung transitions, error median ${sorted[Math.floor(sorted.length / 2)].toFixed(2)} dB, spread ${sorted[0].toFixed(2)} .. ${sorted[sorted.length - 1].toFixed(2)} dB`);
  }
}

const vs = rows.map((r) => r.volumeStep).filter((v) => v && v.predictedDb !== null);
if (vs.length) {
  console.log("");
  console.log("volume steps (channel 3 straddle, 400ms either side of the click):");
  for (const v of vs) {
    console.log(`  ${String(v.from).padStart(3)} -> ${String(v.to).padStart(3)}   measured ${v.measuredDb.toFixed(2).padStart(7)} dB   linear-gain prediction ${v.predictedDb.toFixed(2).padStart(7)} dB   error ${(v.measuredDb - v.predictedDb).toFixed(2).padStart(6)} dB`);
  }
  const errs = vs.map((v) => v.measuredDb - v.predictedDb).sort((a, b) => a - b);
  const med = errs[Math.floor(errs.length / 2)];
  console.log(`  ${vs.length} steps, error median ${med.toFixed(2)} dB, spread ${errs[0].toFixed(2)} .. ${errs[errs.length - 1].toFixed(2)} dB`);
  console.log(`  every step's sign matches the command: ${vs.every((v) => Math.sign(v.measuredDb) === Math.sign(v.predictedDb)) ? "yes" : "NO"}`);
}

console.log("");
for (const r of rows) console.log(JSON.stringify(r));
fs.writeFileSync(path.join(DIR, "verdict.json"), JSON.stringify({ startedAt: t0, audio, rows }, null, 1));
