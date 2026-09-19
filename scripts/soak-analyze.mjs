// soak-analyze.mjs — the arithmetic that decides whether a playback soak
// covered what it claims to cover (aria.fm-0fdd, the gap aria.fm-e45f left
// open on aria.fm-2ve).
//
// Pure functions over recorded data. No I/O, no clock, no browser — so the
// thing that decides PASS or FAIL can be tested with synthetic inputs, and
// every check can be shown failing on demand. scripts/soak-analyze.test.mjs
// does exactly that, one red case per check.
//
// WHY A SOAK NEEDS THIS MORE THAN A TWO-MINUTE RUN DOES.
// A transport proof fails loudly: a command goes out, the wrong thing comes
// back. A soak's failure mode is the opposite — it sits for an hour and
// reports nothing wrong, and a run whose checks were never wired up produces
// the identical output. So the checks here are written to be *falsifiable
// first*: each one names the data it needs, refuses to return `pass` when
// that data is missing, and has a red test standing behind it.
//
// THE STALENESS RULE, INHERITED. scripts/outage-view.mjs exists because
// aria.fm-tebo's harness printed `playing=true` for 152 seconds in which no
// frame arrived — it echoed the last thing it heard, which is what the
// now-playing bar was doing and what the run was supposed to catch. Every
// judgement below about "the backend says it is playing" is bounded by that
// rule: a `playback:state` older than STALE_AFTER_MS says nothing about now.
//
// THE THIRD CHANNEL IS LOAD-BEARING AND CAN ITSELF DIE. A dead recorder and
// a silent app produce byte-identical evidence: no loud samples. Conflating
// them would let the strongest claim in this file ("audio was still coming
// out at minute sixty") be satisfied by an instrument that stopped at minute
// three. So audio coverage is computed first and separately, spans where the
// recorder was not producing windows are UNKNOWN rather than silent, and a
// check that needs those spans returns `inconclusive`, never `pass`.
import { STALE_AFTER_MS } from "./outage-view.mjs";

export { STALE_AFTER_MS };

/**
 * Digital silence, in dBFS RMS over a 100 ms window.
 *
 * The capture is a null sink's monitor: when aria-server writes nothing, or
 * writes zeros (which is what SetVolume(0) makes it do), the monitor reads
 * -inf. Live music does dip, but a 100 ms window of real audio essentially
 * never lands below -80 dB — the quietest settled dwell in the C-1 artifact
 * was -46.3 dB at 20% volume. So -80 separates "the app emitted nothing"
 * from "the music got quiet" with two orders of magnitude to spare, and does
 * not depend on the track.
 */
export const SILENT_DB = -80;

/**
 * How long the audio may be silent while the backend claims to be playing
 * before it counts as an incident.
 *
 * Three seconds: far below the "full playback stop" aria.fm-2ve describes,
 * which does not end, and above any dropout that would not be audible as a
 * fault.
 */
export const SILENCE_INCIDENT_MS = 3000;

/**
 * The longest silence that can still be called a track transition rather than
 * a stop.
 *
 * SET FROM A MEASUREMENT, AND THE MEASUREMENT CONTRADICTED THE GUESS. The
 * first version of this file had no such concept: the incident threshold's
 * comment asserted that "a track change drops the ring and librespot fades
 * in, which reads as a few hundred milliseconds of silence". The 62-minute
 * soak of 2026-09-19 measured all nineteen of its transitions and they are
 * 0.6 s to 5.0 s of DIGITAL silence, median about 2.1 s. Three of them
 * therefore tripped a check meant for a thirty-minute stop.
 *
 * Ten seconds is twice the longest that run measured.
 */
export const TRANSITION_GRACE_MS = 10000;

