// cachecap-observe.mjs — drive the Preferences cache-limit slider against a
// running aria.fm and record whether the new cap actually takes effect
// (aria.fm-80l).
//
// Usage:
//   node scripts/cachecap-observe.mjs <out.json> [targetGiB] [restoreGiB]
//
// Needs a running aria-server on 127.0.0.1:34115 with a signed-in, connected
// librespot session. Run it under scripts/live-lock.sh: settings.json is the
// file this asserts on, so a second instance writing it does not slow the run
// down, it makes the reading untrue.
//
// WHAT IS BEING ASSERTED. aria.fm-80l was closed on a banner. The banner is
// the weakest link in the chain and the only one the frontend can produce on
// its own, so it is worth nothing by itself. The chain is:
//
//   slider moves -> Apply -> connect:ended (librespot PLAYBACK_ENDED)
//     -> fast restart with NO reconnect backoff
//     -> audio_limit_bytes ON DISK matches the slider
//     -> session:state returns to connected
//
// and every link is asserted separately below.
//
// A READING FROM THE UI IS NOT A READING FROM DISK. The whole failure mode
// named on the ticket — "a banner that blinks while the setting does not
// persist" — is invisible to anything that asks the app what the setting is,
// because the component sets its own local state on a successful Apply. So
// the cap is read with fs.readFileSync, out of process, and the backend's own
// answer (GetSettings / GetCacheStats) is recorded ALONGSIDE it under a
// different name rather than in place of it. If the two ever disagree, that
// disagreement is the finding.
// Resolved out of THIS worktree rather than an absolute path into the main
// checkout (which scripts/outage-observe.mjs hardcodes): a proof run should
// not silently depend on a sibling checkout's node_modules.
import { chromium } from "../frontend/node_modules/playwright/index.mjs";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import crypto from "node:crypto";

const ORIGIN = "http://127.0.0.1:34115";
const GIB = 1024 * 1024 * 1024;

const OUT = process.argv[2] || "cachecap.json";
const TARGET_GIB = Number(process.argv[3] ?? 23);
const RESTORE_GIB = process.argv[4] === undefined ? null : Number(process.argv[4]);

const SETTINGS_PATH =
  process.env.ARIA_SETTINGS_PATH ||
  path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), ".config"), "aria.fm", "settings.json");

// The Electron shell's capture of the sidecar's stdout/stderr. librespot-ffi
// logs the cache cap it was constructed with, so this file is where the
// restarted session states its own cap, in a process that is neither this
// harness nor the Go server being asked to change it.
const SIDECAR_LOG =
  process.env.ARIA_SIDECAR_LOG ||
  path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), ".config"), "aria.fm", "logs", "aria-sidecar.log");

const t0 = Date.now();
const log = [];
const note = (s) => {
  const line = `[${new Date().toISOString().slice(11, 19)}] ${s}`;
  log.push(line);
  console.log(line);
};

const failures = [];
/** Record an assertion. Both outcomes are recorded; only failures abort nothing. */
const assertions = [];
function check(name, ok, detail) {
  assertions.push({ name, ok, detail });
  note(`${ok ? "PASS" : "FAIL"} ${name} — ${detail}`);
  if (!ok) failures.push(name);
  return ok;
}

/** The cap as it exists on disk, read out of process. The claim that matters. */
function diskState() {
  let raw;
  try {
    raw = fs.readFileSync(SETTINGS_PATH);
  } catch (e) {
    return { readable: false, why: String(e), limitBytes: null };
  }
  let parsed = null;
  try {
    parsed = JSON.parse(raw.toString());
  } catch (e) {
    return { readable: true, parseable: false, why: String(e), limitBytes: null, sha256: sha(raw) };
  }
  const st = fs.statSync(SETTINGS_PATH);
  return {
    readable: true,
    parseable: true,
    limitBytes: parsed?.cache?.audio_limit_bytes ?? null,
    mtimeMs: st.mtimeMs,
    sizeBytes: st.size,
    sha256: sha(raw),
  };
}
const sha = (buf) => crypto.createHash("sha256").update(buf).digest("hex");

