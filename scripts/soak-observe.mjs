// soak-observe.mjs — watch a real playback session for an hour and be able to
// say afterwards what was true, minute by minute (aria.fm-0fdd).
//
// Usage:
//   node scripts/soak-observe.mjs <outdir> [--minutes=62] [--origin=http://127.0.0.1:34115]
//                                          [--rms=<path to the live rms jsonl>]
//
// Needs a running aria-server with a live signed-in session and the live lock
// held by whoever invoked it. scripts/soak-run.sh is that caller.
//
// WHAT THIS IS FOR, AND WHY IT IS NOT transport-observe.mjs WITH A BIGGER
// NUMBER. C-1's rig (aria.fm-e45f) drives six commands in two minutes and
// asks whether each produced the right change. aria.fm-2ve is the opposite
// shape: nothing is commanded, everything is supposed to keep working, and
// the failure is that after about thirty minutes it silently does not —
// librespot-ffi swallowing PlayerEvent::Stopped/Unavailable/EndOfTrack so
// nothing surfaces and nothing recovers. The question is not "did the command
// land" but "is it STILL true", asked continuously, for longer than the bug
// takes to appear.
//
// THE TRAP THIS RUN IS MOST EXPOSED TO. A soak that sits for an hour and
// reports "no problem" is indistinguishable, from the outside, from a soak
// whose checks were never wired up. There is no failing assertion to notice
// the absence of. Three things are done about that, and they are the design:
//
//   1. THE INSTRUMENT IS TESTED SEPARATELY FROM THE RUN. Every judgement is
//      made by scripts/soak-analyze.mjs, whose every check has a red test in
//      scripts/soak-analyze.test.mjs that breaks a synthetic run in the exact
//      way that check exists to catch. A check nobody has seen fail is not
//      evidence.
//   2. THE RUN CARRIES ITS OWN NEGATIVE CONTROL, TWICE. Before the body and
//      again after it, the app is made to silence its own pipeline with
//      SetVolume(0) — the same control aria.fm-e45f used, for the same
//      reason. The one at the END is the load-bearing one: it is what
//      distinguishes "the audio channel heard sixty minutes of music" from
//      "the audio channel died at minute three and nothing noticed". An hour
//      of quiet evidence is worth nothing without it.
//   3. NO READING IS REPORTED THAT CANNOT BE VOUCHED FOR. The live log goes
//      through scripts/outage-view.mjs, which exists because aria.fm-tebo's
//      harness printed `playing=true` for 152 seconds in which no frame
//      arrived — it echoed the last thing it heard, which is what the
//      now-playing bar was doing and what the run was supposed to catch. Past
//      the freshness window a reading here is withheld, not repeated.
//
// WHY SCREENSHOTS AND NOT A VIDEO. C-1's artifact is a screen recording,
// which is right for two minutes. An hour of 1280x800 video is a large file
// that Playwright assembles at context close — i.e. the one moment where
// losing it costs the whole run, and the moment aria.fm-tebo's run 2 already
// lost eight minutes of lock to. Stills every 30 seconds, plus a still at
// every incident and every phase edge, are reviewable, cheap, and survive a
// crash because they are on disk the instant they are taken. The on-screen
// clock overlay is kept, so any still still names its own row in the log.
//
// WHY THE BODY ISSUES NO COMMANDS. The bug is about playback left alone.
// Poking the transport every few minutes would keep waking paths that the
// bug may depend on being idle, and would make "it stopped" ambiguous between
// the app and the harness. Between the two controls, this process only reads.
import { chromium } from "../frontend/node_modules/playwright/index.mjs";
import fs from "node:fs";
import path from "node:path";
import { playbackView, renderPlayback, STALE_AFTER_MS } from "./outage-view.mjs";
import { SILENT_DB, SILENCE_INCIDENT_MS } from "./soak-analyze.mjs";

const arg = (k, d) => {
  const a = process.argv.find((x) => x.startsWith(`--${k}=`));
  return a ? a.split("=")[1] : d;
};
const OUTDIR = process.argv[2] || "soak";
const MINUTES = Number(arg("minutes", 62));
const ORIGIN = arg("origin", "http://127.0.0.1:34115");
const RMS_LIVE = arg("rms", path.join(OUTDIR, "rms-live.jsonl"));
const SAMPLE_MS = 500;
const SHOT_EVERY_MS = 30000;
const DRAIN_MS = 2000;
/** How long the live RMS stream may go without a new window before the audio channel is UNKNOWN rather than silent. */
const AUDIO_STALE_MS = 3000;

