// outage-observe.mjs — drive a real connectivity outage against a running
// aria.fm and record what the frontend is actually told (aria.fm-tebo).
//
// Usage:
//   node scripts/outage-observe.mjs <out.json> [all|ap] [seconds] [--play] [--tail=N]
//                                    [--restore-on-drop=N] [--drop-at=N]
//                                    [--cut-on-restart]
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
// How long to keep watching AFTER the cut window closes. The default 45s was
// enough to see an outage end; aria.fm-a8t needs to see what happens next —
// the reconnect, and whether the banner it raised goes away again — and with a
// buffered stream the session may not even drop until late in the cut.
const TAIL = Number((process.argv.find((a) => a.startsWith("--tail=")) || "--tail=45").split("=")[1]);
// --restore-on-drop=N restores the network N seconds after the session is
// first seen to drop, instead of at a time fixed in advance.
//
// WHY. With audio playing, the session does not drop when the cable comes out;
// it drops when librespot's read-ahead buffer runs dry, which is somewhere
// between one and three minutes later and depends on the track. A fixed window
// therefore lands in one of two useless places, and aria.fm-tebo hit both: a
// 60s cut was already over by the time the buffer drained (the session dropped
// 21s after the network was back, so it reconnected instantly), and a 150s cut
// was covered by the buffer end to end (the session never dropped at all).
// Neither ever put a failing reconnect and a live outage in the same moment,
// which is the only condition under which aria.fm-a8t's banner can be reached.
//
// Restoring on the drop is what a person doing this by hand does: pull the
// cable, wait for the app to notice, plug it back in. N is how long the outage
// outlives the drop — long enough for the backoff to fail a few attempts,
// short enough to stay inside the 4-attempt budget (2+5+15+60s) so a
// successful auto-reconnect is still possible.
// --drop-at=N forces the librespot session down N seconds into the outage,
// through the app's own restart path, instead of waiting for librespot to
// notice the network is gone.
//
// WHY. Those are two different questions and only one of them is slow.
//
//   1. How long does the app take to NOTICE a cable pull?  Measured three
//      times now, with audio playing: the buffer and the on-disk cache carry
//      the music for minutes, and the session only drops when the dealer's TCP
//      retransmits finally time out — 357.7s, 530.8s, and once not at all
//      inside a 900s cut. That latency IS a finding, and it belongs to
//      aria.fm-o8dt.
//
//   2. WHEN the session drops during an outage, does the banner appear and
//      then clear?  That is aria.fm-a8t's actual claim, and waiting out
//      question 1 to reach it costs ~15 minutes of a lock three agents share,
//      with no guarantee the drop lands inside the window at all.
//
// So this separates them. UpdateCacheLimit is written with the value it
// already has — settings.json is unchanged on disk, nothing else is disturbed
// — and requestSessionRestart calls librespot.Stop(). That is the real
// teardown: PLAYBACK_ENDED, then fastRestart, then startSessionAsync, which
// fails against the blackhole and lands in scheduleReconnect. Identical
// machinery to a cable-pull drop, reached in a second rather than in nine
// minutes.
//
// It is NOT a substitute for question 1, and a record that uses it has to say
// which question it answered.
// --cut-on-restart inverts the order: tear the session down FIRST, with the
// network still up, and blackhole it the instant the teardown lands — before
// the bring-up can finish.
//
// WHY THE ORDER MATTERS, learned the hard way in run 4. Cutting first and then
// asking the app to restart does not work: librespot.Stop() stopped the player
// (CallbackSink::stop, player:paused) and then spirc_task never completed. 60s
// later there was still no connect:ended and no session:state. A teardown
// needs the access point too, so during an outage the restart simply hangs —
// which is its own defect, and belongs to aria.fm-o8dt beside the rest.
//
// Done in this order the teardown is clean (the link is alive for it) and the
// bring-up is the part that meets the outage: startSessionAsync's token fetch
// fails, scheduleReconnect runs, and the backoff states the banner renders
// from are finally reachable with the network genuinely gone.
//
// The window between teardown and a successful reconnect is about 1.6s
// (aria.fm-80l measured connect:ended at +580ms and connected by +2179ms), so
// the frames are polled every 100ms and `ap` mode is used: one nftables rule,
// no DNS lookups, installed in a fraction of that.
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
    // ConnectionBanner has FOUR visible states, and an earlier version of
    // this sampler looked for two. The fourth, `unreachable`, is the one
    // aria.fm-o8dt added and the only one a plain cable pull actually
    // reaches: the librespot session stays `connected` throughout, so none
    // of the other three can fire. It is matched FIRST because it is the
    // only reading that answers the question these runs exist to ask. `connecting` renders "Connecting to
    // Spotify…" once it has lasted 3s, which is precisely what a reconnect
    // attempt into a dead network does — so a run could have had a banner on
    // screen for the whole outage and been recorded as having none. Missing a
    // state the component can reach is the same class of mistake as reading a
    // stale frame: the instrument reports calm because it cannot see.
    //
    // The matched line is kept verbatim as well. A classification is this
    // script's opinion; the sentence is what was on the screen.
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
      // The transport readout, read live from the DOM like everything else
      // here. aria.fm-o8dt is two claims and this is the second one: the
      // now-playing bar frozen at 0:04 of 8:01 while the network was gone is
      // in the same screenshot as the missing banner. A run that proves the
      // banner and says nothing about the clock has proved half the ticket.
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

