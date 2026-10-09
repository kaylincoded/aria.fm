// outage-observe.mjs — drive a real connectivity outage against a running
// aria.fm and record what the frontend is actually told (aria.fm-tebo).
//
// Usage:
//   node scripts/outage-observe.mjs <out.json> [all|ap] [seconds] [--play] [--tail=N]
//                                    [--restore-on-drop=N] [--drop-at=N]
//                                    [--cut-on-restart]
//
// Needs a running aria-server on 127.0.0.1:34115 and the netcut sudoers rule
// (scripts/netcut.sudoers, aria.fm-n3vh). --play starts real playback first;
// an idle app has no traffic to fail, so an outage goes unnoticed.
//
// Frame-derived readings go through scripts/outage-view.mjs, which withholds
// any reading too old to vouch for instead of echoing the last frame heard.
import { chromium } from "/home/kaylin/Projects/aria.fm/frontend/node_modules/playwright/index.mjs";
import { spawn } from "node:child_process";
import fs from "node:fs";

import { framesIn, onlyHeartbeats, playbackView, renderPlayback } from "./outage-view.mjs";

const ORIGIN = "http://127.0.0.1:34115";
const OUT = process.argv[2] || "outage.json";
const MODE = process.argv[3] || "all";
const SECS = process.argv[4] || "60";
const PLAY = process.argv.includes("--play");
// How long to keep watching AFTER the outage ends, to see the reconnect and
// whether the banner clears (aria.fm-a8t).
const TAIL = Number((process.argv.find((a) => a.startsWith("--tail=")) || "--tail=45").split("=")[1]);
// --restore-on-drop=N restores the network N seconds after the session is
// first seen to drop, instead of at a fixed time. With audio playing the
// session drops only when the read-ahead buffer runs dry, minutes after the
// cut, so a fixed window rarely overlaps a failing reconnect (aria.fm-tebo).
// Keep N inside the 4-attempt budget (2+5+15+60s) so auto-reconnect can still
// succeed.
// --drop-at=N forces the librespot session down N seconds into the outage,
// through the app's own restart path, instead of waiting for librespot to
// notice. Noticing a cable pull can take many minutes (aria.fm-o8dt); this
// tests only whether the banner appears and clears once it drops
// (aria.fm-a8t). UpdateCacheLimit is rewritten with its current value, which
// triggers the real teardown and a reconnect into the blackhole. A record
// that uses it must say it did not measure detection latency.
// --cut-on-restart tears the session down FIRST, with the network up, and
// blackholes it the instant the teardown lands. A teardown needs the access
// point too, so cutting first makes the restart hang (aria.fm-o8dt); this way
// the bring-up meets the outage and the backoff states are reachable.
// Teardown to reconnect is about 1.6s (aria.fm-80l), so frames are polled
// every 100ms; use `ap` mode (one nftables rule, no DNS).
const CUT_ON_RESTART = process.argv.includes("--cut-on-restart");
const DROP_AT = process.argv.find((a) => a.startsWith("--drop-at="));
const DROP_AT_MS = DROP_AT ? Number(DROP_AT.split("=")[1]) * 1000 : null;
const RESTORE_ON_DROP = process.argv.find((a) => a.startsWith("--restore-on-drop="));
const RESTORE_AFTER_MS = RESTORE_ON_DROP ? Number(RESTORE_ON_DROP.split("=")[1]) * 1000 : null;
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
    // ConnectionBanner has FOUR visible states; match all of them.
    // `unreachable` (aria.fm-o8dt) is matched first: it is the only one a
    // plain cable pull reaches, since the session stays `connected`.
    // `connecting` appears after 3s of a reconnect into a dead network.
    // The matched line is kept verbatim alongside the classification.
    const line = (text.split("\n").map((l) => l.trim()).find(
      (l) => /(re)?connecting to spotify|disconnected from spotify|can't reach spotify/i.test(l),
    )) || null;
    window.__samples.push({
      t: Date.now(),
      signInScreen: /sign in with spotify/i.test(text),
      banner: !line ? null
            : /can't reach spotify/i.test(line) ? "unreachable"
            : /reconnecting to spotify/i.test(line) ? "reconnecting"
            : /disconnected from spotify/i.test(line) ? "disconnected"
            : "connecting",
      bannerText: line,
      rows: document.querySelectorAll("[data-index]").length,
      scrollTop: main ? main.scrollTop : -1,
      // The transport clock, read live from the DOM. A frozen clock during
      // an outage is the second half of aria.fm-o8dt.
      nowPlayingTime: (() => {
        const el = [...document.querySelectorAll("span")].find(
          (n) => /^(--:--|\d+:\d{2}) \/ \d+:\d{2}$/.test((n.textContent || "").trim()),
        );
        return el ? el.textContent.trim() : null;
      })(),
    });
  }, 500);
});