fs.mkdirSync(OUTDIR, { recursive: true });
fs.mkdirSync(path.join(OUTDIR, "frames"), { recursive: true });

const eventsFd = fs.openSync(path.join(OUTDIR, "events.jsonl"), "a");
const logFd = fs.openSync(path.join(OUTDIR, "soak-log.jsonl"), "a");
const incidentsFd = fs.openSync(path.join(OUTDIR, "incidents.jsonl"), "a");
const appendJson = (fd, obj) => fs.writeSync(fd, JSON.stringify(obj) + "\n");

const note = (s) => console.log(`[${new Date().toISOString().slice(11, 19)}] ${s}`);
const START = Date.now();
const phases = [];
let currentPhase = null;
const state = { error: null, exitCode: 0, shots: 0, frames: 0, samples: 0, incidents: 0 };

/** run.json is rewritten at every phase edge, so a run killed at minute 55 still describes itself. */
const writeRun = (extra = {}) => {
  const p = phases.map((x) => ({ ...x }));
  if (currentPhase) p.push({ ...currentPhase, to: Date.now(), open: true });
  fs.writeFileSync(path.join(OUTDIR, "run.json"), JSON.stringify({
    startedAt: START, endedAt: Date.now(), minutes: MINUTES, origin: ORIGIN,
    sampleMs: SAMPLE_MS, staleAfterMs: STALE_AFTER_MS, silentDb: SILENT_DB,
    silenceIncidentMs: SILENCE_INCIDENT_MS, phases: p, ...state, ...extra,
  }, null, 1));
};
const beginPhase = (name) => {
  if (currentPhase) { currentPhase.to = Date.now(); phases.push(currentPhase); }
  currentPhase = { name, from: Date.now(), to: null };
  note(`== phase ${name}`);
  writeRun();
};

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } });
const page = await ctx.newPage();
page.on("console", (m) => {
  if (m.type() === "error") appendJson(eventsFd, { k: "console", t: Date.now(), text: m.text().slice(0, 300) });
});
page.on("pageerror", (e) => appendJson(eventsFd, { k: "pageerror", t: Date.now(), text: String(e).slice(0, 300) }));
page.on("crash", () => { appendJson(eventsFd, { k: "pagecrash", t: Date.now() }); note("PAGE CRASHED"); });

await page.addInitScript(({ sampleMs }) => {
  // Buffers the driver drains and empties every couple of seconds. An hour of
  // frames and samples held in the page would be tens of megabytes of live
  // objects inside the thing being observed.
  window.__frames = [];
  window.__samples = [];
  window.__wsEvents = [];
  window.__step = "boot";

  const OrigWS = window.WebSocket;
  const Patched = function (...a) {
    const ws = new OrigWS(...a);
    window.__wsEvents.push({ t: Date.now(), kind: "open-attempt", url: String(a[0]) });
    ws.addEventListener("close", (e) => window.__wsEvents.push({ t: Date.now(), kind: "close", code: e.code }));
    ws.addEventListener("error", () => window.__wsEvents.push({ t: Date.now(), kind: "error" }));
    ws.addEventListener("message", (ev) => {
      try {
        const f = JSON.parse(ev.data);
        if (f && typeof f.event === "string") window.__frames.push({ t: Date.now(), event: f.event, data: f.data });
      } catch {}
    });
    return ws;
  };
  Patched.prototype = OrigWS.prototype;
  window.WebSocket = Patched;

  const readBar = () => {
    const footer = document.querySelector("footer");
    if (!footer) return null;
    const btn = footer.querySelector('[aria-label="Pause"],[aria-label="Resume"]');
    const seek = footer.querySelector('input[aria-label="Seek"]');
    const vols = [...footer.querySelectorAll('input[aria-label="Volume"]')];
    return {
      barText: (footer.innerText || "").replace(/\n+/g, " | ").trim(),
      playLabel: btn ? btn.getAttribute("aria-label") : null,
      seekValue: seek ? Number(seek.value) : null,
      seekMax: seek ? Number(seek.max) : null,
      volume: vols.length ? Number(vols[vols.length - 1].value) : null,
      signInScreen: /sign in with spotify/i.test(document.body.innerText || ""),
    };
  };
  window.__readBar = readBar;
  setInterval(() => { const b = readBar(); if (b) window.__samples.push({ t: Date.now(), step: window.__step, ...b }); }, sampleMs);

  const mk = () => {
    if (document.getElementById("__soakclock")) return;
    const d = document.createElement("div");
    d.id = "__soakclock";
    d.style.cssText = ["position:fixed", "top:0", "right:0", "z-index:2147483647", "pointer-events:none",
      "font:12px/1.45 monospace", "background:rgba(0,0,0,.82)", "color:#0f0", "padding:4px 8px",
      "white-space:pre", "text-align:right", "border-bottom-left-radius:6px"].join(";");
    document.documentElement.appendChild(d);
    setInterval(() => {
      const now = Date.now();
      d.textContent = `soak aria.fm-0fdd\n${new Date(now).toISOString()}\nepoch_ms ${now}\nphase ${window.__step}`;
    }, 50);
  };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", mk);
  else mk();
}, { sampleMs: SAMPLE_MS });

