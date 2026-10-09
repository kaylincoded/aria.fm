// lyrics-live-probe.mjs — settle aria.fm-ota and aria.fm-b1h in one run.
//
// Usage: node lyrics-live-probe.mjs <out.json> <screenshot-dir>
//
// Needs a running aria-server on 127.0.0.1:34115 with a real signed-in
// Spotify session, launched under scripts/live-lock.sh.
//
// TWO QUESTIONS, ONE RUN:
//   ota  — does app.App.GetLyrics return lyrics for a REAL track? Asked at
//          the RPC boundary (POST /api/GetLyrics).
//   b1h  — does LyricsPage render them? Asked by clicking the real
//          transport toggle and reading the resulting DOM.
//
// THREE OUTCOMES MUST STAY DISTINGUISHABLE, because from the UI they all
// look like "no lyrics":
//   200 + lines   -> ok
//   404           -> librespot.ErrLyricsNotFound -> App.GetLyrics returns
//                    (nil, nil) -> HTTP 200 with body `null`. The track
//                    genuinely has no lyrics.
//   401 / other   -> not mapped to ErrLyricsNotFound, so it surfaces as a
//                    non-2xx RPC error carrying "ffi: internal error".
//                    The token path is broken.
// Playwright is resolved from this checkout so the harness runs in a worktree.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = await import(
  pathToFileURL(path.join(HERE, "..", "frontend", "node_modules", "playwright", "index.mjs")).href
);

const ORIGIN = "http://127.0.0.1:34115";
const OUT = process.argv[2] || "lyrics-probe.json";
const SHOTS = process.argv[3] || ".";
const note = (s) => console.log(`[${new Date().toISOString().slice(11, 19)}] ${s}`);

// lrclib.net, an independent synced-lyrics database, carries LINE-SYNCED
// lyrics for this track, and its opening line is unmistakable.
const TRACK_Q = process.env.ARIA_LYRICS_QUERY || "Bohemian Rhapsody Queen";
const TRACK_NAME = new RegExp(process.env.ARIA_LYRICS_NAME || "bohemian rhapsody", "i");
const TRACK_ARTIST = new RegExp(process.env.ARIA_LYRICS_ARTIST || "queen", "i");
// From the OUTSIDE source, not the app. Override together with the track.
const EXPECT_OPENING = new RegExp(process.env.ARIA_LYRICS_OPENING || "is this the real life", "i");

const report = {
  startedAt: new Date().toISOString(),
  origin: ORIGIN,
  steps: [],
};
const step = (name, data) => {
  report.steps.push({ t: new Date().toISOString(), name, ...data });
  note(`${name}: ${JSON.stringify(data).slice(0, 400)}`);
};

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
const consoleErrors = [];
page.on("console", (m) => {
  if (m.type() === "error" || m.type() === "warning") {
    consoleErrors.push(`${m.type()}: ${m.text().slice(0, 300)}`);
  }
});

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
});

