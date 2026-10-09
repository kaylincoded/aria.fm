#!/usr/bin/env node
// soak-verify.mjs — read a soak artifact back and say, in one screen, what it
// covered and what it did not (aria.fm-0fdd).
//
//   node scripts/soak-verify.mjs <outdir>
//
// The judgements live in scripts/soak-analyze.mjs. This adds three things
// that need the files themselves:
//
//   * The two recorders cross-checked: audio.wav (ffmpeg, after the run) and
//     rms-live.jsonl (scripts/soak-rms.mjs, a separate parec). If they
//     disagree, the verdict says so instead of picking one.
//   * The opening and closing negative controls, read back as first-class
//     results.
//   * Where an event was swallowed (aria.fm-2ve). The Go side logs each FFI
//     event it receives (`librespot event: <name>`) before emitting it: in
//     app.log but not on the wire means lost above the FFI boundary; absent
//     from both means it never crossed it.
import fs from "node:fs";
import path from "node:path";
import { analyze, SILENT_DB, STATUSES, NAMED_EVENTS } from "./soak-analyze.mjs";

const DIR = process.argv[2];
if (!DIR) { console.error("usage: soak-verify.mjs <outdir>"); process.exit(2); }
const p = (f) => path.join(DIR, f);
const readJson = (f, d = null) => { try { return JSON.parse(fs.readFileSync(p(f), "utf8")); } catch { return d; } };
const readText = (f, d = "") => { try { return fs.readFileSync(p(f), "utf8"); } catch { return d; } };

// --- the record -------------------------------------------------------------
const run = readJson("run.json");
if (!run) { console.error(`no run.json in ${DIR} — the soak never got far enough to describe itself`); process.exit(2); }
const audio = readJson("audio.json", {});
const audioEnd = readJson("audio-end.json", {});

const frames = [], samples = [], wsEvents = [], other = [];
for (const line of readText("events.jsonl").split("\n")) {
  if (!line) continue;
  let o; try { o = JSON.parse(line); } catch { continue; }
  if (o.k === "frame") frames.push(o);
  else if (o.k === "sample") samples.push(o);
  else if (o.k === "ws") wsEvents.push(o);
  else other.push(o);
}

/** rms.txt is ffmpeg's ametadata dump — the same format the C-1 rig produces. */
function parseRmsText(text, t0) {
  const out = [];
  let t = null;
  for (const l of text.split("\n")) {
    const m = l.match(/pts_time:([\d.]+)/);
    if (m) { t = Number(m[1]); continue; }
    const v = l.match(/RMS_level=(-?[\d.]+|-inf)/);
    if (v && t !== null) { out.push({ t: t0 + t * 1000, db: v[1] === "-inf" ? -Infinity : Number(v[1]) }); t = null; }
  }
  return out;
}
const rmsWav = parseRmsText(readText("rms.txt"), audio.audioStartedAtMs ?? run.startedAt);
const rmsLive = readText("rms-live.jsonl").split("\n").filter(Boolean).map((l) => {
  try { const o = JSON.parse(l); return { t: o.t, db: o.db === null ? -Infinity : o.db }; } catch { return null; }
}).filter(Boolean);

// The wav is authoritative because anyone can re-reduce it. The live stream
// is the fallback, and is always cross-checked.
const rms = rmsWav.length ? rmsWav : rmsLive;
const rmsSource = rmsWav.length ? "audio.wav via ffmpeg (authoritative)" : "rms-live.jsonl (the wav is missing — FALLBACK)";

// --- the verdict ------------------------------------------------------------
const soakPhase = (run.phases || []).find((x) => x.name === "soak");
const result = analyze({
  frames, samples, rms,
  startedAt: run.startedAt, endedAt: run.endedAt,
  phases: run.phases, requiredMinutes: Number(process.env.SOAK_REQUIRED_MINUTES ?? 60),
});