const setStep = (s) => page.evaluate((v) => { window.__step = v; }, s).catch(() => {});

// --- the running record -----------------------------------------------------
/** Kept in the driver so the live checks have something to look at; the file is the record. */
const recent = { frames: [], samples: [] };
const keepRecent = (arr, cutoffMs) => { const c = Date.now() - cutoffMs; while (arr.length && arr[0].t < c) arr.shift(); };

async function drain() {
  let d;
  try {
    d = await page.evaluate(() => {
      const f = window.__frames, s = window.__samples, w = window.__wsEvents;
      window.__frames = []; window.__samples = []; window.__wsEvents = [];
      return { frames: f, samples: s, ws: w };
    });
  } catch (e) { appendJson(eventsFd, { k: "drain-failed", t: Date.now(), text: String(e).slice(0, 200) }); return; }
  for (const f of d.frames) appendJson(eventsFd, { k: "frame", ...f });
  for (const s of d.samples) appendJson(eventsFd, { k: "sample", ...s });
  for (const w of d.ws) appendJson(eventsFd, { k: "ws", ...w });
  state.frames += d.frames.length; state.samples += d.samples.length;
  recent.frames.push(...d.frames); recent.samples.push(...d.samples);
  keepRecent(recent.frames, 120000); keepRecent(recent.samples, 120000);
}

// --- channel 3, read live ---------------------------------------------------
let rmsOffset = 0, rmsCarry = "";
const rmsRecent = [];
function readRms() {
  let st;
  try { st = fs.statSync(RMS_LIVE); } catch { return; }
  if (st.size <= rmsOffset) return;
  const fd = fs.openSync(RMS_LIVE, "r");
  const buf = Buffer.alloc(st.size - rmsOffset);
  fs.readSync(fd, buf, 0, buf.length, rmsOffset);
  fs.closeSync(fd);
  rmsOffset = st.size;
  const text = rmsCarry + buf.toString("utf8");
  const lines = text.split("\n");
  rmsCarry = lines.pop() ?? "";
  for (const l of lines) {
    if (!l) continue;
    try {
      const o = JSON.parse(l);
      rmsRecent.push({ t: o.t, db: o.db === null ? -Infinity : o.db });
    } catch {}
  }
  keepRecent(rmsRecent, 180000);
}

/**
 * What the audio channel can say about now.
 *
 * Three outcomes, and keeping them apart is the whole point: AUDIBLE, SILENT,
 * and UNKNOWN. A recorder that has stopped producing windows looks exactly
 * like an app that has stopped producing sound if you only ask "were any of
 * the last N windows loud". It is UNKNOWN, and it is reported as such.
 */
function audioView(now) {
  const last = rmsRecent[rmsRecent.length - 1];
  if (!last) return { state: "UNKNOWN", why: "no RMS windows yet", ageMs: null };
  const ageMs = now - last.t;
  if (ageMs > AUDIO_STALE_MS) return { state: "UNKNOWN", why: `last RMS window ${(ageMs / 1000).toFixed(1)}s ago — the recorder, not the app, went quiet`, ageMs };
  // The longest contiguous run of silence ending at the newest window.
  let silentMs = 0;
  for (let i = rmsRecent.length - 1; i >= 0; i--) {
    if (rmsRecent[i].db > SILENT_DB) break;
    silentMs = last.t + 100 - rmsRecent[i].t;
  }
  const window = rmsRecent.filter((r) => r.t >= now - 10000);
  const audible = window.filter((r) => r.db > SILENT_DB).length;
  return { state: silentMs > 0 ? "SILENT" : "AUDIBLE", silentMs, ageMs, audible, of: window.length,
    peak: window.length ? Math.max(...window.map((r) => (Number.isFinite(r.db) ? r.db : -Infinity))) : null };
}

