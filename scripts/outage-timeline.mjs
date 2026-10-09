// outage-timeline.mjs — reduce an outage recording to the two numbers
// aria.fm-a8t is actually about (aria.fm-a8t, aria.fm-o8dt).
//
// The acceptance test on the ticket is a pair of timings:
//
//   "pull the network cable mid-playback -> banner appears within ~15s"
//   "restore network -> banner clears"
//
// With audio playing, the cut and the session noticing it are minutes apart
// (the buffer and cache keep the music going), so "15s after the cut" and
// "15s after the drop" are different claims. Both are reported separately.
//
// Rules:
//   - The banner reading comes from the 2Hz DOM samples. Frames say what the
//     backend SENT; only the DOM says what a person saw.
//   - "cleared" requires a sample without the banner AFTER one with it. A run
//     that ended with the banner up reports no clear.

/** Session lifecycle states that mean the link is not up. */
export const DOWN_STATES = new Set(["reconnecting", "disconnected"]);

/**
 * The banner kinds that tell the user something. `unreachable`
 * (aria.fm-o8dt) is the only one a plain cable pull reaches, since the
 * session stays `connected`. `connecting` is excluded: it has no attempt
 * count, countdown or action, so it must not score as "the banner appeared".
 */
export const OUTAGE_BANNERS = new Set(["unreachable", "reconnecting", "disconnected"]);

const byTime = (a, b) => a.t - b.t;

/** session:state frames, in order, with their payloads flattened. */
export function transitions(frames) {
  return frames
    .filter((f) => f.event === "session:state" && f.data && typeof f.data.state === "string")
    .sort(byTime)
    .map((f) => ({
      t: f.t,
      state: f.data.state,
      attempt: f.data.attempt,
      maxAttempts: f.data.max_attempts,
      nextRetryInMs: f.data.next_retry_in_ms,
    }));
}

/** reach:state frames, in order. */
export function reachTransitions(frames) {
  return frames
    .filter((f) => f.event === "reach:state" && f.data && typeof f.data.state === "string")
    .sort(byTime)
    .map((f) => ({ t: f.t, state: f.data.state, lastOK: f.data.last_ok_unix_ms ?? 0, failures: f.data.failures ?? 0 }));
}

/**
 * When the frontend was first told the backend could not reach Spotify: the
 * instant aria.fm-a8t's "~15s" is about.
 */
export function unreachableAt(frames) {
  const t = reachTransitions(frames).find((x) => x.state === "lost");
  return t ? t.t : null;
}

/** First return to `ok` after the outage was reported. */
export function reachableAgainAt(frames) {
  const u = unreachableAt(frames);
  if (u === null) return null;
  const t = reachTransitions(frames).find((x) => x.t > u && x.state === "ok");
  return t ? t.t : null;
}

/**
 * When the frontend was first told the session was gone. This is the instant
 * the banner's own state machine starts from, and it is NOT the instant the
 * network was cut.
 */
export function dropAt(frames) {
  const t = transitions(frames).find((x) => DOWN_STATES.has(x.state));
  return t ? t.t : null;
}

/** First return to `connected` after the drop, i.e. the reconnect landing. */
export function reconnectedAt(frames) {
  const d = dropAt(frames);
  if (d === null) return null;
  const t = transitions(frames).find((x) => x.t > d && x.state === "connected");
  return t ? t.t : null;
}

/**
 * What a person watching the window would have seen, from the 2Hz samples.
 * When no sample carried a banner, every time is null rather than 0 so
 * "appeared at offset 0" and "never appeared" stay distinct.
 */
export function bannerSpan(samples, kinds = null) {
  const seen = samples.filter((s) => s.banner && (!kinds || kinds.has(s.banner)));
  if (seen.length === 0) {
    return { shown: false, firstAt: null, firstKind: null, lastAt: null, kinds: [], samples: 0, clearedAt: null, clearReason: "the banner never appeared in any sample" };
  }
  const firstAt = seen[0].t;
  const lastAt = seen[seen.length - 1].t;
  const after = samples.find((s) => s.t > lastAt && !s.banner);
  return {
    shown: true,
    firstAt,
    firstKind: seen[0].banner,
    lastAt,
    kinds: [...new Set(seen.map((s) => s.banner))],
    samples: seen.length,
    clearedAt: after ? after.t : null,
    clearReason: after ? null : "the run ended with the banner still on screen — no sample observed it clear",
  };
}

const delta = (from, to) => (from === null || to === null ? null : to - from);

/**
 * When the outage ended: lifted early, or the cut expired. The expiry counts
 * so a late drop can be placed inside or after the outage.
 */
export function outageEnd(run) {
  if (run.restoredAt) return { t: run.restoredAt, how: "restored early, on the drop" };
  if (run.cutAt && run.secs) return { t: run.cutAt + Number(run.secs) * 1000, how: `the ${run.secs}s cut expired` };
  return { t: null, how: "unknown" };
}

/**
 * The whole reduction. `run` is a parsed out.json from outage-observe.mjs.
 */