/**
 * How close to the END of a silence its terminating event must land.
 *
 * WHICH END, AND WHY IT IS THE END. The obvious reading of "a gap at a track
 * boundary" is that `player:end-of-track` fires when the audio stops. It does
 * not. Across fifteen consecutive gaps in that soak the event fired at the
 * moment the silence ENDED — `eot - silenceEnd` was within ±0.4 s every time,
 * always simultaneous with `player:track-changed`, while its offset from the
 * silence START ranged over 0.8 s to 4.8 s. The audio stops, and some seconds
 * later the event and the next track's audio arrive together.
 *
 * That is a much better discriminator than a window around the start, and it
 * is better in the direction that matters. aria.fm-2ve in its own words is a
 * track ending and the next one never coming, with `EndOfTrack` swallowed —
 * a silence with NO event at its end. Requiring the event to terminate the
 * gap excuses exactly the transitions and none of the stops; a window around
 * the start would have excused a stop for beginning in the wrong place.
 */
export const TRANSITION_EVENT_TOLERANCE_MS = 1500;

/**
 * The largest gap in the PCM record that still counts as continuous coverage.
 *
 * parec writes steadily; a gap this long means the recorder was not running,
 * not that the app was quiet. Spans inside such a gap are UNKNOWN.
 */
export const AUDIO_GAP_MS = 2000;

/**
 * How long `progress_ms` may stand still on one track, while the backend says
 * it is playing, before it is a stall.
 *
 * The emit loop polls at 2s and only emits on change, so two identical
 * readings are ordinary. Fifteen seconds of a frozen counter with is_playing
 * true is not, and it is the shape a swallowed stop leaves in channel 1 when
 * the cloud poll keeps answering.
 */
export const PROGRESS_STALL_MS = 15000;

/**
 * How long the now-playing bar may disagree with the backend before it counts
 * as the UI having lost touch with reality.
 *
 * A track change has to cross the websocket, re-render and repaint; the C-1
 * artifact measured that at 315-379 ms worst case. Five seconds is an order
 * of magnitude of slack, so a mismatch that survives it is not latency.
 */
export const UI_SETTLE_MS = 5000;

/** Heartbeat topic. Its absence separates "the socket died" from "the backend stopped saying anything". */
export const HEARTBEAT = "aria:heartbeat";

/** The three events aria.fm-2ve says librespot-ffi swallows. */
export const NAMED_EVENTS = ["player:stopped", "player:unavailable", "player:end-of-track"];

/**
 * The subset of those that would ANNOUNCE a stop.
 *
 * `player:end-of-track` is deliberately not here, and the first draft of this
 * file got that wrong in a way its own test caught: a soak fires end-of-track
 * at every natural track boundary, so a window wide enough to contain a
 * ten-minute outage contains two or three of them, and an outage that
 * surfaced as NOTHING scored as "an event reached the frontend". A track
 * ending is not a stop being reported. Only these two are.
 */
export const STOP_EVENTS = ["player:stopped", "player:unavailable"];

/**
 * How close to the start of a halt a stop event has to land to count as
 * having announced it.
 *
 * The Go side emits on receipt of the FFI callback (app/app.go
 * handleLibrespotEvent), and the emit loop is 2s, so a working path is
 * sub-second. Ten seconds is generous; anything later is a different event
 * about a different thing.
 */
export const STOP_SURFACES_WITHIN_MS = 10000;

const byT = (a, b) => a.t - b.t;
const sum = (xs) => xs.reduce((a, b) => a + b, 0);

// ---------------------------------------------------------------------------
// Spans. A span is {from, to} in epoch ms, half-open, always from <= to.
// ---------------------------------------------------------------------------

/** Merge overlapping or touching spans. Input need not be sorted. */
export function mergeSpans(spans) {
  const s = [...spans].filter((x) => x.to > x.from).sort((a, b) => a.from - b.from);
  const out = [];
  for (const x of s) {
    const last = out[out.length - 1];
    if (last && x.from <= last.to) last.to = Math.max(last.to, x.to);
    else out.push({ from: x.from, to: x.to });
  }
  return out;
}