// --- cross-check: two recorders, one monitor --------------------------------
function crossCheck(a, b) {
  if (!a.length || !b.length) return { ok: false, why: "one of the two recorders produced nothing", n: 0 };
  const idx = new Map();
  for (const r of b) idx.set(Math.round(r.t / 100), r.db);
  let n = 0, agree = 0, bothSilent = 0, disagree = [];
  for (const r of a) {
    const o = idx.get(Math.round(r.t / 100));
    if (o === undefined) continue;
    n++;
    const aS = !(r.db > SILENT_DB), bS = !(o > SILENT_DB);
    if (aS && bS) { bothSilent++; agree++; continue; }
    if (aS !== bS) { if (disagree.length < 5) disagree.push({ t: r.t, wav: r.db, live: o }); continue; }
    if (Math.abs(r.db - o) < 6) agree++;
    else if (disagree.length < 5) disagree.push({ t: r.t, wav: r.db, live: o });
  }
  const ratio = n ? agree / n : 0;
  return { ok: n > 100 && ratio > 0.95, n, agree, ratio, bothSilent, disagree };
}
const xc = crossCheck(rmsWav, rmsLive);

// --- where an event was swallowed, if one was --------------------------------
const appLog = readText("app.log");
const appLogEvents = [];
for (const l of appLog.split("\n")) {
  const m = l.match(/^(\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2})?\s*librespot event: ([a-z:-]+)/);
  if (m) appLogEvents.push({ when: m[1] ?? null, event: m[2] });
}
const onWire = {}, inGo = {};
for (const n of NAMED_EVENTS) {
  onWire[n] = frames.filter((f) => f.event === n).length;
  inGo[n] = appLogEvents.filter((e) => e.event === n).length;
}
const freezes = (appLog.match(/freezing as paused \(aria\.fm-2ve\)/g) || []).length;

// --- print -------------------------------------------------------------------
const pad = (s, n) => String(s).padEnd(n);
const mark = { pass: "PASS", fail: "FAIL", inconclusive: "INCONCLUSIVE", "not-exercised": "NOT EXERCISED" };
const body = result.body;
const mins = (ms) => `${(ms / 60000).toFixed(1)} min`;

console.log(`soak ${DIR}`);
console.log(`run ${new Date(run.startedAt).toISOString()} .. ${new Date(run.endedAt).toISOString()}  (${mins(run.endedAt - run.startedAt)} wall)`);
console.log(`body "soak" ${soakPhase ? `${new Date(body.from).toISOString()} .. ${new Date(body.to).toISOString()} (${mins(body.to - body.from)})` : "(no soak phase — the run did not reach the body)"}`);
console.log(`audio via ${audio.sink ?? "?"} from ${audio.streamBinary ?? "?"}, RMS from ${rmsSource}`);
console.log(`frames ${frames.length}  dom samples ${samples.length}  rms(wav) ${rmsWav.length}  rms(live) ${rmsLive.length}  stills ${run.shots ?? "?"}`);
if (run.error) console.log(`RUN ERROR: ${run.error.split("\n")[0]}`);
console.log("");

console.log("checks");
for (const c of result.checks) {
  console.log(`  ${pad(mark[c.status], 14)} ${pad(c.id, 24)} ${c.name}`);
  console.log(`                 ${" ".repeat(24)} ${c.detail}`);
}
console.log("");

// The controls decide whether the checks above are about anything.
console.log("negative controls — the app silencing its own pipeline with SetVolume(0)");
const controls = run.controls || {};
for (const tag of ["open", "close"]) {
  const c = controls[tag];
  if (!c) { console.log(`  ${pad(tag, 6)} NOT RUN — without it, nothing here is vouched for at that end of the run`); continue; }
  console.log(`  ${pad(tag, 6)} ${c.pass ? "PASS" : "FAIL"}  muted: ${c.mutedAudible}/${c.mutedWindows} windows audible   restored: ${c.restoredAudible}/${c.restoredWindows} audible   ${new Date(c.mutedAt).toISOString()}`);
}
const controlsOk = !!(controls.open?.pass && controls.close?.pass);
console.log(`  VERDICT: the PCM channel was measuring this app ${controlsOk ? "at BOTH ends of the run" : "— NOT ESTABLISHED at both ends"}`);
console.log("");