// --- incidents --------------------------------------------------------------
let openIncident = null;
async function checkIncident(now) {
  const pb = playbackView(recent.frames, now);
  const av = audioView(now);
  const claimsPlaying = pb.known && pb.isPlaying === true;
  const reallySilent = av.state === "SILENT" && av.silentMs >= SILENCE_INCIDENT_MS;
  if (claimsPlaying && reallySilent) {
    if (!openIncident) {
      openIncident = { at: now - av.silentMs, kind: "silent-while-claiming-playing", detectedAt: now };
      state.incidents++;
      note(`!! INCIDENT ${state.incidents}: ${(av.silentMs / 1000).toFixed(1)}s of silence while playback:state says is_playing`);
      const shot = await shoot(`incident-${state.incidents}`);
      appendJson(incidentsFd, { ...openIncident, playback: pb, audio: av, shot,
        lastTrack: recent.frames.filter((f) => f.event === "playback:state").pop()?.data?.item?.name ?? null,
        framesLast60s: countEvents(recent.frames.filter((f) => f.t > now - 60000)) });
      writeRun();
    }
  } else if (openIncident && av.state === "AUDIBLE") {
    note(`   incident ${state.incidents} ended after ${((now - openIncident.at) / 1000).toFixed(1)}s — audio is back`);
    appendJson(incidentsFd, { ...openIncident, endedAt: now, durationMs: now - openIncident.at, resolution: "audio returned" });
    openIncident = null;
  }
  return { pb, av };
}
const countEvents = (fs_) => { const c = {}; for (const f of fs_) c[f.event] = (c[f.event] || 0) + 1; return c; };

async function shoot(tag) {
  const name = `${String(Math.round((Date.now() - START) / 1000)).padStart(5, "0")}s-${tag}.png`;
  try { await page.screenshot({ path: path.join(OUTDIR, "frames", name) }); state.shots++; return name; }
  catch (e) { appendJson(eventsFd, { k: "shot-failed", t: Date.now(), tag, text: String(e).slice(0, 200) }); return null; }
}

// Volume is a React-controlled range; the native setter plus a dispatched
// input event is the standard way in (same as transport-observe.mjs). Used
// only by the two controls, never in the body.
const setVolume = (value) => page.evaluate((v) => {
  const els = [...document.querySelectorAll('footer input[aria-label="Volume"]')];
  const el = els[els.length - 1];
  if (!el) return { error: "no volume input" };
  Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set.call(el, String(v));
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
  return { set: v, now: Number(el.value) };
}, value);

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/**
 * The negative control: the app silences its own pipeline through a code path
 * it ships, and channel 3 must see it. Run before the body and again after.
 *
 * Returns what the audio channel read during the muted window and after the
 * restore. A control that does NOT go silent means the recorder is not
 * listening to this app, and every quiet minute between the two controls is
 * worth nothing.
 */
async function negativeControl(tag, restoreTo) {
  await setStep(`control-${tag}`);
  const t0 = Date.now();
  await setVolume(0);
  await sleep(8000);
  readRms();
  const muted = rmsRecent.filter((r) => r.t > t0 + 2000 && r.t < Date.now());
  const shot = await shoot(`control-${tag}-muted`);
  const t1 = Date.now();
  await setVolume(restoreTo);
  await sleep(6000);
  readRms();
  const restored = rmsRecent.filter((r) => r.t > t1 + 1500);
  const result = {
    tag, mutedAt: t0, restoredAt: t1, shot,
    mutedWindows: muted.length,
    mutedAudible: muted.filter((r) => r.db > SILENT_DB).length,
    restoredWindows: restored.length,
    restoredAudible: restored.filter((r) => r.db > SILENT_DB).length,
  };
  result.pass = result.mutedWindows > 20 && result.mutedAudible === 0 &&
                result.restoredWindows > 20 && result.restoredAudible > result.restoredWindows * 0.5;
  note(`   control ${tag}: muted ${result.mutedAudible}/${result.mutedWindows} audible, restored ${result.restoredAudible}/${result.restoredWindows} audible -> ${result.pass ? "PASS" : "FAIL"}`);
  appendJson(logFd, { k: "control", t: Date.now(), ...result });
  return result;
}

