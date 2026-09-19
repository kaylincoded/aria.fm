// outage-timeline.mjs — reduce an outage recording to the two numbers
// aria.fm-a8t is actually about (aria.fm-a8t, aria.fm-o8dt).
//
// The acceptance test on the ticket is a pair of timings:
//
//   "pull the network cable mid-playback -> banner appears within ~15s"
//   "restore network -> banner clears"
//
// Both are deltas, and which instant they are measured FROM is the whole
// question. With audio playing, the network going away and the librespot
// session noticing are minutes apart — the read-ahead buffer and the on-disk
// cache keep the music going — so "within 15s of the cut" and "within 15s of
// the drop" are different claims with different answers. This module reports
// both, separately, and never collapses them into one verdict.
//
// Rules it will not break:
//   - The banner reading comes from the in-page DOM samples, which are read
//     live at 2Hz. Frames say what the backend SENT; only the DOM says what a
//     person would have seen.
//   - "cleared" requires a sample that saw the banner gone AFTER a sample that
//     saw it. A run that ended while the banner was still up did not observe a
//     clear, and says so rather than reporting the last sample as one.

/** Session lifecycle states that mean the link is not up. */
export const DOWN_STATES = new Set(["reconnecting", "disconnected"]);

/**
 * The banner kinds that tell the user something.
 *
 * `unreachable` is the one aria.fm-o8dt's fix added, and for a plain cable
 * pull it is the ONLY one reachable: the librespot session stays `connected`
 * throughout, so none of the session-driven kinds can fire. Runs 1-3 showed
 * no banner at all for exactly that reason.
 *
 * `connecting` is deliberately NOT in here. It was on screen for almost the
 * whole of run 5 and it carries no attempt count, no countdown and nothing to
 * do — scoring it as "the banner appeared" is how a run that told the user
 * nothing useful would pass.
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
 * When the frontend was first told the backend could not reach Spotify.
 *
 * This is the instant aria.fm-a8t's "~15s" is actually about, and before the
 * fix there was no frame that could carry it: the whole defect was that the
 * backend knew (a timed-out poll every 15 seconds, in its own log) and said
 * nothing.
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
 *
 * `shown` is false when no sample ever carried a banner — and in that case
 * every derived time is null rather than 0, because "it appeared at offset 0"
 * and "it never appeared" must not render the same way.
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
 * The last instant the recording can speak for. An unfinished teardown has no
 * end, so the only honest thing to measure it against is how long the run went
 * on watching — never the end of the outage, which would quietly report a hang
 * as having lasted exactly as long as the cut.
 */
function lastSeen(run) {
  const ts = [...(run.frames || []), ...(run.samples || [])].map((x) => x.t).filter((t) => typeof t === "number");
  return ts.length ? Math.max(...ts) : null;
}

/**
 * The teardown that was asked for, and whether it ever finished.
 *
 * `aria.fm-l4h5`: a session restart requested during an outage stopped the
 * player and then never completed. `spirc`'s shutdown handler hands the state
 * back to the access point before it marks itself down, and with the AP
 * blackholed that request never returned — so `connect:ended` never fired, the
 * app kept reporting `connected`, and there was nothing on the session axis to
 * see. Run 1 of aria.fm-l4h5 measured 3m49s of it, across the restore.
 *
 * The claim is therefore about an ABSENCE, and an absence can only be measured
 * from the moment the teardown was asked for. Newer recordings carry
 * `restartRequestedAt` from the harness; older ones do not, so the anchor falls
 * back to the `player:paused` frame that the teardown's own `handle_pause`
 * produces — the first thing a caller can see of a stop it requested. Which
 * anchor was used is reported rather than assumed, because the fallback is also
 * what a USER pausing would produce, and a reader has to be able to tell.
 */
export function teardown(run) {
  const frames = (run.frames || []).slice().sort(byTime);
  const ended = frames.find((f) => f.event === "connect:ended") ?? null;
  let requestedAt = run.restartRequestedAt ?? null;
  let anchor = requestedAt === null ? null : "the harness recorded when it asked";
  if (requestedAt === null) {
    const paused = frames.filter(
      (f) => f.event === "player:paused" && (ended === null || f.t <= ended.t),
    );
    const last = paused[paused.length - 1];
    if (last) {
      requestedAt = last.t;
      anchor = "inferred from the `player:paused` the teardown emits";
    }
  }
  if (requestedAt === null) {
    return { requestedAt: null, anchor: "no teardown was requested in this run", endedAt: null, ms: null, finished: null };
  }
  const end = ended && ended.t >= requestedAt ? ended.t : null;
  return {
    requestedAt,
    anchor,
    endedAt: end,
    ms: end === null ? null : end - requestedAt,
    finished: end !== null,
  };
}