/** Intersection of two span lists. */
export function intersectSpans(a, b) {
  const A = mergeSpans(a), B = mergeSpans(b);
  const out = [];
  let i = 0, j = 0;
  while (i < A.length && j < B.length) {
    const from = Math.max(A[i].from, B[j].from);
    const to = Math.min(A[i].to, B[j].to);
    if (to > from) out.push({ from, to });
    if (A[i].to < B[j].to) i++; else j++;
  }
  return out;
}

/** a minus b. */
export function subtractSpans(a, b) {
  const B = mergeSpans(b);
  const out = [];
  for (const x of mergeSpans(a)) {
    let cur = [{ ...x }];
    for (const y of B) {
      const next = [];
      for (const c of cur) {
        if (y.to <= c.from || y.from >= c.to) { next.push(c); continue; }
        if (y.from > c.from) next.push({ from: c.from, to: y.from });
        if (y.to < c.to) next.push({ from: y.to, to: c.to });
      }
      cur = next;
    }
    out.push(...cur);
  }
  return out;
}

export const spanMs = (spans) => sum(mergeSpans(spans).map((s) => s.to - s.from));

// ---------------------------------------------------------------------------
// Channel 3: the PCM record, and where it does not exist.
// ---------------------------------------------------------------------------

/**
 * Spans in which the recorder was demonstrably producing windows.
 *
 * This is computed BEFORE anything is said about silence, and it is the
 * reason a dead recorder cannot read as a silent app. `windowMs` is the
 * nominal window length, so the last window's span extends past its own
 * timestamp.
 */
export function audioCoverage(rms, windowMs = 100, maxGapMs = AUDIO_GAP_MS) {
  const s = [...rms].sort(byT);
  if (!s.length) return [];
  const out = [];
  let from = s[0].t, prev = s[0].t;
  for (const r of s.slice(1)) {
    if (r.t - prev > maxGapMs) { out.push({ from, to: prev + windowMs }); from = r.t; }
    prev = r.t;
  }
  out.push({ from, to: prev + windowMs });
  return mergeSpans(out);
}

/** Spans of digital silence in the PCM record. Only meaningful inside audioCoverage(). */
export function silentSpans(rms, silentDb = SILENT_DB, windowMs = 100) {
  const s = [...rms].sort(byT);
  const out = [];
  let from = null, prev = null;
  for (const r of s) {
    const quiet = !(r.db > silentDb); // -Infinity and NaN are both "not above"
    if (quiet && from === null) from = r.t;
    if (!quiet && from !== null) { out.push({ from, to: prev + windowMs }); from = null; }
    prev = r.t;
  }
  if (from !== null) out.push({ from, to: prev + windowMs });
  return mergeSpans(out);
}

// ---------------------------------------------------------------------------
// Channel 1: what the backend claimed, bounded by how long it may be believed.
// ---------------------------------------------------------------------------

/**
 * Spans in which a FRESH `playback:state` said is_playing.
 *
 * Each frame vouches for itself and for at most staleAfterMs afterwards. That
 * is the outage-view rule applied to a span rather than to a log line: the
 * backend saying "playing" at 12:00:00 is not the backend saying "playing" at
 * 12:02:00, and a soak is exactly the length of run where the difference
 * decides the answer.
 */
export function backendPlayingSpans(frames, staleAfterMs = STALE_AFTER_MS) {
  const st = frames.filter((f) => f.event === "playback:state").sort(byT);
  const out = [];
  for (let i = 0; i < st.length; i++) {
    if (!st[i].data?.is_playing) continue;
    const next = st[i + 1]?.t ?? Infinity;
    out.push({ from: st[i].t, to: Math.min(next, st[i].t + staleAfterMs) });
  }
  return mergeSpans(out);
}