// cutAt is the wall clock at which the blackhole was applied. Every timing
// claim in aria.fm-a8t ("the banner appears within ~15s") is measured from it,
// so it belongs in the artifact rather than only in the console log — a reader
// of out.json must be able to recompute the offsets without trusting this
// script's own arithmetic.
let cutAt = null;
let dropAt = null;      // first session:state saying the link is gone
let restoredAt = null;  // when the blackhole was lifted, if lifted early
// When the app was asked to tear the session down, on either restart path.
// Recorded because aria.fm-l4h5 is a claim about an ABSENCE — the teardown
// that never finished — and an absence can only be measured from the moment
// it was asked for. Without this the reduction has to guess at an anchor from
// the frames (scripts/outage-timeline.mjs says which one it fell back to).
let restartRequestedAt = null;
const flush = async (phase) => {
  const d = await page.evaluate(() => ({ frames: window.__frames, samples: window.__samples }));
  fs.writeFileSync(OUT, JSON.stringify(
    { phase, mode: MODE, secs: Number(SECS), play: PLAY, cutAt, dropAt, restoredAt,
      restartRequestedAt, forcedDropAfterMs: DROP_AT_MS, ...d }, null, 1));
  return d;
};
let d = await flush("before");
note(`BEFORE: ${JSON.stringify(d.samples[d.samples.length - 1])}`);

if (CUT_ON_RESTART) {
  // Mark where the frame log stands, so the teardown we wait for is the one
  // this restart causes and not an older frame.
  const mark = await page.evaluate(() => (window.__frames || []).length);
  const started = Date.now();
  restartRequestedAt = started;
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
  // DOM readings (signIn/banner/rows/scroll) are read live each sample and
  // are current by construction. The playback reading is derived from frames
  // and can go stale without saying so, so it goes through playbackView.
  const pv = playbackView(d.frames, Date.now());
  const now = Date.now();
  note(`t+${i * 5}s signIn=${s.signInScreen} banner=${s.banner}${s.bannerText ? ` (${JSON.stringify(s.bannerText)})` : ""} rows=${s.rows} scroll=${s.scrollTop} clock=${s.nowPlayingTime ?? "?"} ${renderPlayback(pv)}`);

  // A banner is the thing the ticket is about, so photograph it. One shot per
  // kind: a tally in a JSON file is a claim about a screen nobody kept.
  if (s.banner && !shot.has(s.banner)) {
    shot.add(s.banner);
    const png = `${OUT}.banner-${s.banner}.png`;
    await page.screenshot({ path: png });
    note(`BANNER ON SCREEN (${s.banner}) — ${png}`);
  }

  // Force the drop once the outage has been up long enough to be real.
  if (DROP_AT_MS !== null && !forced && now - cutAt >= DROP_AT_MS) {
    forced = true;
    restartRequestedAt = Date.now();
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

// An outage window carrying nothing but heartbeats is the signature of an app
// that is up and is being told nothing — say it rather than leaving it to be
// inferred from a frame tally.
const cutFrom = d.samples[0].t;
const during = framesIn(d.frames, cutFrom, Date.now());
if (onlyHeartbeats(during)) note("the socket carried NOTHING but heartbeats for the whole window");

// Leave the account as we found it.
await page.evaluate(() => fetch("/api/Pause", { method: "POST", headers: { "Content-Type": "application/json" }, body: "[]" }).catch(() => {}));
note("paused");

// Teardown gets a deadline, and the process exits either way.
//
// Run 2 finished its work, printed its summary, and then sat in
// browser.close() for eight minutes — still holding the live lock the whole
// time, with two other agents queued behind it on the single app instance it
// no longer needed. The recording was complete and on disk before this line;
// nothing after it can change a result. So a teardown that hangs must not be
// able to cost anyone else their turn.
await Promise.race([
  browser.close().catch(() => {}),
  new Promise((r) => setTimeout(r, 10_000)),
]);
process.exit(0);