console.log("the two recorders, cross-checked (independently built, same monitor)");
if (xc.why) console.log(`  CANNOT COMPARE — ${xc.why} (wav ${rmsWav.length} windows, live ${rmsLive.length})`);
else console.log(`  ${xc.ok ? "AGREE" : "DISAGREE"}  ${xc.agree}/${xc.n} aligned 100ms windows agree on audible-vs-silent and within 6 dB (${(xc.ratio * 100).toFixed(1)}%)`);
if (xc.disagree?.length) for (const d of xc.disagree) console.log(`    ${new Date(d.t).toISOString()}  wav ${d.wav} dB  live ${d.live} dB`);
console.log("");

console.log("the three events aria.fm-2ve says librespot-ffi swallows");
console.log(`  ${pad("event", 24)} ${pad("in app.log (Go got it)", 24)} on the websocket (frontend got it)`);
for (const n of NAMED_EVENTS) console.log(`  ${pad(n, 24)} ${pad(inGo[n], 24)} ${onWire[n]}`);
console.log(`  freezePlayback fired ${freezes} time(s) (app.go logs "freezing as paused (aria.fm-2ve)")`);
console.log(`  track changes observed in playback:state: ${result.trackChanges}; player:end-of-track on the wire: ${result.endOfTrackCount}`);
console.log("");

console.log("every websocket topic seen");
for (const [k, v] of Object.entries(result.ledger.counts).sort((a, b) => b[1] - a[1])) console.log(`  ${pad(k, 30)} ${v}`);
console.log("");
console.log(`tracks played: ${result.tracks.length}`);
for (const t of result.tracks) console.log(`  ${new Date(t.t).toISOString()}  ${t.name}`);
console.log("");

const wsTrouble = wsEvents.filter((w) => w.kind !== "open-attempt");
if (wsTrouble.length) { console.log(`websocket trouble: ${wsTrouble.length} close/error event(s)`); for (const w of wsTrouble.slice(0, 10)) console.log(`  ${new Date(w.t).toISOString()} ${w.kind} ${w.code ?? ""}`); console.log(""); }
if (audioEnd.sinkInputAtEnd && audioEnd.sinkInputAtEnd !== audioEnd.expected) {
  console.log(`WARNING: the captured stream left ${audioEnd.expected} for ${audioEnd.sinkInputAtEnd} before the end — silence after that point is the route, not the app\n`);
}

// Fold in what analyze() cannot see: the controls and the cross-check.
let verdict = result.verdict;
const extra = [];
if (!controlsOk) { verdict = verdict === STATUSES.FAIL ? verdict : STATUSES.INCONCLUSIVE; extra.push("the negative controls did not pass at both ends"); }
if (!xc.ok) { verdict = verdict === STATUSES.FAIL ? verdict : STATUSES.INCONCLUSIVE; extra.push(xc.why ? `the recorders could not be compared (${xc.why})` : "the two recorders do not agree"); }

console.log(`VERDICT: ${mark[verdict]}${extra.length ? ` — ${extra.join("; ")}` : ""}`);
console.log(`asserted playback under all three channels: ${result.assertedMinutes} min (required ${result.requiredMinutes})`);
if (result.checks.find((c) => c.id === "C6-recovery")?.status === STATUSES.NOT_EXERCISED) {
  console.log("NOTE: nothing stopped during this run. That is coverage, not a verdict on aria.fm-2ve:");
  console.log("      an intermittent bug that did not appear in one hour has not been disproven.");
}

fs.writeFileSync(p("verdict.json"), JSON.stringify({
  dir: DIR, verdict, extra, run: { startedAt: run.startedAt, endedAt: run.endedAt, error: run.error ?? null },
  rmsSource, crossCheck: xc, controls, controlsOk, namedEvents: { inGo, onWire }, freezes, result,
}, null, 1));
console.log(`\nwrote ${p("verdict.json")}`);
process.exit(verdict === STATUSES.FAIL ? 1 : 0);