/** Gaps between consecutive frames of a topic that exceed maxGapMs. */
export function topicGaps(frames, event, from, to, maxGapMs) {
  const s = frames.filter((f) => f.event === event && f.t >= from && f.t <= to).sort(byT);
  const out = [];
  let prev = from;
  for (const f of s) {
    if (f.t - prev > maxGapMs) out.push({ from: prev, to: f.t });
    prev = f.t;
  }
  if (to - prev > maxGapMs) out.push({ from: prev, to });
  return out;
}

/**
 * Spans where is_playing held, the track did not change, and progress_ms did
 * not advance — the shape a stop leaves in channel 1 when something upstream
 * keeps answering.
 */
export function progressStalls(frames, stallMs = PROGRESS_STALL_MS) {
  const st = frames.filter((f) => f.event === "playback:state").sort(byT);
  const out = [];
  let anchor = null;
  for (const f of st) {
    const d = f.data || {};
    const uri = d.item?.uri ?? d.item?.name ?? null;
    const prog = d.progress_ms ?? null;
    if (!d.is_playing || prog === null) { anchor = null; continue; }
    if (!anchor || anchor.uri !== uri || prog > anchor.prog) { anchor = { t: f.t, uri, prog }; continue; }
    if (f.t - anchor.t >= stallMs) out.push({ from: anchor.t, to: f.t, uri, progressMs: prog });
  }
  // One span per stall, not one per frame inside it.
  const merged = [];
  for (const x of out) {
    const last = merged[merged.length - 1];
    if (last && x.from === last.from) last.to = x.to;
    else merged.push({ ...x });
  }
  return merged;
}

// ---------------------------------------------------------------------------
// Channel 2: what the user was shown, against what the backend believed.
// ---------------------------------------------------------------------------

const lastAtOrBefore = (xs, t) => { let o = null; for (const x of xs) { if (x.t <= t) o = x; else break; } return o; };

/**
 * Spans in which the bar contradicted a fresh backend reading for longer than
 * settleMs.
 *
 * Two contradictions are checked, because they fail differently: the TITLE
 * (the bar naming a track the backend has moved off) and the GLYPH (the bar
 * offering Pause — i.e. claiming to be playing — while the backend says it is
 * not, or the reverse). A stale bar shows the first; a frozen render shows the
 * second.
 */
export function uiMismatches(frames, samples, settleMs = UI_SETTLE_MS, staleAfterMs = STALE_AFTER_MS) {
  const st = frames.filter((f) => f.event === "playback:state").sort(byT);
  const sm = [...samples].sort(byT);
  const raw = [];
  for (const s of sm) {
    const f = lastAtOrBefore(st, s.t);
    if (!f || s.t - f.t > staleAfterMs) continue; // no fresh truth to compare against
    const d = f.data || {};
    const name = d.item?.name ?? null;
    const text = s.barText ?? "";
    const problems = [];
    if (name && text && !text.includes(name)) problems.push("title");
    const shouldOfferPause = d.is_playing === true;
    if (s.playLabel && shouldOfferPause && s.playLabel !== "Pause") problems.push("glyph");
    if (s.playLabel && d.is_playing === false && s.playLabel !== "Resume") problems.push("glyph");
    if (problems.length) raw.push({ t: s.t, problems, barText: text, backendTrack: name, backendPlaying: d.is_playing });
  }
  // Group consecutive disagreeing samples; report only groups that outlive
  // the settle window, so a round-trip is never reported as a defect.
  const groups = [];
  for (const r of raw) {
    const last = groups[groups.length - 1];
    if (last && r.t - last.lastT <= 2000) { last.lastT = r.t; last.n++; }
    else groups.push({ from: r.t, lastT: r.t, n: 1, ...r });
  }
  return groups.filter((g) => g.lastT - g.from > settleMs)
    .map((g) => ({ from: g.from, to: g.lastT, samples: g.n, problems: g.problems, barText: g.barText, backendTrack: g.backendTrack }));
}

// ---------------------------------------------------------------------------
// The ledger.
// ---------------------------------------------------------------------------