await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
await page.waitForTimeout(9000);

// Start playback through the app's own RPC, same-origin for the origin guard.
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

// cutAt is when the blackhole was applied. It goes in the artifact so readers
// can recompute every offset (aria.fm-a8t).
let cutAt = null;
let dropAt = null;      // first session:state saying the link is gone
let restoredAt = null;  // when the blackhole was lifted, if lifted early
const flush = async (phase) => {
  const d = await page.evaluate(() => ({ frames: window.__frames, samples: window.__samples }));
  fs.writeFileSync(OUT, JSON.stringify(
    { phase, mode: MODE, secs: Number(SECS), play: PLAY, cutAt, dropAt, restoredAt,
      forcedDropAfterMs: DROP_AT_MS, ...d }, null, 1));
  return d;
};
let d = await flush("before");
note(`BEFORE: ${JSON.stringify(d.samples[d.samples.length - 1])}`);

if (CUT_ON_RESTART) {
  // Only frames after this mark count as this restart's teardown.
  const mark = await page.evaluate(() => (window.__frames || []).length);
  const started = Date.now();
  const r = await page.evaluate(async () => {
    const g = await fetch("/api/GetSettings", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" });
    const bytes = (await g.json())?.cache?.audio_limit_bytes;
    if (typeof bytes !== "number") return { error: "no audio_limit_bytes" };
    const u = await fetch("/api/UpdateCacheLimit", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify([bytes]) });
    return { bytes, status: u.status };
  });
  note(`restart requested (cap rewritten to its own value): ${JSON.stringify(r)}`);

  // Wait for the session to actually come down, polling fast.
  let teardownAt = null;
  for (let i = 0; i < 300 && teardownAt === null; i++) {
    teardownAt = await page.evaluate((m) => {
      const f = (window.__frames || []).slice(m).find(
        (x) => x.event === "connect:ended" ||
               (x.event === "session:state" && x.data?.state !== "connected"),
      );
      return f ? f.t : null;
    }, mark);
    if (teardownAt === null) await page.waitForTimeout(100);
  }
  if (teardownAt === null) {
    note("the session never came down after the restart request — aborting rather than cutting a session that is still up");
    await browser.close();
    process.exit(3);
  }
  note(`teardown observed ${Date.now() - teardownAt}ms ago (${((teardownAt - started) / 1000).toFixed(2)}s after the request) — cutting NOW`);
  spawn("sudo", ["-n", "/usr/local/sbin/aria-netcut", SECS, MODE], { stdio: "ignore" });
  cutAt = Date.now();
  note(`--- cut ${MODE} for ${SECS}s, into a session that is mid-restart ---`);
} else {
  note(`--- cutting ${MODE} for ${SECS}s, WITH AUDIO PLAYING ---`);
  spawn("sudo", ["-n", "/usr/local/sbin/aria-netcut", SECS, MODE], { stdio: "ignore" });
  cutAt = Date.now();
}

// A fresh short cut deletes the nftables table on entry and again on exit, so
// running one is how an in-flight blackhole is lifted early from a process
// that cannot signal the root one holding it. Same sudoers rule, no new
// privilege (aria.fm-n3vh).
const restoreNow = () => {
  restoredAt = Date.now();
  spawn("sudo", ["-n", "/usr/local/sbin/aria-netcut", "1", MODE], { stdio: "ignore" });
  note(`--- restoring network (${((restoredAt - dropAt) / 1000).toFixed(1)}s after the drop) ---`);
};