/**
 * When the outage actually ended, and how.
 *
 * An outage ends either because it was lifted early or because the cut ran out
 * its clock. Both are real endings, and a run that only knows about the first
 * cannot say whether a late drop happened during the outage or after it — which
 * is the exact distinction three inconclusive runs turned on. So the expiry
 * counts too.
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
  // Two spans, deliberately.
  //
  // `banner` is every strip that was physically on screen, which is what a
  // record of the run has to be able to quote. `actionable` narrows to the
  // kinds that tell the user something — and the gap between them is a
  // finding in its own right. For almost the whole of run 5 the strip on
  // screen read "Connecting to Spotify…": no attempt count, no countdown, no
  // explanation, nothing to do. The one with the affordances was up for 1.0
  // second.
  const banner = bannerSpan(samples);
  const actionable = bannerSpan(samples, OUTAGE_BANNERS);
  const unreachable = unreachableAt(frames);
  const reachBack = reachableAgainAt(frames);
  const td = teardown(run);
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
    // THE NUMBER THE TICKET ASKS FOR. How long after the cable came out the
    // frontend was told the backend could not reach Spotify. Measured live
    // before the fix as 357.7s, 530.8s, and never — and those are session
    // drops, because there was no other signal to measure.
    unreachableAt: unreachable,
    unreachableAfterCutMs: delta(cut, unreachable),
    reachableAgainAt: reachBack,
    reachRecoveredAfterOutageEndMs: delta(end.t, reachBack),
    // The two claims, kept apart.
    bannerAfterCutMs: delta(cut, banner.firstAt),
    bannerAfterDropMs: delta(drop, banner.firstAt),
    // How long the app played on regardless — the buffer's contribution, and
    // the reason the first number is not the second.
    dropAfterCutMs: delta(cut, drop),
    reconnectAfterRestoreMs: delta(restored, back),
    bannerClearedAfterReconnectMs: delta(back, banner.clearedAt),
    // A drop that happened after the network was already back is the shape
    // that made three earlier runs unable to answer anything: the reconnect
    // then succeeds immediately because there is nothing wrong any more.
    // The teardown, as its own axis. It is not the session drop: a drop is
    // something the network did TO the app, and this is something the app was
    // asked to do and may not have finished (aria.fm-l4h5).
    teardown: td,
    teardownRequestedAfterCutMs: delta(cut, td.requestedAt),
    // How long the app was left describing a session it had already stopped.
    // Null when the teardown finished; that case is `teardown.ms`.
    teardownUnfinishedForMs:
      td.requestedAt === null || td.finished ? null : delta(td.requestedAt, lastSeen(run)),
    outageEndedAt: end.t,
    outageEndedHow: end.how,
    reconnectAfterOutageEndMs: delta(end.t, back),
    dropWasInsideOutage: drop === null || end.t === null ? null : drop < end.t,
  };
}

const secs = (ms) => (ms === null ? "n/a" : `${(ms / 1000).toFixed(1)}s`);

/**
 * A signed offset, rendered so the sign cannot be read as a typo.
 *
 * Run 5 produced two negative ones and both are real: the banner went up 6.9s
 * BEFORE the first `reconnecting` frame (the teardown put the session into
 * `connecting`, which raises its own strip), and it came down 1.5s BEFORE the
 * reconnect landed (entering `reconnecting` hides the strip again under the
 * 4000ms reveal delay, so the clear was not the reconnect's doing). Printing
 * "-6.9s after the drop" invites both to be read as measurement errors and
 * dismissed, when each one names a distinct piece of the behaviour.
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
  L.push(`teardown requested ....... ${tl.teardown.requestedAt === null ? "n/a — none was asked for" : `${rel(tl.teardownRequestedAfterCutMs, "after the cut", "BEFORE the cut")} (${tl.teardown.anchor})`}`);
  L.push(`  ... session ended ...... ${
    tl.teardown.requestedAt === null
      ? "n/a"
      : tl.teardown.finished
        ? `${secs(tl.teardown.ms)} later`
        : `NEVER — no connect:ended in the ${secs(tl.teardownUnfinishedForMs)} the run kept watching (aria.fm-l4h5)`
  }`);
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
    // A transition can precede the cut — with --cut-on-restart the teardown
    // is deliberately a moment earlier — so the sign lives in the label
    // rather than turning "t+" into "t+ -".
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