/** Every websocket topic seen, with counts, plus the three named events called out. */
export function eventLedger(frames) {
  const counts = {};
  for (const f of frames) counts[f.event] = (counts[f.event] || 0) + 1;
  const named = {};
  for (const n of NAMED_EVENTS) named[n] = frames.filter((f) => f.event === n).map((f) => f.t);
  return { counts, named };
}

/** Distinct consecutive track names seen in playback:state, with the time each became current. */
export function trackTimeline(frames) {
  const out = [];
  for (const f of frames.filter((x) => x.event === "playback:state").sort(byT)) {
    const name = f.data?.item?.name ?? null;
    if (!name) continue;
    if (!out.length || out[out.length - 1].name !== name) out.push({ t: f.t, name, uri: f.data?.item?.uri ?? null });
  }
  return out;
}

// ---------------------------------------------------------------------------
// The whole verdict.
// ---------------------------------------------------------------------------

const PASS = "pass", FAIL = "fail", INCONCLUSIVE = "inconclusive", NOT_EXERCISED = "not-exercised";
export const STATUSES = { PASS, FAIL, INCONCLUSIVE, NOT_EXERCISED };

/**
 * @param {object} b bundle
 * @param {{t:number,event:string,data:any}[]} b.frames websocket frames
 * @param {{t:number,barText?:string,playLabel?:string}[]} b.samples DOM samples
 * @param {{t:number,db:number}[]} b.rms 100 ms RMS windows from the PCM capture
 * @param {number} b.startedAt soak start (epoch ms)
 * @param {number} b.endedAt soak end (epoch ms)
 * @param {{name:string,from:number,to:number}[]} [b.phases] named phases; "soak" is the asserted body of the run
 * @param {number} [b.requiredMinutes] the coverage the issue asks for
 */