// ---------------------------------------------------------------------------
// The run.
// ---------------------------------------------------------------------------
let controls = {};
try {
  beginPhase("boot");
  await setStep("boot");
  note(`origin ${ORIGIN}  minutes ${MINUTES}  out ${OUTDIR}`);
  await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
  await sleep(9000);
  const boot = await page.evaluate(() => window.__readBar());
  note(`boot bar: ${JSON.stringify(boot)}`);
  if (!boot) throw new Error("no now-playing bar on screen");
  if (boot.signInScreen) throw new Error("SIGNED OUT — a soak needs a live session; refusing to record a sign-in screen");
  const volumeAtStart = boot.volume ?? 64;
  await shoot("boot");

  // SEED. Not part of what is measured — it is how a session gets something
  // to play. The same call transport-observe.mjs uses.
  beginPhase("seed");
  await setStep("seed");
  const seed = await page.evaluate(async () => {
    const r = await fetch("/api/ShuffleLibrary", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" });
    return { status: r.status, body: (await r.text()).slice(0, 200) };
  });
  note(`seed: ${JSON.stringify(seed)}`);
  let playing = false;
  for (let i = 0; i < 60; i++) {
    await sleep(1000); await drain(); readRms();
    const f = recent.frames.filter((x) => x.event === "playback:state").pop();
    if (f?.data?.is_playing) { playing = true; note(`playing: ${f.data.item?.name ?? "?"} @ ${f.data.progress_ms}ms`); break; }
  }
  if (!playing) throw new Error("NOT PLAYING after 60s — refusing to soak a session that never started");

  // Level the gain before the body so the whole hour is at one volume and a
  // level change later cannot be mistaken for the app getting quieter.
  await setVolume(100);
  await sleep(4000);

  // CONTROL, OPEN. Proves the audio channel is measuring this app before the
  // body begins.
  beginPhase("control-open");
  await drain(); readRms();
  controls.open = await negativeControl("open", 100);
  if (!controls.open.pass) throw new Error("opening negative control FAILED — the PCM capture is not measuring this app, so an hour of it would prove nothing");

  // THE BODY. No commands. Only observation.
  beginPhase("soak");
  await setStep("soak");
  const bodyStart = Date.now();
  const bodyEnd = bodyStart + MINUTES * 60000;
  let lastShot = 0, lastLog = 0;
  while (Date.now() < bodyEnd) {
    await sleep(DRAIN_MS);
    const now = Date.now();
    await drain();
    readRms();
    const { pb, av } = await checkIncident(now);
    if (now - lastShot >= SHOT_EVERY_MS) { lastShot = now; await shoot("soak"); }
    if (now - lastLog >= 30000) {
      lastLog = now;
      const el = (now - bodyStart) / 60000;
      const last = recent.frames.filter((f) => f.event === "playback:state").pop();
      const track = pb.known ? (last?.data?.item?.name ?? "?") : "(withheld: state is stale)";
      const line = {
        k: "tick", t: now, elapsedMin: Number(el.toFixed(2)),
        playback: renderPlayback(pb),
        audio: av.state === "UNKNOWN" ? `audio=UNKNOWN (${av.why})`
             : `audio=${av.state} ${av.audible}/${av.of} windows audible in 10s, peak ${Number.isFinite(av.peak) ? av.peak.toFixed(1) : "-inf"} dB`,
        track, progressMs: pb.known ? (last?.data?.progress_ms ?? null) : null,
        events60s: countEvents(recent.frames.filter((f) => f.t > now - 60000)),
        incidents: state.incidents,
      };
      appendJson(logFd, line);
      note(`${el.toFixed(1)}min  ${line.playback}  ${line.audio}  track=${track}`);
      writeRun();
    }
  }
  await shoot("soak-end");

  // CONTROL, CLOSE. The load-bearing one. If the recorder had died at minute
  // three, everything above would look exactly the same and this is what says
  // so.
  beginPhase("control-close");
  await drain(); readRms();
  controls.close = await negativeControl("close", volumeAtStart);
  await shoot("control-close-restored");

  beginPhase("done");
  await setStep("done");
  await sleep(3000);
  await drain(); readRms();
} catch (e) {
  state.error = String(e?.stack ?? e).slice(0, 2000);
  state.exitCode = 4;
  note(`FATAL: ${state.error.split("\n")[0]}`);
  try { await shoot("fatal"); } catch {}
} finally {
  try { await drain(); } catch {}
  if (currentPhase) { currentPhase.to = Date.now(); phases.push(currentPhase); currentPhase = null; }
  writeRun({ controls });
  fs.closeSync(eventsFd); fs.closeSync(logFd); fs.closeSync(incidentsFd);
  note(`frames ${state.frames}  samples ${state.samples}  shots ${state.shots}  incidents ${state.incidents}`);
  // Nothing after this line can change a result, and aria.fm-tebo's run 2 sat
  // in browser.close() for eight minutes holding the lock.
  await Promise.race([ctx.close().catch(() => {}), sleep(10000)]);
  await Promise.race([browser.close().catch(() => {}), sleep(10000)]);
  process.exit(state.exitCode);
}