// raw() posts from inside the page to satisfy the same-origin guard, and
// returns the UNINTERPRETED status + body so a 404 (200 + `null`) and a 401
// (non-2xx) stay distinguishable.
const raw = (method, args) =>
  page.evaluate(
    async ([m, a]) => {
      const r = await fetch(`/api/${m}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(a ?? null),
      });
      const text = await r.text();
      let parsed = null;
      try {
        parsed = JSON.parse(text);
      } catch {}
      return { status: r.status, ok: r.ok, text: text.slice(0, 2000), parsed };
    },
    [method, args],
  );

const fail = async (code, why, extra = {}) => {
  step("ABORT", { why, ...extra });
  report.outcome = { verdict: "aborted", why, ...extra };
  report.consoleErrors = consoleErrors;
  fs.writeFileSync(OUT, JSON.stringify(report, null, 1));
  await browser.close();
  process.exit(code);
};

await page.goto(ORIGIN, { waitUntil: "domcontentloaded" });
await page.waitForTimeout(9000);

// --- 0. signed in? -----------------------------------------------------
const signedIn = await raw("IsSignedIn");
const signInScreen = await page.evaluate(() => /sign in with spotify/i.test(document.body.innerText || ""));
step("signed-in", { rpc: signedIn.parsed, signInScreen });
if (signedIn.parsed !== true || signInScreen) {
  await page.screenshot({ path: `${SHOTS}/00-not-signed-in.png` });
  await fail(10, "app is not signed in — grant 2 needs a desktop browser consent, which is a human action");
}

// --- 1. resolve the track ---------------------------------------------
const search = await raw("Search", [TRACK_Q, ["track"], 10, 0]);
if (!search.ok) await fail(3, "Search RPC failed", { search });
const items = search.parsed?.tracks?.items ?? search.parsed?.tracks ?? [];
const hit = items.find((t) => TRACK_NAME.test(t.name ?? "") && (t.artists ?? []).some((a) => TRACK_ARTIST.test(a.name ?? "")));
if (!hit) await fail(3, "could not resolve the chosen track from Search", { got: items.slice(0, 5).map((t) => t.name) });
const URI = hit.uri;
step("track", { uri: URI, name: hit.name, artists: (hit.artists ?? []).map((a) => a.name), album: hit.album?.name, durationMs: hit.duration_ms });

// --- 2. NEGATIVE CONTROLS ---------------------------------------------
// Prove the transport can say something other than "here are your lyrics"
// (docs/verification/README.md).
//
// 2a. malformed URI -> App.GetLyrics rejects before touching librespot.
const ctrlBadURI = await raw("GetLyrics", ["spotify:album:4LH4d3cOWNNsVw41Gqt2kv"]);
step("control-bad-uri", { status: ctrlBadURI.status, ok: ctrlBadURI.ok, body: ctrlBadURI.text.slice(0, 300) });

// 2b. a well-formed but nonexistent track id. Distinguishes "404 handling
// exists" from "everything 200s".
const ctrlNoSuchTrack = await raw("GetLyrics", ["spotify:track:0000000000000000000000"]);
step("control-nonexistent-track", { status: ctrlNoSuchTrack.status, ok: ctrlNoSuchTrack.ok, body: ctrlNoSuchTrack.text.slice(0, 300) });

// --- 3. THE ota QUESTION: does the backend return lyrics for a real track?
const got = await raw("GetLyrics", [URI]);
const lyrics = got.ok ? got.parsed : null;
step("GetLyrics", {
  status: got.status,
  ok: got.ok,
  isNull: got.ok && got.parsed === null,
  syncType: lyrics?.syncType,
  provider: lyrics?.provider,
  lineCount: lyrics?.lines?.length ?? 0,
  firstLines: (lyrics?.lines ?? []).slice(0, 5).map((l) => `${l.startTimeMs} ${l.words}`),
  errorBody: got.ok ? undefined : got.text.slice(0, 500),
});

report.backend = {
  status: got.status,
  ok: got.ok,
  null: got.ok && got.parsed === null,
  syncType: lyrics?.syncType ?? null,
  provider: lyrics?.provider ?? null,
  lineCount: lyrics?.lines?.length ?? 0,
  lines: (lyrics?.lines ?? []).map((l) => ({ startTimeMs: l.startTimeMs, words: l.words })),
  errorBody: got.ok ? null : got.text.slice(0, 1000),
};

// --- 4. THE b1h QUESTION: does the view render them? -------------------
// Play the track for real, then drive the real transport toggle. The view
// reads app.GetLyrics itself; nothing below reuses step 3's answer.
const played = await raw("Play", [{ uris: [URI] }]);
step("Play", { status: played.status, ok: played.ok, body: played.text.slice(0, 200) });

let playing = false;
for (let i = 0; i < 40; i++) {
  await page.waitForTimeout(1000);
  const f = await page.evaluate(() => (window.__frames || []).filter((x) => x.event === "playback:state").slice(-1)[0]);
  if (f?.data?.is_playing && f?.data?.item?.uri === URI) {
    playing = true;
    step("playing", { name: f.data.item?.name, uri: f.data.item?.uri, progressMs: f.data.progress_ms });
    break;
  }
}
if (!playing) {
  await page.screenshot({ path: `${SHOTS}/10-not-playing.png` });
  await fail(4, "track never started playing — the render half cannot be asked without a now-playing track");
}

// Let the track run past the opening line so the synced highlight has
// something to be on; the active-line class is part of what b1h renders.
await page.waitForTimeout(12000);

const toggles = await page.locator('button[aria-label="Toggle lyrics"]:visible').count();
step("lyrics-toggle", { visibleCount: toggles });
if (toggles === 0) {
  await page.screenshot({ path: `${SHOTS}/11-no-toggle.png` });
  await fail(5, "no visible lyrics toggle in the transport");
}
await page.locator('button[aria-label="Toggle lyrics"]:visible').first().click();
await page.waitForTimeout(6000);

const view = await page.evaluate(() => {
  const close = document.querySelector('button[aria-label="Close lyrics"]');
  const root = close?.parentElement ?? null;
  const text = root ? root.innerText || "" : "";
  const paras = root ? Array.from(root.querySelectorAll("p")) : [];
  return {
    open: !!root,
    pressed: document.querySelector('button[aria-label="Toggle lyrics"]')?.getAttribute("aria-pressed"),
    emptyState: /no lyrics available/i.test(text),
    errorState: /lyrics failed to load/i.test(text),
    loadingState: /^loading…$/im.test(text),
    paragraphCount: paras.length,
    paragraphs: paras.map((p) => ({
      text: (p.textContent || "").trim(),
      opacity: p.style.opacity,
      fontSize: getComputedStyle(p).fontSize,
    })),
    fullText: text.slice(0, 4000),
  };
});
step("rendered", {
  open: view.open,
  pressed: view.pressed,
  emptyState: view.emptyState,
  errorState: view.errorState,
  paragraphCount: view.paragraphCount,
  firstParagraphs: view.paragraphs.slice(0, 5).map((p) => p.text),
});
report.view = view;

await page.screenshot({ path: `${SHOTS}/20-lyrics-rendered.png`, fullPage: false });

// --- 5. cross-check against the outside source ------------------------
// The claim is "the right words rendered", checked against lrclib.net.
const renderedOpening = view.paragraphs.map((p) => p.text).find((t) => t.length > 0) ?? "";
report.crossCheck = {
  expectOpening: String(EXPECT_OPENING),
  renderedOpening,
  openingMatches: EXPECT_OPENING.test(renderedOpening),
};
step("cross-check", report.crossCheck);

// --- verdict ----------------------------------------------------------
const backendOk = got.ok && report.backend.lineCount > 0;
const renderedSomething = view.open && !view.emptyState && !view.errorState && view.paragraphCount > 0;
const viewOk = renderedSomething && report.crossCheck.openingMatches;
// Name WHICH half failed: "rendered nothing" and "rendered the wrong words"
// are different defects.
const viewNote = renderedSomething
  ? `the view rendered ${view.paragraphCount} line(s) but the opening did not match the external source — rendered ${JSON.stringify(renderedOpening)}, expected ${String(EXPECT_OPENING)}`
  : view.errorState
    ? "the view showed its error state"
    : view.emptyState
      ? "the view showed 'No lyrics available' for a track the backend returned lines for"
      : "the view rendered no lines";
report.outcome = {
  verdict: backendOk && viewOk ? "both-pass" : "defect",
  ota: backendOk ? "pass" : "fail",
  b1h: viewOk ? "pass" : "fail",
  note: backendOk
    ? viewOk
      ? "backend returned lyrics and the view rendered them"
      : `backend returned lyrics but ${viewNote}`
    : got.ok && report.backend.null
      ? "backend returned null — 404, this track has no lyrics on Spotify (pick another track; this is not a token failure)"
      : `backend errored: ${report.backend.errorBody}`,
};
report.consoleErrors = consoleErrors;
report.finishedAt = new Date().toISOString();
fs.writeFileSync(OUT, JSON.stringify(report, null, 1));
note(`VERDICT: ${JSON.stringify(report.outcome)}`);

await browser.close();
process.exit(report.outcome.verdict === "both-pass" ? 0 : 1);