export function analyze(b) {
  const requiredMinutes = b.requiredMinutes ?? 60;
  const phases = b.phases ?? [];
  const soakPhase = phases.find((p) => p.name === "soak");
  const body = soakPhase ? { from: soakPhase.from, to: soakPhase.to } : { from: b.startedAt, to: b.endedAt };
  const checks = [];
  const add = (id, name, status, detail, extra = {}) => checks.push({ id, name, status, detail, ...extra });

  const rms = b.rms ?? [];
  const frames = b.frames ?? [];
  const samples = b.samples ?? [];

  // --- I0: the instruments, before anything that depends on them. --------
  const cov = intersectSpans(audioCoverage(rms), [body]);
  const covMs = spanMs(cov);
  const bodyMs = Math.max(0, body.to - body.from);
  const audioHoles = subtractSpans([body], cov);
  if (!rms.length) {
    add("I0-audio", "PCM recorder produced windows", FAIL, "no RMS windows at all — the independent channel did not run, so nothing below about audio can be believed");
  } else if (bodyMs > 0 && covMs / bodyMs < 0.99) {
    add("I0-audio", "PCM recorder produced windows", FAIL,
      `the recorder covered ${(covMs / 1000).toFixed(1)}s of a ${(bodyMs / 1000).toFixed(1)}s body (${((covMs / bodyMs) * 100).toFixed(1)}%); ${audioHoles.length} gap(s) are UNKNOWN, not silent`,
      { gaps: audioHoles });
  } else {
    add("I0-audio", "PCM recorder produced windows", PASS,
      `${rms.length} windows covering ${(covMs / 1000).toFixed(1)}s of ${(bodyMs / 1000).toFixed(1)}s`, { gaps: audioHoles });
  }

  const hbGaps = topicGaps(frames, HEARTBEAT, body.from, body.to, 10000);
  const hasHb = frames.some((f) => f.event === HEARTBEAT);
  add("I1-socket", "websocket stayed connected", hasHb ? (hbGaps.length ? FAIL : PASS) : FAIL,
    hasHb ? (hbGaps.length ? `${hbGaps.length} heartbeat gap(s) > 10s — the socket, not the backend, went quiet` : `heartbeats throughout`)
          : `no ${HEARTBEAT} frames at all — the frame capture was not wired up`,
    { gaps: hbGaps });

  const sampleGaps = topicGapsFromSamples(samples, body.from, body.to, 10000);
  add("I2-dom", "DOM sampler produced samples", samples.length && !sampleGaps.length ? PASS : FAIL,
    samples.length ? (sampleGaps.length ? `${sampleGaps.length} gap(s) > 10s in the DOM sample stream` : `${samples.length} samples`)
                   : "no DOM samples — channel 2 did not run",
    { gaps: sampleGaps });

  const instrumentsOk = checks.filter((c) => c.id.startsWith("I")).every((c) => c.status === PASS);

  // --- C1: did it actually run long enough? -------------------------------
  const playing = intersectSpans(backendPlayingSpans(frames), [body]);
  const asserted = intersectSpans(playing, cov); // playing AND measurable
  const assertedMin = spanMs(asserted) / 60000;
  add("C1-duration", `>= ${requiredMinutes} min of playback under all three channels`,
    assertedMin >= requiredMinutes ? PASS : FAIL,
    `${assertedMin.toFixed(1)} min in which a fresh playback:state said is_playing AND the PCM recorder was live`,
    { assertedMs: spanMs(asserted), playingMs: spanMs(playing) });

  // --- C2: the bug. Silence while the backend claims to be playing. -------
  const silent = silentSpans(rms);
  const allSilences = intersectSpans(intersectSpans(silent, playing), cov)
    .filter((s) => s.to - s.from >= SILENCE_INCIDENT_MS);
  // A transition is a gap that something ENDED. Both conditions are
  // load-bearing: the duration bound stops a permanent stop being excused for
  // where it began, and the terminating event is what a swallowed stop does
  // not have.
  const enders = frames
    .filter((f) => f.event === "player:end-of-track" || f.event === "player:track-changed")
    .map((f) => f.t).sort((a, b) => a - b);
  const isTransition = (s) => (s.to - s.from) <= TRANSITION_GRACE_MS &&
    enders.some((e) => Math.abs(e - s.to) <= TRANSITION_EVENT_TOLERANCE_MS);
  const transitions = allSilences.filter(isTransition);
  const silentWhilePlaying = allSilences.filter((s) => !isTransition(s));
  add("C2-silent-while-playing", "audio never went silent mid-track while the backend claimed to be playing",
    !instrumentsOk ? INCONCLUSIVE : silentWhilePlaying.length === 0 ? PASS : FAIL,
    (silentWhilePlaying.length === 0
      ? `0 spans of >= ${SILENCE_INCIDENT_MS / 1000}s below ${SILENT_DB} dBFS inside a fresh is_playing span`
      : `${silentWhilePlaying.length} incident(s), longest ${(Math.max(...silentWhilePlaying.map((s) => s.to - s.from)) / 1000).toFixed(1)}s`) +
    `; ${transitions.length} further span(s) of that length sat on a track boundary and are counted as transitions, not stops`,
    { incidents: silentWhilePlaying, transitions });

  // --- C3: the backend's own story. ---------------------------------------
  const stalls = progressStalls(frames).filter((s) => s.from >= body.from && s.to <= body.to);
  add("C3-progress", "progress_ms advanced whenever the backend said it was playing",
    stalls.length === 0 ? PASS : FAIL,
    stalls.length === 0 ? `no stall of >= ${PROGRESS_STALL_MS / 1000}s on a single track` : `${stalls.length} stall(s)`,
    { stalls });

  const stateGaps = topicGaps(frames, "playback:state", body.from, body.to, 30000);
  add("C3b-state-liveness", "playback:state kept arriving", stateGaps.length === 0 ? PASS : FAIL,
    stateGaps.length === 0 ? "no gap > 30s" : `${stateGaps.length} gap(s) > 30s — the backend stopped describing itself`,
    { gaps: stateGaps });

  // --- C4: the UI against reality. ----------------------------------------
  const mism = uiMismatches(frames, samples).filter((m) => m.from >= body.from && m.to <= body.to);
  add("C4-ui-truth", "the now-playing bar matched a fresh backend reading",
    mism.length === 0 ? PASS : FAIL,
    mism.length === 0 ? `no disagreement outlasting ${UI_SETTLE_MS / 1000}s` : `${mism.length} disagreement(s)`,
    { mismatches: mism });

  // --- C5: the end state, asserted positively. -----------------------------
  // The issue asks for more than "nothing crashed": at the END, audio must
  // still be coming out and the bar must still be telling the truth. Checked
  // on the last 30s of the soak body, against a fresh frame.
  const tailFrom = Math.max(body.from, body.to - 30000);
  const tail = { from: tailFrom, to: body.to };
  const tailCov = spanMs(intersectSpans([tail], cov));
  const tailWindows = rms.filter((r) => r.t >= tail.from && r.t < tail.to);
  const tailAudible = tailWindows.filter((r) => r.db > SILENT_DB).length;
  const lastState = frames.filter((f) => f.event === "playback:state" && f.t <= body.to).sort(byT).pop();
  const lastSample = samples.filter((s) => s.t <= body.to).sort(byT).pop();
  const fresh = lastState && body.to - lastState.t <= STALE_AFTER_MS;
  const endTrack = lastState?.data?.item?.name ?? null;
  const barMatches = !!(lastSample && endTrack && (lastSample.barText || "").includes(endTrack));
  const endOk = tailCov >= (tail.to - tail.from) * 0.95 && tailAudible > 0 &&
    fresh && lastState.data?.is_playing === true && barMatches && lastSample?.playLabel === "Pause";
  add("C5-end-state", "at the end: audio still emitted AND the bar still true",
    !tailWindows.length || !fresh ? INCONCLUSIVE : endOk ? PASS : FAIL,
    `last 30s: ${tailAudible}/${tailWindows.length} windows above ${SILENT_DB} dB, recorder covered ${(tailCov / 1000).toFixed(1)}s; ` +
    `final playback:state ${fresh ? `${body.to - lastState.t}ms before the end` : "STALE or absent"}, ` +
    `is_playing=${lastState?.data?.is_playing}, track=${JSON.stringify(endTrack)}, bar=${JSON.stringify(lastSample?.barText?.slice(0, 80) ?? null)}, glyph=${lastSample?.playLabel ?? null}`,
    { tailAudible, tailWindows: tailWindows.length });

  // --- C2b: an unrequested halt. The other half of the same bug. ---------
  // During the soak body the harness issues NO transport command. So a
  // transition to is_playing=false, or a blanked snapshot, is playback
  // stopping on its own. This is aria.fm-2ve's stop in the case where
  // something DID surface — freezePlayback (app/app.go) emits is_playing
  // false when EventPlayerStopped arrives, and that state would fall out of
  // C2 entirely, because the backend is no longer claiming to play.
  const halts = unrequestedHalts(frames, body);
  add("C2b-unrequested-halt", "playback never stopped on its own",
    halts.length === 0 ? PASS : FAIL,
    halts.length === 0 ? "no is_playing true->false transition in a body that issued no transport command"
                       : `${halts.length} unrequested halt(s)`,
    { halts });

  // --- C6: did a stop surface, and did anything recover? ------------------
  // Only meaningful if something went wrong. A clean soak leaves this
  // NOT EXERCISED, which is not a pass and must never be written as one.
  const incidents = [
    ...silentWhilePlaying.map((s) => ({ kind: "silent-while-claiming-playing", at: s.from, until: s.to })),
    ...halts.map((h) => ({ kind: "unrequested-halt", at: h.t, until: h.t })),
  ].sort((a, b) => a.at - b.at);

  if (incidents.length === 0) {
    add("C6-recovery", "a stop surfaced as a stop event and recovery followed", NOT_EXERCISED,
      "nothing stopped, so no part of the surfacing or recovery path was exercised — this is NOT evidence that either works");
  } else {
    const details = incidents.map((inc) => {
      const surfaced = frames.filter((f) => STOP_EVENTS.includes(f.event) &&
        f.t >= inc.at - 2000 && f.t <= inc.at + STOP_SURFACES_WITHIN_MS);
      // Reported for context only. A track boundary is not a stop report.
      const eotNearby = frames.filter((f) => f.event === "player:end-of-track" &&
        f.t >= inc.at - 2000 && f.t <= inc.at + STOP_SURFACES_WITHIN_MS);
      const resumed = rms.some((r) => r.t > inc.until && r.t < inc.until + 60000 && r.db > SILENT_DB);
      return {
        ...inc,
        surfacedEvents: surfaced.map((f) => ({ t: f.t, event: f.event, data: f.data })),
        endOfTrackNearby: eotNearby.length,
        audioReturnedWithin60s: resumed,
      };
    });
    const unannounced = details.filter((d) => d.surfacedEvents.length === 0);
    add("C6-recovery", "a stop surfaced as a stop event and recovery followed",
      unannounced.length === 0 ? PASS : FAIL,
      unannounced.length === 0
        ? `every one of ${details.length} incident(s) was announced by ${STOP_EVENTS.join(" or ")} on the wire`
        : `${unannounced.length} of ${details.length} incident(s) reached the frontend as NO stop event at all — the swallow, observed`,
      { details });
  }

  // --- The ledger, reported rather than judged. ---------------------------
  const ledger = eventLedger(frames);
  // Over the body's frames, not over all of them and then filtered: filtering
  // afterwards drops the track that was ALREADY playing when the body opened,
  // because its "became current" moment is in the warm-up. A soak that played
  // two tracks then reported one.
  const tracks = trackTimeline(frames.filter((f) => f.t >= body.from && f.t <= body.to));
  const eot = ledger.named["player:end-of-track"].filter((t) => t >= body.from && t <= body.to);

  const hard = checks.filter((c) => c.status === FAIL);
  const soft = checks.filter((c) => c.status === INCONCLUSIVE);
  const verdict = hard.length ? FAIL : soft.length ? INCONCLUSIVE : PASS;

  return {
    verdict,
    body,
    requiredMinutes,
    assertedMinutes: Number(assertedMin.toFixed(2)),
    checks,
    ledger,
    tracks,
    endOfTrackCount: eot.length,
    trackChanges: Math.max(0, tracks.length - 1),
  };
}