export function timeline(run) {
  const frames = run.frames || [];
  const samples = run.samples || [];
  const cut = run.cutAt ?? null;
  const drop = run.dropAt ?? dropAt(frames);
  const restored = run.restoredAt ?? null;
  const back = reconnectedAt(frames);
  const end = outageEnd(run);
  // `banner` is every strip on screen; `actionable` narrows to OUTAGE_BANNERS.
  // The gap between them is a finding of its own.
  const banner = bannerSpan(samples);
  const actionable = bannerSpan(samples, OUTAGE_BANNERS);
  const unreachable = unreachableAt(frames);
  const reachBack = reachableAgainAt(frames);
  return {
    cutAt: cut,
    dropAt: drop,
    restoredAt: restored,
    reconnectedAt: back,
    transitions: transitions(frames),
    reachTransitions: reachTransitions(frames),
    banner,
    actionable,
    actionableAfterCutMs: delta(cut, actionable.firstAt),
    actionableAfterDropMs: delta(drop, actionable.firstAt),
    // THE NUMBER THE TICKET ASKS FOR: how long after the cut the frontend
    // was told Spotify was unreachable.
    unreachableAt: unreachable,
    unreachableAfterCutMs: delta(cut, unreachable),
    reachableAgainAt: reachBack,
    reachRecoveredAfterOutageEndMs: delta(end.t, reachBack),
    // The two claims, kept apart.
    bannerAfterCutMs: delta(cut, banner.firstAt),
    bannerAfterDropMs: delta(drop, banner.firstAt),
    // How long the buffer kept the app playing after the cut.
    dropAfterCutMs: delta(cut, drop),
    reconnectAfterRestoreMs: delta(restored, back),
    bannerClearedAfterReconnectMs: delta(back, banner.clearedAt),
    // A drop after the network is back reconnects instantly and answers
    // nothing about the outage.
    outageEndedAt: end.t,
    outageEndedHow: end.how,
    reconnectAfterOutageEndMs: delta(end.t, back),
    dropWasInsideOutage: drop === null || end.t === null ? null : drop < end.t,
  };
}

const secs = (ms) => (ms === null ? "n/a" : `${(ms / 1000).toFixed(1)}s`);

/**
 * A signed offset, rendered in words so a negative one is not read as a
 * measurement error. Negatives are real: `connecting` raises its own strip
 * before the drop, and entering `reconnecting` hides it under the 4000ms
 * reveal delay before the reconnect lands.
 */
const rel = (ms, after, before) =>
  ms === null ? "n/a" : ms >= 0 ? `${secs(ms)} ${after}` : `${secs(-ms)} ${before}`;

/** Human-readable report. Every "n/a" is a thing that did not happen. */
export function render(tl) {
  const L = [];
  L.push(`cut applied .............. t+0`);
  L.push(`REPORTED UNREACHABLE ..... ${secs(tl.unreachableAfterCutMs)} after the cut   <- the ticket's "~15s"`);
  L.push(`session reported down .... ${secs(tl.dropAfterCutMs)} after the cut   (a lagging indicator: 357.7s / 530.8s / never, measured)`);
  L.push(`outage ended ............. ${secs(delta(tl.cutAt, tl.outageEndedAt))} after the cut (${tl.outageEndedHow})`);
  L.push(`drop happened during the outage: ${tl.dropWasInsideOutage === null ? "unknown" : tl.dropWasInsideOutage ? "YES" : "NO — it dropped after the network was already back"}`);
  L.push("");
  L.push(`banner appeared .......... ${tl.banner.shown ? `YES (${tl.banner.kinds.join(", ")}), in ${tl.banner.samples} samples` : "NO — never, in any sample"}`);
  L.push(`  ... vs the cut ......... ${rel(tl.bannerAfterCutMs, "after it", "BEFORE it")}   <- the ticket's "~15s", measured from the cable`);
  L.push(`  ... vs the drop ........ ${rel(tl.bannerAfterDropMs, "after it", "BEFORE the drop was reported")}`);
  L.push(`  ... of which actionable  ${tl.actionable.shown ? `YES (${tl.actionable.kinds.join(", ")}), ${rel(tl.actionableAfterCutMs, "after the cut", "BEFORE the cut")}` : "NONE — every strip shown was the bare \"Connecting…\", with no attempt count, no countdown and nothing to do"}`);
  L.push(`reconnected .............. ${secs(tl.reconnectAfterOutageEndMs)} after the outage ended`);
  L.push(`reachability recovered ... ${secs(tl.reachRecoveredAfterOutageEndMs)} after the outage ended`);
  L.push(`banner cleared ........... ${tl.banner.clearedAt ? rel(tl.bannerClearedAfterReconnectMs, "after the reconnect", "BEFORE the reconnect — so the reconnect is not what cleared it") : `NO — ${tl.banner.clearReason}`}`);
  L.push("");
  L.push("reach:state transitions:");
  if (tl.reachTransitions.length === 0) {
    L.push("  none — the backend never said anything about whether it could reach Spotify");
  }
  for (const x of tl.reachTransitions) {
    const d = delta(tl.cutAt, x.t);
    const at = d === null ? "t+?" : d < 0 ? `t-${secs(-d)}` : `t+${secs(d)}`;
    L.push(`  ${at.padStart(9)}  ${x.state}${x.failures ? ` (${x.failures} failed polls)` : ""}`);
  }
  L.push("");
  L.push("session:state transitions:");
  for (const x of tl.transitions) {
    // With --cut-on-restart a transition can precede the cut.
    const d = delta(tl.cutAt, x.t);
    const at = d === null ? "t+?" : d < 0 ? `t-${secs(-d)}` : `t+${secs(d)}`;
    L.push(`  ${at.padStart(9)}  ${x.state}${x.state === "reconnecting" ? ` attempt ${x.attempt}/${x.maxAttempts} next_retry ${x.nextRetryInMs}ms` : ""}`);
  }
  return L.join("\n");
}

// CLI: node scripts/outage-timeline.mjs <out.json>
if (process.argv[1] && process.argv[1].endsWith("outage-timeline.mjs")) {
  const fs = await import("node:fs");
  const run = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
  console.log(render(timeline(run)));
}