/** Poll disk until the cap equals want, or give up. Returns ms elapsed or null. */
async function awaitDiskCap(want, timeoutMs) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const d = diskState();
    if (d.limitBytes === want) return { ms: Date.now() - start, disk: d };
    await new Promise((r) => setTimeout(r, 200));
  }
  return { ms: null, disk: diskState() };
}

const browser = await chromium.launch();
const page = await browser.newPage();
page.on("console", (m) => {
  if (m.type() === "error") note(`console.error: ${m.text().slice(0, 200)}`);
});

// Frame recorder, same shape as scripts/outage-observe.mjs: wrap WebSocket
// before the app loads so nothing is inferred from the DOM that the socket
// can state directly.
await page.addInitScript(() => {
  window.__frames = [];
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

  // Toast text is sampled live at 4Hz because the Apply toast is transient —
  // a single check after the fact would miss it and report "no banner" for a
  // banner that fired and went. This is the ONE reading the original close
  // relied on, so it is recorded properly and then given no weight.
  window.__toasts = [];
  setInterval(() => {
    const t = document.body.innerText || "";
    const m = t.match(/Cache cap applied[^\n]*/);
    if (m && (!window.__toasts.length || window.__toasts[window.__toasts.length - 1].text !== m[0])) {
      window.__toasts.push({ t: Date.now(), text: m[0] });
    }
  }, 250);
});

