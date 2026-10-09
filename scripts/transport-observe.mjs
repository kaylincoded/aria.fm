// transport-observe.mjs — drive the playback transport against a LIVE
// librespot session and record three independent channels of what happened
// (contract C-1, aria.fm-e45f).
//
// Usage:
//   node scripts/transport-observe.mjs <outdir> [--dwell=8]
//
// Needs a running aria-server on 127.0.0.1:34115 with a signed-in session,
// and the live lock held by whoever invoked it (scripts/live-lock.sh).
//
// Unlike frontend/e2e/transport.spec.ts (fixture backend), this drives the
// real path: DOM -> /api -> app -> librespot FFI -> Spirc -> Spotify and back
// as a PlayerEvent into the bar.
//
// THE THREE CHANNELS:
//   1. The websocket frame log: what the backend believes.
//   2. The now-playing bar, sampled at 10 Hz, plus a screen recording: what
//      the user is shown. Alone it cannot tell a correct UI from a stale one.
//   3. The PCM leaving aria-server, captured by the caller
//      (scripts/transport-proof-run.sh) through a null sink the stream is
//      moved onto. Not `pw-record --target=<node>`, which silently records
//      the default source. scripts/audio-probe-selftest.sh proves the route.
//
// Channel 3 is not redundant with channel 1: cached audio keeps playing
// through a network blackout (docs/verification/aria.fm-a8t.md), so audio
// moving and the backend working are different claims. SetVolume is
// local-only (it scales samples; `volume:local` just echoes the request), so
// channel 3 is the only place the volume clause is observable.
//
// An on-screen overlay prints the same epoch ms the logs are stamped with, so
// the video and logs can be reviewed together. It reads no app state.
import { chromium } from "../frontend/node_modules/playwright/index.mjs";
import fs from "node:fs";
import path from "node:path";

const ORIGIN = "http://127.0.0.1:34115";
const OUTDIR = process.argv[2] || "transport-proof";
const DWELL = Number((process.argv.find((a) => a.startsWith("--dwell=")) || "--dwell=8").split("=")[1]) * 1000;
const note = (s) => console.log(`[${new Date().toISOString().slice(11, 23)}] ${s}`);

fs.mkdirSync(OUTDIR, { recursive: true });

const browser = await chromium.launch();
const ctx = await browser.newContext({
  viewport: { width: 1280, height: 800 },
  recordVideo: { dir: path.join(OUTDIR, "video"), size: { width: 1280, height: 800 } },
});
const page = await ctx.newPage();
page.on("console", (m) => {
  if (m.type() === "error" || m.type() === "warning") note(`console.${m.type()}: ${m.text().slice(0, 160)}`);
});

