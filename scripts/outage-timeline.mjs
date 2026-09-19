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
export function bannerSpan(samples) {
  const seen = samples.filter((s) => s.banner);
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
  const banner = bannerSpan(samples);
  return {
    cutAt: cut,
    dropAt: drop,
    restoredAt: restored,
    reconnectedAt: back,
    transitions: transitions(frames),
    banner,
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
    outageEndedAt: end.t,
    outageEndedHow: end.how,
    reconnectAfterOutageEndMs: delta(end.t, back),
    dropWasInsideOutage: drop === null || end.t === null ? null : drop < end.t,
  };
}

const secs = (ms) => (ms === null ? "n/a" : `${(ms / 1000).toFixed(1)}s`);

/** Human-readable report. Every "n/a" is a thing that did not happen. */
export function render(tl) {
  const L = [];
  L.push(`cut applied .............. t+0`);
  L.push(`session reported down .... ${secs(tl.dropAfterCutMs)} after the cut`);
  L.push(`outage ended ............. ${secs(delta(tl.cutAt, tl.outageEndedAt))} after the cut (${tl.outageEndedHow})`);
  L.push(`drop happened during the outage: ${tl.dropWasInsideOutage === null ? "unknown" : tl.dropWasInsideOutage ? "YES" : "NO — it dropped after the network was already back"}`);
  L.push("");
  L.push(`banner appeared .......... ${tl.banner.shown ? `YES (${tl.banner.kinds.join(", ")}), in ${tl.banner.samples} samples` : "NO — never, in any sample"}`);
  L.push(`  ... after the cut ...... ${secs(tl.bannerAfterCutMs)}   <- the ticket's "~15s", measured from the cable`);
  L.push(`  ... after the drop ..... ${secs(tl.bannerAfterDropMs)}   <- measured from when the app was told`);
  L.push(`reconnected .............. ${secs(tl.reconnectAfterOutageEndMs)} after the outage ended`);
  L.push(`banner cleared ........... ${tl.banner.clearedAt ? `${secs(tl.bannerClearedAfterReconnectMs)} after the reconnect` : `NO — ${tl.banner.clearReason}`}`);
  L.push("");
  L.push("session:state transitions:");
  for (const x of tl.transitions) {
    L.push(`  t+${secs(delta(tl.cutAt, x.t)).padStart(7)}  ${x.state}${x.state === "reconnecting" ? ` attempt ${x.attempt}/${x.maxAttempts} next_retry ${x.nextRetryInMs}ms` : ""}`);
  }
  return L.join("\n");
}

// CLI: node scripts/outage-timeline.mjs <out.json>
if (process.argv[1] && process.argv[1].endsWith("outage-timeline.mjs")) {
  const fs = await import("node:fs");
  const run = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
  console.log(render(timeline(run)));
}
