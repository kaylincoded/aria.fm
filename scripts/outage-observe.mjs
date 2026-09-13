// outage-observe.mjs — drive a real connectivity outage against a running
// aria.fm and record what the frontend is actually told (aria.fm-tebo).
//
// Usage:
//   node scripts/outage-observe.mjs <out.json> [all|ap] [seconds] [--play]
//
// Needs a running aria-server on 127.0.0.1:34115 and the netcut sudoers rule
// (scripts/netcut.sudoers, aria.fm-n3vh). --play starts real playback first,
// which is what puts load on the librespot session: with the app idle, 120s of
// a blackholed access point went completely unremarked, because there was no
// traffic to fail.
//
// READINGS ARE AGE-STAMPED, and that is the whole lesson of the first run.
// This harness originally printed `playing=true` for all 152 seconds of an
// outage in which no frame arrived — it was echoing the last thing it had
// heard, which is exactly what the now-playing bar does and exactly what the
// run existed to catch. Every frame-derived value now goes through
// scripts/outage-view.mjs, which withholds a reading it cannot vouch for.
// See scripts/outage-view.test.mjs.
import { chromium } from "/home/kaylin/Projects/aria.fm/frontend/node_modules/playwright/index.mjs";
import { spawn } from "node:child_process";
import fs from "node:fs";

import { framesIn, onlyHeartbeats, playbackView, renderPlayback } from "./outage-view.mjs";

const ORIGIN = "http://127.0.0.1:34115";
const OUT = process.argv[2] || "outage.json";
const MODE = process.argv[3] || "all";
const SECS = process.argv[4] || "60";
const PLAY = process.argv.includes("--play");
const note = (s) => console.log(`[${new Date().toISOString().slice(11, 19)}] ${s}`);

const browser = await chromium.launch();
const page = await browser.newPage();
page.on("console", (m) => { if (m.type() === "error" || m.type() === "warning") note(`console.${m.type()}: ${m.text().slice(0, 160)}`); });

await page.addInitScript(() => {
  window.__frames = [];
  const OrigWS = window.WebSocket;
  const Patched = function (...a) {
    const ws = new OrigWS(...a);
    ws.addEventListener("message", (ev) => {
      try { const f = JSON.parse(ev.data); if (f && typeof f.event === "string") window.__frames.push({ t: Date.now(), event: f.event, data: f.data }); } catch {}
    });
    return ws;
  };
  Patched.prototype = OrigWS.prototype;
  window.WebSocket = Patched;

  window.__samples = [];
  setInterval(() => {
    const main = document.querySelector("main");
    const text = document.body.innerText || "";
    window.__samples.push({
      t: Date.now(),
      signInScreen: /sign in with spotify/i.test(text),
      banner: /reconnecting to spotify/i.test(text) ? "reconnecting"
            : /disconnected from spotify/i.test(text) ? "disconnected" : null,
      rows: document.querySelectorAll("[data-index]").length,
      scrollTop: main ? main.scrollTop : -1,
    });
  }, 500);
});

await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
await page.waitForTimeout(9000);

// Start playback through the app's own RPC, same-origin so the origin guard
// is satisfied the way the real UI satisfies it.
const started = PLAY ? await page.evaluate(async () => {
  const r = await fetch("/api/ShuffleLibrary", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: "[]",
  });
  return { status: r.status, body: (await r.text()).slice(0, 200) };
}) : { skipped: true };
note(`ShuffleLibrary -> ${JSON.stringify(started)}`);

// Wait for it to actually be playing. A cut against a paused session proves
// nothing, so this refuses to continue rather than reporting on a silent app.
let playing = !PLAY;
for (let i = 0; PLAY && i < 30; i++) {
  await page.waitForTimeout(1000);
  const f = await page.evaluate(() => (window.__frames || []).filter((x) => x.event === "playback:state").slice(-1)[0]);
  if (f?.data?.is_playing) { playing = true; note(`playing: ${f.data.item?.name ?? "?"} (progress ${f.data.progress_ms}ms)`); break; }
}
if (!playing) { note("NOT PLAYING after 30s — aborting rather than cutting a silent session"); await browser.close(); process.exit(2); }

await page.evaluate(() => { const m = document.querySelector("main"); if (m) m.scrollTo(0, 1500); });
await page.waitForTimeout(2000);

const flush = async (phase) => {
  const d = await page.evaluate(() => ({ frames: window.__frames, samples: window.__samples }));
  fs.writeFileSync(OUT, JSON.stringify({ phase, ...d }, null, 1));
  return d;
};
let d = await flush("before");
note(`BEFORE: ${JSON.stringify(d.samples[d.samples.length - 1])}`);

note(`--- cutting ${MODE} for ${SECS}s, WITH AUDIO PLAYING ---`);
spawn("sudo", ["-n", "/usr/local/sbin/aria-netcut", SECS, MODE], { stdio: "ignore" });

const rounds = Math.ceil((Number(SECS) + 45) / 5);
for (let i = 0; i < rounds; i++) {
  await page.waitForTimeout(5000);
  d = await flush(`t+${(i + 1) * 5}s`);
  const s = d.samples[d.samples.length - 1];
  // DOM readings (signIn/banner/rows/scroll) are read live each sample and
  // are current by construction. The playback reading is derived from frames
  // and can go stale without saying so, so it goes through playbackView.
  const pv = playbackView(d.frames, Date.now());
  note(`t+${(i + 1) * 5}s signIn=${s.signInScreen} banner=${s.banner} rows=${s.rows} scroll=${s.scrollTop} ${renderPlayback(pv)}`);
}

d = await flush("after");
const counts = {};
for (const f of d.frames) counts[f.event] = (counts[f.event] || 0) + 1;
note(`frames: ${JSON.stringify(counts)}`);
for (const f of d.frames.filter((f) => f.event === "session:state")) note(`  session:state ${JSON.stringify(f.data)}`);
const rev = d.frames.filter((f) => f.event === "connect:revoked");
note(rev.length ? `connect:revoked FIRED: ${JSON.stringify(rev.map((r) => r.data))}` : "connect:revoked did NOT fire");

// An outage window carrying nothing but heartbeats is the signature of an app
// that is up and is being told nothing — say it rather than leaving it to be
// inferred from a frame tally.
const cutFrom = d.samples[0].t;
const during = framesIn(d.frames, cutFrom, Date.now());
if (onlyHeartbeats(during)) note("the socket carried NOTHING but heartbeats for the whole window");

// Leave the account as we found it.
await page.evaluate(() => fetch("/api/Pause", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" }).catch(() => {}));
note("paused");
await browser.close();