await page.addInitScript(() => {
  window.__frames = [];
  window.__step = "boot";
  const OrigWS = window.WebSocket;
  const Patched = function (...a) {
    const ws = new OrigWS(...a);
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

  // 10 Hz: the claim is "within one event round-trip", and the local Spirc
  // pause path is sub-50ms.
  window.__samples = [];
  const readBar = () => {
    const footer = document.querySelector("footer");
    if (!footer) return null;
    const btn = footer.querySelector('[aria-label="Pause"],[aria-label="Resume"]');
    const seek = footer.querySelector('input[aria-label="Seek"]');
    const vols = [...footer.querySelectorAll('input[aria-label="Volume"]')];
    return {
      // The whole bar, verbatim, alongside any classification.
      barText: (footer.innerText || "").replace(/\n+/g, " | ").trim(),
      playLabel: btn ? btn.getAttribute("aria-label") : null,
      seekValue: seek ? Number(seek.value) : null,
      seekMax: seek ? Number(seek.max) : null,
      seekDisabled: seek ? seek.disabled : null,
      volume: vols.length ? Number(vols[vols.length - 1].value) : null,
      signInScreen: /sign in with spotify/i.test(document.body.innerText || ""),
    };
  };
  window.__readBar = readBar;
  setInterval(() => {
    const b = readBar();
    if (b) window.__samples.push({ t: Date.now(), step: window.__step, ...b });
  }, 100);

  // On-screen clock, in the same units everything else is stamped in.
  const mk = () => {
    if (document.getElementById("__c1clock")) return;
    const d = document.createElement("div");
    d.id = "__c1clock";
    d.style.cssText = [
      "position:fixed", "top:0", "right:0", "z-index:2147483647",
      "pointer-events:none", "font:12px/1.45 monospace",
      "background:rgba(0,0,0,.82)", "color:#0f0", "padding:4px 8px",
      "white-space:pre", "text-align:right", "border-bottom-left-radius:6px",
    ].join(";");
    document.documentElement.appendChild(d);
    setInterval(() => {
      const now = Date.now();
      d.textContent = `C-1 aria.fm-e45f\n${new Date(now).toISOString()}\nepoch_ms ${now}\nstep ${window.__step}`;
    }, 50);
  };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", mk);
  else mk();
});

const setStep = async (s) => {
  await page.evaluate((v) => { window.__step = v; }, s);
  note(`== step ${s}`);
};

// Real clicks on the real controls; an /api fetch would skip half the path.
const clickBar = (label) => page.click(`footer [aria-label="${label}"]`, { timeout: 5000 });

// Volume is a React-controlled range: use the native setter plus a dispatched
// input event. Fine for volume, which has no drag semantics.
const setRange = (label, value) =>
  page.evaluate(({ label, value }) => {
    const els = [...document.querySelectorAll(`footer input[aria-label="${label}"]`)];
    const el = els[els.length - 1];
    if (!el) return { error: `no input ${label}` };
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(el, String(value));
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    return { set: value, now: Number(el.value), max: Number(el.max) };
  }, { label, value });

// Seek is NOT driven that way. Its value is the glide clock's position and
// commitSeek reads `el.value` on pointerup; with synthetic events React
// re-renders the value back in between, so the seek commits where the track
// already was. A real pointer sets the value from its position, so every
// read sees the same number.
const seekByPointer = async (frac) => {
  const loc = page.locator('footer input[aria-label="Seek"]').last();
  const box = await loc.boundingBox();
  if (!box) return { error: "seek input has no box" };
  const before = await page.evaluate(() => {
    const el = [...document.querySelectorAll('footer input[aria-label="Seek"]')].pop();
    return { value: Number(el.value), max: Number(el.max) };
  });
  const x = box.x + box.width * frac;
  const y = box.y + Math.max(1, box.height / 2);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.waitForTimeout(150);
  await page.mouse.up();
  const after = await page.evaluate(() => {
    const el = [...document.querySelectorAll('footer input[aria-label="Seek"]')].pop();
    return { value: Number(el.value), max: Number(el.max) };
  });
  // targetMs is what the control held at pointerup, i.e. what commitSeek sent.
  return { frac, box, beforeMs: before.value, targetMs: after.value, durationMs: after.max };
};

const steps = [];
const mark = async (name, action) => {
  await setStep(name);
  const before = await page.evaluate(() => ({ n: window.__frames.length, bar: window.__readBar() }));
  const at = Date.now();
  let result = null, error = null;
  try { result = await action(); } catch (e) { error = String(e).slice(0, 300); note(`  ACTION FAILED: ${error}`); }
  steps.push({ step: name, at, framesBefore: before.n, barBefore: before.bar, result, error });
  return at;
};

const dwell = (ms) => page.waitForTimeout(ms);

// Set once the bar has been read; the analyzer needs it as the baseline the
// first volume step is measured against.
let volumeAtStart = null;

const flush = async (phase) => {
  const d = await page.evaluate(() => ({ frames: window.__frames, samples: window.__samples }));
  fs.writeFileSync(path.join(OUTDIR, "events.json"), JSON.stringify(
    { phase, origin: ORIGIN, dwellMs: DWELL, startedAt: START, volumeAtStart, steps, ...d }, null, 1));
  return d;
};

const START = Date.now();
note(`start ${START} (${new Date(START).toISOString()})`);
await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
await page.waitForTimeout(9000);

const boot = await page.evaluate(() => window.__readBar());
note(`boot bar: ${JSON.stringify(boot)}`);
if (!boot) { note("no now-playing bar on screen — aborting"); await ctx.close(); await browser.close(); process.exit(2); }
if (boot.signInScreen) { note("SIGNED OUT — C-1 needs a live session; aborting rather than recording a sign-in screen"); await ctx.close(); await browser.close(); process.exit(2); }
volumeAtStart = boot.volume;
note(`volume at start: ${volumeAtStart}`);

// SEED: give the session something to transport. Not one of the commands
// under test.
await mark("seed-shuffle-library", () => page.evaluate(async () => {
  const r = await fetch("/api/ShuffleLibrary", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" });
  return { status: r.status, body: (await r.text()).slice(0, 200) };
}));

let playing = false;
for (let i = 0; i < 40; i++) {
  await page.waitForTimeout(1000);
  const f = await page.evaluate(() => (window.__frames || []).filter((x) => x.event === "playback:state").slice(-1)[0]);
  if (f?.data?.is_playing) { playing = true; note(`playing: ${f.data.item?.name ?? "?"} @ ${f.data.progress_ms}ms`); break; }
}
if (!playing) {
  note("NOT PLAYING after 40s — recording the failure and stopping");
  await flush("aborted-not-playing");
  await ctx.close(); await browser.close(); process.exit(3);
}
// Long enough for the audio capture to hold a clean loud-reference window
// before anything is asked of the transport.
await setStep("baseline-playing");
await dwell(DWELL + 4000);

// Known reference volume first, so the volume steps are the only thing that
// changes amplitude.
await mark("volume-100", () => setRange("Volume", 100));
await dwell(DWELL);

await mark("pause", () => clickBar("Pause"));
await dwell(DWELL);

await mark("play", () => clickBar("Resume"));
await dwell(DWELL);

await mark("next", () => clickBar("Next"));
await dwell(DWELL);

// Previous has two behaviors. A few seconds into a track Spotify restarts
// it; this press fires about DWELL seconds in, so a restart is correct.
await mark("previous", () => clickBar("Previous"));
await dwell(1200);

// This one fires ~1.2s after the restart, where the correct outcome is to
// move to the previous track. A longer wait would cross the restart threshold
// again and test the same half twice.
await mark("previous-early", () => clickBar("Previous"));
await dwell(DWELL);

await mark("seek", () => seekByPointer(0.62));
await dwell(DWELL);

// The falsifiable half of the volume clause: 100 -> 20 predicts -13.98 dB in
// channel 3. A UI-only or RPC-only check cannot see this.
await mark("volume-20", () => setRange("Volume", 20));
await dwell(DWELL);

await mark("volume-100-again", () => setRange("Volume", 100));
await dwell(DWELL);

// A ladder, because one step is not a measurement. applyGain is a linear
// scale on s16le (internal/audio/backend_alsa_linux.go), but the music's own
// dynamics put a single delta anywhere from -11 to -15 dB. More alternations
// give the analyzer a median and a spread.
for (const v of [20, 100, 20, 100]) {
  await mark(`ladder-${v}`, () => setRange("Volume", v));
  await dwell(2200);
}

// THE NEGATIVE CONTROL. SetVolume(0) zeroes applyGain while everything else
// (session, playback:state, bar, progress) still says playing: the app
// silencing its own pipeline through a shipped code path. Channel 3 must show
// digital silence here, or it is measuring something other than this app.
await mark("silence-control-volume-0", () => setRange("Volume", 0));
await dwell(7000);
await mark("silence-control-restore", () => setRange("Volume", 100));
await dwell(4000);

await mark("restore-volume", () => setRange("Volume", volumeAtStart ?? 64));
await dwell(2500);
// Leave the account and slider as we found them. The pause doubles as the
// closing silence window.
await mark("final-pause", () => page.evaluate(() => fetch("/api/Pause", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" }).then((r) => r.status).catch((e) => String(e))));
await dwell(6000);
await setStep("done");
await dwell(1500);

const d = await flush("complete");
const counts = {};
for (const f of d.frames) counts[f.event] = (counts[f.event] || 0) + 1;
note(`frames: ${JSON.stringify(counts)}`);
note(`samples: ${d.samples.length}`);

const video = await page.video();
await ctx.close();               // flushes the video file
const vpath = video ? await video.path() : null;
if (vpath) {
  const dest = path.join(OUTDIR, "transport.webm");
  fs.renameSync(vpath, dest);
  note(`video: ${dest} (${(fs.statSync(dest).size / 1e6).toFixed(1)} MB)`);
  fs.writeFileSync(path.join(OUTDIR, "video.json"), JSON.stringify({ path: "transport.webm", startedAt: START, endedAt: Date.now() }, null, 1));
}
// browser.close() can hang for minutes holding the lock; the recording is
// already on disk, so give it a deadline.
await Promise.race([browser.close().catch(() => {}), new Promise((r) => setTimeout(r, 10_000))]);
process.exit(0);