const DOWN = new Set(["reconnecting", "disconnected"]);
const shot = new Set();
let forced = false;
// Watch until the outage is over AND the tail has elapsed. The end of the
// outage is whichever comes first: the early restore, or the cut running out.
let i = 0;
for (;;) {
  await page.waitForTimeout(5000);
  i++;
  d = await flush(`t+${i * 5}s`);
  const s = d.samples[d.samples.length - 1];
  // DOM readings are live; the frame-derived playback reading can go stale,
  // so it goes through playbackView.
  const pv = playbackView(d.frames, Date.now());
  const now = Date.now();
  note(`t+${i * 5}s signIn=${s.signInScreen} banner=${s.banner}${s.bannerText ? ` (${JSON.stringify(s.bannerText)})` : ""} rows=${s.rows} scroll=${s.scrollTop} clock=${s.nowPlayingTime ?? "?"} ${renderPlayback(pv)}`);

  // Screenshot each banner kind once as evidence.
  if (s.banner && !shot.has(s.banner)) {
    shot.add(s.banner);
    const png = `${OUT}.banner-${s.banner}.png`;
    await page.screenshot({ path: png });
    note(`BANNER ON SCREEN (${s.banner}) — ${png}`);
  }

  // Force the drop once the outage has been up long enough to be real.
  if (DROP_AT_MS !== null && !forced && now - cutAt >= DROP_AT_MS) {
    forced = true;
    const r = await page.evaluate(async () => {
      const g = await fetch("/api/GetSettings", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" });
      const cur = await g.json();
      const bytes = cur?.cache?.audio_limit_bytes;
      if (typeof bytes !== "number") return { error: "no audio_limit_bytes in settings", cur };
      // Same value back: a restart, not a settings change.
      const u = await fetch("/api/UpdateCacheLimit", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify([bytes]) });
      return { bytes, status: u.status, body: (await u.text()).slice(0, 120) };
    });
    note(`--- forced session restart into the live outage: ${JSON.stringify(r)} ---`);
  }

  if (dropAt === null) {
    const dropFrame = d.frames.find((f) => f.event === "session:state" && DOWN.has(f.data?.state));
    if (dropFrame) {
      dropAt = dropFrame.t;
      note(`SESSION DROPPED at t+${((dropAt - cutAt) / 1000).toFixed(1)}s: ${JSON.stringify(dropFrame.data)}`);
      if (RESTORE_AFTER_MS === 0) restoreNow();
    }
  }
  if (RESTORE_AFTER_MS !== null && dropAt !== null && restoredAt === null && now - dropAt >= RESTORE_AFTER_MS) {
    restoreNow();
  }

  const outageEndsAt = restoredAt ?? cutAt + Number(SECS) * 1000;
  if (now >= outageEndsAt + TAIL * 1000) break;
}
if (dropAt === null) note(`no session drop was ever reported — the cut ran its full ${SECS}s`);

d = await flush("after");
const counts = {};
for (const f of d.frames) counts[f.event] = (counts[f.event] || 0) + 1;
note(`frames: ${JSON.stringify(counts)}`);
for (const f of d.frames.filter((f) => f.event === "session:state")) note(`  session:state ${JSON.stringify(f.data)}`);
const rev = d.frames.filter((f) => f.event === "connect:revoked");
note(rev.length ? `connect:revoked FIRED: ${JSON.stringify(rev.map((r) => r.data))}` : "connect:revoked did NOT fire");

// Only heartbeats means the app was up and told nothing; say so explicitly.
const cutFrom = d.samples[0].t;
const during = framesIn(d.frames, cutFrom, Date.now());
if (onlyHeartbeats(during)) note("the socket carried NOTHING but heartbeats for the whole window");

// Leave the account as we found it.
await page.evaluate(() => fetch("/api/Pause", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" }).catch(() => {}));
note("paused");

// browser.close() can hang for minutes while this process holds the live
// lock. The recording is already on disk, so give it a deadline and exit.
await Promise.race([
  browser.close().catch(() => {}),
  new Promise((r) => setTimeout(r, 10_000)),
]);
process.exit(0);