/**
 * Transitions out of playing that nothing asked for.
 *
 * A soak body issues no transport command, so every one of these is playback
 * stopping by itself. Both shapes count: is_playing going false, and the
 * snapshot going blank (blankPlayback emits an empty PlaybackState).
 */
export function unrequestedHalts(frames, body) {
  const st = frames.filter((f) => f.event === "playback:state" && f.t >= body.from && f.t <= body.to).sort(byT);
  const out = [];
  let wasPlaying = null;
  for (const f of st) {
    const d = f.data || {};
    const playing = d.is_playing === true;
    const blank = !d.item;
    if (wasPlaying === true && !playing) {
      out.push({ t: f.t, kind: blank ? "blanked" : "paused", track: d.item?.name ?? null, progressMs: d.progress_ms ?? null });
    }
    wasPlaying = playing;
  }
  return out;
}

/** Gaps in the DOM sample stream. Separate from topicGaps because samples carry no `event`. */
export function topicGapsFromSamples(samples, from, to, maxGapMs) {
  const s = [...samples].filter((x) => x.t >= from && x.t <= to).sort(byT);
  const out = [];
  let prev = from;
  for (const x of s) {
    if (x.t - prev > maxGapMs) out.push({ from: prev, to: x.t });
    prev = x.t;
  }
  if (to - prev > maxGapMs) out.push({ from: prev, to });
  return out;
}