const frames = () => page.evaluate(() => window.__frames || []);
const api = (method, args = []) =>
  page.evaluate(
    async ([m, a]) => {
      const r = await fetch(`/api/${m}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(a),
      });
      const text = await r.text();
      try {
        return { status: r.status, body: JSON.parse(text) };
      } catch {
        return { status: r.status, body: text.slice(0, 300) };
      }
    },
    [method, args],
  );

note(`settings.json: ${SETTINGS_PATH}`);
const before = diskState();
const beforeJSON = before.parseable ? JSON.parse(fs.readFileSync(SETTINGS_PATH).toString()) : null;
note(`BEFORE (disk): audio_limit_bytes=${before.limitBytes} sha256=${before.sha256?.slice(0, 16)}…`);

await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
await page.waitForTimeout(8000);

// A cap change against a session that is not live is a different code path:
// requestSessionRestart no-ops and the cap is merely persisted. That path is
// real but it is not the one the ticket describes, so refuse rather than
// quietly verify the easy half.
const sess = await api("GetSessionState");
note(`GetSessionState -> ${JSON.stringify(sess.body)}`);
if (sess.body?.state !== "connected") {
  note(`session is '${sess.body?.state}', not 'connected' — aborting rather than testing the no-session path`);
  fs.writeFileSync(OUT, JSON.stringify({ aborted: "session not connected", sess: sess.body, before, log }, null, 1));
  await browser.close();
  process.exit(2);
}

// The backend's own answer, recorded next to the disk reading, never instead
// of it.
const settingsBefore = await api("GetSettings");
const statsBefore = await api("GetCacheStats");
note(`BEFORE (backend): GetSettings.cache=${JSON.stringify(settingsBefore.body?.cache)} GetCacheStats.limit_bytes=${statsBefore.body?.limit_bytes}`);

// ---------------------------------------------------------------------------
// Open Preferences -> Cache
// ---------------------------------------------------------------------------
await page.getByRole("button", { name: "Preferences" }).first().click();
const modal = page.getByRole("dialog");
await modal.waitFor({ state: "visible", timeout: 10_000 });
await modal.getByRole("button", { name: "Cache", exact: true }).first().click();
await page.waitForTimeout(500);

const slider = modal.locator('input[type="range"]').first();
const applyBtn = modal.getByRole("button", { name: "Apply", exact: true });
const startGiB = Number(await slider.inputValue());
note(`slider reads ${startGiB} GiB; disk says ${before.limitBytes} bytes (= ${(before.limitBytes ?? 0) / GIB} GiB)`);

check(
  "slider-reflects-disk",
  startGiB * GIB === before.limitBytes,
  `slider ${startGiB} GiB vs disk ${before.limitBytes} bytes`,
);

if (TARGET_GIB === startGiB) {
  note(`target ${TARGET_GIB} GiB equals the current cap — nothing would change; aborting`);
  await browser.close();
  process.exit(2);
}

/** Move a React-controlled range input the way a drag does. */
async function dragSlider(toGiB) {
  await slider.evaluate((el, v) => {
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(el, String(v));
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }, toGiB);
  await page.waitForTimeout(300);
}

// ---------------------------------------------------------------------------
// PHASE 1 — the negative control.
//
// Move the slider and DO NOT press Apply. If settings.json changes here, the
// disk assertion in phase 2 proves nothing, because it would pass for any
// interaction at all. A check that has only ever been green cannot be told
// apart from one that cannot fail (docs/verification/README.md).
// ---------------------------------------------------------------------------
note(`--- phase 1: drag to ${TARGET_GIB} GiB, do NOT press Apply ---`);
await dragSlider(TARGET_GIB);
const draftReads = await slider.inputValue();
const applyEnabled = await applyBtn.isEnabled();
check("slider-moved", Number(draftReads) === TARGET_GIB, `slider now reads ${draftReads}`);
check("apply-enabled-when-dirty", applyEnabled, `Apply enabled=${applyEnabled} with a dirty draft`);

await page.waitForTimeout(5000);
const duringDraft = diskState();
check(
  "no-apply-no-write",
  duringDraft.limitBytes === before.limitBytes && duringDraft.sha256 === before.sha256,
  `disk still ${duringDraft.limitBytes} bytes, sha256 ${duringDraft.sha256 === before.sha256 ? "unchanged" : "CHANGED"} after 5s of a dirty slider`,
);
const backendDuringDraft = await api("GetSettings");
check(
  "no-apply-no-backend-change",
  backendDuringDraft.body?.cache?.audio_limit_bytes === before.limitBytes,
  `GetSettings still ${backendDuringDraft.body?.cache?.audio_limit_bytes}`,
);

// ---------------------------------------------------------------------------
// PHASE 2 — Apply, and follow every link.
// ---------------------------------------------------------------------------
const framesBeforeApply = (await frames()).length;
// Remember where the sidecar log ends, so the cap lines read afterwards are
// this Apply's and not the ones from startup.
const sidecarOffsetAtApply = fs.existsSync(SIDECAR_LOG) ? fs.statSync(SIDECAR_LOG).size : 0;
const applyT = Date.now();
note(`--- phase 2: Apply (${startGiB} -> ${TARGET_GIB} GiB) at t+${((applyT - t0) / 1000).toFixed(1)}s ---`);
await applyBtn.click();

const persisted = await awaitDiskCap(TARGET_GIB * GIB, 30_000);
check(
  "cap-persisted-to-disk",
  persisted.ms !== null,
  persisted.ms !== null
    ? `settings.json audio_limit_bytes = ${TARGET_GIB * GIB} after ${persisted.ms}ms`
    : `settings.json still ${persisted.disk.limitBytes} after 30s`,
);

// Give the restart the time the lifecycle needs, sampling frames throughout.
for (let i = 0; i < 12; i++) {
  await page.waitForTimeout(2500);
  const f = await frames();
  const sub = f.slice(framesBeforeApply);
  const states = sub.filter((x) => x.event === "session:state").map((x) => x.data?.state);
  note(`t+${((Date.now() - applyT) / 1000).toFixed(1)}s after Apply: session:state [${states.join(" -> ") || "none"}]`);
  if (states.includes("connected") && sub.some((x) => x.event === "connect:ended")) break;
}

const all = await frames();
const after = all.slice(framesBeforeApply);
const ended = after.filter((f) => f.event === "connect:ended");
const sessionStates = after.filter((f) => f.event === "session:state");
const seq = sessionStates.map((f) => ({ t: f.t - applyT, ...f.data }));

check(
  "playback-ended-fired",
  ended.length > 0,
  ended.length ? `connect:ended ×${ended.length}, first at +${ended[0].t - applyT}ms` : "connect:ended never arrived",
);
check(
  "session-came-back",
  seq.some((s) => s.state === "connected"),
  `session:state sequence ${seq.map((s) => `${s.state}@+${s.t}ms`).join(" -> ") || "(none)"}`,
);
// fastRestart is defined by what it does NOT do: it resets the counter and
// skips scheduleReconnect's backoff. A 'reconnecting' state, or a non-zero
// attempt, means the restart went through the failure path instead.
const reconnecting = seq.filter((s) => s.state === "reconnecting");
check(
  "no-reconnect-backoff",
  reconnecting.length === 0 && seq.every((s) => !s.attempt),
  reconnecting.length
    ? `saw reconnecting: ${JSON.stringify(reconnecting)}`
    : `no 'reconnecting' state and attempt=0 throughout`,
);

const toasts = await page.evaluate(() => window.__toasts || []);
check("banner-blinked", toasts.length > 0, toasts.length ? JSON.stringify(toasts[0]) : "no 'Cache cap applied' toast seen");

// Backend re-read, from the running process, as a cross-check on the disk
// value — two sources, named separately.
const settingsAfter = await api("GetSettings");
const statsAfter = await api("GetCacheStats");
check(
  "backend-agrees-with-disk",
  settingsAfter.body?.cache?.audio_limit_bytes === TARGET_GIB * GIB &&
    statsAfter.body?.limit_bytes === TARGET_GIB * GIB,
  `GetSettings=${settingsAfter.body?.cache?.audio_limit_bytes} GetCacheStats.limit_bytes=${statsAfter.body?.limit_bytes} disk=${diskState().limitBytes}`,
);

// The rest of settings.json must survive the atomic rewrite. A cap that
// persists by dropping the user's EQ or their last_seen_version is not a
// pass, and nothing in the UI would show it.
//
// Keys the file did not have before are NOT a change: the store marshals the
// whole Settings struct, so a binary newer than the file on disk writes out
// every field the schema has gained since, at its zero value. That is the
// documented no-migration path (PlaybackSettings in internal/settings), and
// the first run of this harness reported exactly that as a failure —
// `playback.normalisation: ""` appearing on a file written before the field
// existed. What must hold is narrower and is what this asserts: every value
// that WAS there is still there, unchanged.
const diskAfter = diskState();
const afterJSON = JSON.parse(fs.readFileSync(SETTINGS_PATH).toString());

/** Paths present in `before` whose value differs in `after`. */
function changedPaths(b, a, prefix = "") {
  const out = [];
  for (const k of Object.keys(b ?? {})) {
    if (prefix === "" && k === "cache") continue; // the field under test
    const p = prefix ? `${prefix}.${k}` : k;
    const bv = b[k];
    const av = a?.[k];
    if (bv && typeof bv === "object" && !Array.isArray(bv)) out.push(...changedPaths(bv, av ?? {}, p));
    else if (JSON.stringify(bv) !== JSON.stringify(av)) out.push(`${p}: ${JSON.stringify(bv)} -> ${JSON.stringify(av)}`);
  }
  return out;
}
/** Keys `after` has that `before` did not — reported, not failed. */
function addedPaths(b, a, prefix = "") {
  const out = [];
  for (const k of Object.keys(a ?? {})) {
    const p = prefix ? `${prefix}.${k}` : k;
    const av = a[k];
    if (!(k in (b ?? {}))) out.push(`${p}=${JSON.stringify(av)}`);
    else if (av && typeof av === "object" && !Array.isArray(av)) out.push(...addedPaths(b[k] ?? {}, av, p));
  }
  return out;
}
const changed = changedPaths(beforeJSON, afterJSON);
const added = addedPaths(beforeJSON, afterJSON);
check(
  "siblings-survived",
  changed.length === 0,
  changed.length
    ? `pre-existing values changed: ${changed.join("; ")}`
    : `no pre-existing value changed${added.length ? ` (new schema fields written at zero value: ${added.join(", ")})` : ""}`,
);

// The link nothing above actually reaches: that the RESTARTED librespot came
// up under the new cap, rather than the cap merely sitting in a JSON file the
// next session might read. librespot-ffi logs the figure it was constructed
// with, so this is the Rust library's own account, captured by the Electron
// shell into its sidecar log — a third process, neither the harness nor the
// Go server that was asked to make the change.
function capLinesSince(offset) {
  if (!fs.existsSync(SIDECAR_LOG)) return { available: false, lines: [] };
  const fd = fs.openSync(SIDECAR_LOG, "r");
  const size = fs.fstatSync(fd).size;
  const len = Math.max(0, size - offset);
  const buf = Buffer.alloc(len);
  if (len) fs.readSync(fd, buf, 0, len, offset);
  fs.closeSync(fd);
  return {
    available: true,
    lines: buf
      .toString()
      .split("\n")
      .map((l) => l.match(/audio cap (\d+) bytes/))
      .filter(Boolean)
      .map((m) => Number(m[1])),
  };
}
const capsAfterApply = capLinesSince(sidecarOffsetAtApply);
check(
  "librespot-restarted-with-new-cap",
  capsAfterApply.available && capsAfterApply.lines.includes(TARGET_GIB * GIB),
  capsAfterApply.available
    ? `sidecar log 'audio cap' lines since Apply: [${capsAfterApply.lines.join(", ")}], wanted ${TARGET_GIB * GIB}`
    : `sidecar log not found at ${SIDECAR_LOG}`,
);

let restore = null;
if (RESTORE_GIB !== null) {
  note(`--- phase 3: restore to ${RESTORE_GIB} GiB through the same UI path ---`);
  const framesBeforeRestore = (await frames()).length;
  const restoreT = Date.now();
  await dragSlider(RESTORE_GIB);
  await applyBtn.click();
  const back = await awaitDiskCap(RESTORE_GIB * GIB, 30_000);
  check(
    "restore-persisted-to-disk",
    back.ms !== null,
    back.ms !== null ? `settings.json back to ${RESTORE_GIB * GIB} after ${back.ms}ms` : `stuck at ${back.disk.limitBytes}`,
  );
  for (let i = 0; i < 12; i++) {
    await page.waitForTimeout(2500);
    const sub = (await frames()).slice(framesBeforeRestore);
    if (sub.some((x) => x.event === "session:state" && x.data?.state === "connected")) break;
  }
  const sub = (await frames()).slice(framesBeforeRestore);
  const rseq = sub.filter((f) => f.event === "session:state").map((f) => ({ t: f.t - restoreT, ...f.data }));
  check(
    "restore-session-came-back",
    rseq.some((s) => s.state === "connected"),
    rseq.map((s) => `${s.state}@+${s.t}ms`).join(" -> ") || "(none)",
  );
  restore = { targetGiB: RESTORE_GIB, seq: rseq, disk: back.disk, ms: back.ms };
}

const finalDisk = diskState();
const out = {
  issue: "aria.fm-80l",
  startedAt: new Date(t0).toISOString(),
  settingsPath: SETTINGS_PATH,
  targetGiB: TARGET_GIB,
  restoreGiB: RESTORE_GIB,
  disk: { before, duringDraft, afterApply: diskAfter, final: finalDisk },
  backend: {
    before: { settings: settingsBefore.body, stats: statsBefore.body },
    duringDraft: backendDuringDraft.body,
    afterApply: { settings: settingsAfter.body, stats: statsAfter.body },
  },
  sessionBefore: sess.body,
  applyAtEpochMs: applyT,
  persistLatencyMs: persisted.ms,
  sessionStateSequence: seq,
  connectEnded: ended.map((f) => ({ tRelMs: f.t - applyT, data: f.data })),
  toasts,
  sidecarLog: { path: SIDECAR_LOG, offsetAtApply: sidecarOffsetAtApply, capLinesSinceApply: capsAfterApply.lines },
  settingsSiblings: { changed, added },
  frameCounts: after.reduce((a, f) => ((a[f.event] = (a[f.event] || 0) + 1), a), {}),
  restore,
  assertions,
  failures,
  log,
};
fs.writeFileSync(OUT, JSON.stringify(out, null, 1));
note(`wrote ${OUT}`);
note(failures.length ? `RESULT: ${failures.length} FAILED — ${failures.join(", ")}` : `RESULT: all ${assertions.length} assertions passed`);

await browser.close();
process.exit(failures.length ? 1 : 0);
