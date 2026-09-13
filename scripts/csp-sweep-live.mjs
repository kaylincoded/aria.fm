#!/usr/bin/env node
// csp-sweep-live.mjs — the signed-in half of the CSP violation-collection run
// (aria.fm-lzfg, w4-trust-boundary-06).
//
// frontend/e2e/csp-sweep.spec.ts sweeps the same surfaces against a fixture
// catalogue: deterministic, CI-able, and blind to exactly the things a real
// account carries. A fixture cannot host an image on a Spotify CDN, cannot
// produce an avatar on a non-Spotify host, and renders no entity whose art
// the proxy will actually decline. Those are the img-src cases that decide
// whether the policy can be enforced, so they have to be observed against a
// real session at least once.
//
// This is deliberately NOT a spec. Committed specs may not skip
// (scripts/check-frontend-contract.sh), and a spec that needs a signed-in
// aria.fm on a particular port would either skip in CI or fail there. It is
// an operator command whose output is an artifact.
//
// It is read-only by design: it navigates, opens panels and reads. It never
// touches a transport control, never starts playback, never writes settings.
//
// Usage:
//   1. Launch aria.fm and sign in.
//   2. node scripts/csp-sweep-live.mjs [origin]     default http://127.0.0.1:34115
//
// Writes artifacts/csp-sweep-live-<commit>.{json,txt}.

import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath, pathToFileURL } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

// Playwright is a frontend devDependency, and this script lives in scripts/ —
// so a bare `import "playwright"` resolves upward from scripts/, finds no
// node_modules at the repo root, and fails. Point at the real install.
const PLAYWRIGHT = path.join(ROOT, "frontend/node_modules/playwright/index.mjs");
if (!fs.existsSync(PLAYWRIGHT)) {
  console.error(`playwright is not installed at ${path.relative(ROOT, PLAYWRIGHT)}.`);
  console.error("Run: (cd frontend && bun install)");
  process.exit(2);
}
const { chromium } = await import(pathToFileURL(PLAYWRIGHT).href);
const ORIGIN = process.argv[2] ?? "http://127.0.0.1:34115";

/**
 * The live surfaces. Selectors are generic — a real library's entities have
 * names this script cannot know, so each drive reaches for the FIRST card of
 * a kind rather than a named one.
 *
 * Every drive that navigates ASSERTS it arrived. The first version of this
 * script did not, and reported four clean detail pages it had never opened:
 * `main button` picked up the tab strip, the click switched tabs, nothing
 * checked, and the row read clean. A surface that reports clean without being
 * reached is worse than no row at all, so arrival is now part of the drive.
 */

/**
 * The entity grid's cards. By test id rather than by CSS structure: the
 * earlier `main div.grid > button` was a bet on markup, and matching on a
 * card's visible name is ambiguous — the now-playing bar carries the same
 * album name (aria.fm-01xx).
 */
const cards = (page, kind) => page.locator(`main [data-testid="${kind}-card"]`);

/** A detail route has been pushed iff the back affordance exists. */
const arrivedAtDetail = async (page) =>
  page.getByRole("button", { name: "Back" }).first().waitFor({ state: "visible" });

async function openTab(page, tab) {
  await page.getByRole("button", { name: tab, exact: true }).first().click();
  await page.waitForTimeout(1_500);
}

async function openFirstCard(page, tab, kind) {
  await home(page);
  await openTab(page, tab);
  await cards(page, kind).first().waitFor({ state: "visible" });
  await cards(page, kind).first().click();
  await arrivedAtDetail(page);
  await page.waitForTimeout(2_500);
}

const surfaces = [
  {
    name: "cold document load",
    drive: async () => {},
  },
  {
    name: "library · songs",
    drive: async (page) => {
      await home(page);
      await openTab(page, "Songs");
      // A real row. Rows used to be unreachable — no list role, no row role,
      // no stable name — so this waited on the header's track count instead,
      // which is true before a single row paints. aria.fm-01xx gave them a
      // test id precisely because nothing else identifies them.
      await page.locator('[data-testid="track-row"]').first().waitFor({ state: "visible" });
    },
  },
  {
    name: "library · albums",
    drive: async (page) => {
      await openTab(page, "Albums");
      await cards(page, "album").first().waitFor({ state: "visible" });
    },
  },
  {
    name: "library · artists",
    drive: async (page) => {
      await openTab(page, "Artists");
      await cards(page, "artist").first().waitFor({ state: "visible" });
    },
  },
  {
    name: "library · playlists",
    drive: async (page) => {
      await openTab(page, "Playlists");
      await cards(page, "playlist").first().waitFor({ state: "visible" });
    },
  },
  {
    name: "album detail (first saved album)",
    drive: async (page) => openFirstCard(page, "Albums", "album"),
  },
  {
    name: "artist detail (first followed artist)",
    drive: async (page) => openFirstCard(page, "Artists", "artist"),
  },
  {
    name: "playlist detail (first playlist)",
    drive: async (page) => openFirstCard(page, "Playlists", "playlist"),
  },
  {
    name: "station detail (Go to radio on the first album)",
    drive: async (page) => {
      await home(page);
      await openTab(page, "Albums");
      await cards(page, "album").first().waitFor({ state: "visible" });
      await cards(page, "album").first().click({ button: "right" });
      await page.getByText("Go to radio", { exact: true }).first().click();
      await arrivedAtDetail(page);
      // A station is fetched, not cached: give the real request time to land
      // and its art to paint, or this measures an empty page.
      await page.waitForTimeout(6_000);
    },
  },
  {
    name: "command palette",
    drive: async (page) => {
      await home(page);
      await page.keyboard.press("Control+k");
      await page.getByRole("dialog").first().waitFor({ state: "visible" });
      await page.keyboard.type("a");
      await page.waitForTimeout(2_500);
      await page.keyboard.press("Escape");
    },
  },
  {
    name: "preferences modal",
    drive: async (page) => {
      await home(page);
      await page.keyboard.press("Control+,");
      await page.getByRole("dialog").first().waitFor({ state: "visible" });
      await page.waitForTimeout(1_500);
      await page.keyboard.press("Escape");
    },
  },
  {
    name: "queue panel",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: /Toggle queue/ }).first().click();
      await page.getByRole("button", { name: "Close queue" }).waitFor({ state: "visible" });
      await page.waitForTimeout(1_200);
    },
  },
  {
    name: "account avatar (sidebar, signed in)",
    drive: async (page) => {
      await home(page);
      // The avatar is warmed through the proxy at launch; a non-Spotify host
      // (a Facebook-linked account, say) takes the proxy's 302 and lands on a
      // host img-src 'self' does not name. Nothing to click — this row exists
      // so the transcript says whether it fired on THIS account.
      await page.waitForTimeout(500);
    },
  },
];

async function home(page) {
  await page.keyboard.press("Escape");
  const closeQueue = page.getByRole("button", { name: "Close queue" });
  if (await closeQueue.isVisible().catch(() => false)) await closeQueue.click();
  await page.getByRole("button", { name: "Library", exact: true }).first().click();
  await page.waitForTimeout(500);
}

function withDeadline(promise, ms, label) {
  let timer;
  const deadline = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(`${label}: not reached within ${ms}ms`)), ms);
  });
  return Promise.race([promise, deadline]).finally(() => clearTimeout(timer));
}

const res = await fetch(ORIGIN + "/health").catch(() => null);
if (!res?.ok) {
  console.error(`no aria.fm answering at ${ORIGIN}/health.`);
  console.error("Launch aria.fm and sign in, then run this again.");
  process.exit(2);
}

const browser = await chromium.launch();
const page = await browser.newPage();
page.setDefaultTimeout(6_000);

await page.addInitScript(() => {
  window.__v = [];
  document.addEventListener("securitypolicyviolation", (e) => {
    window.__v.push({ directive: e.violatedDirective, blocked: e.blockedURI });
  });
});

// Anything the page asks of a host other than this origin is itself a finding:
// under an enforcing policy those are the requests that stop happening.
const offOrigin = [];
page.on("request", (r) => {
  const u = new URL(r.url());
  if (u.origin !== ORIGIN && u.protocol.startsWith("http")) offOrigin.push(r.url());
});

await page.goto(ORIGIN + "/", { waitUntil: "domcontentloaded" });
await page.waitForTimeout(4_000);

const all = () => page.evaluate(() => window.__v ?? []);
const rows = [];
let seen = 0;
for (const s of surfaces) {
  let reached = true;
  let note;
  try {
    await withDeadline(s.drive(page), 30_000, s.name);
  } catch (err) {
    reached = false;
    note = String(err.message ?? err).split("\n")[0];
  }
  const now = await all();
  rows.push({ surface: s.name, violations: now.slice(seen), reached, note });
  seen = now.length;
}

const index = await (await page.request.get(ORIGIN + "/")).text();
const assets = [...new Set([...index.matchAll(/\/assets\/([A-Za-z0-9._-]+)/g)].map((m) => m[1]))];
const headers = (await page.request.get(ORIGIN + "/")).headers();
const policy =
  headers["content-security-policy-report-only"] ?? headers["content-security-policy"] ?? "";

let commit = "unknown";
try {
  commit = execFileSync("git", ["rev-parse", "--short", "HEAD"], {
    cwd: ROOT,
    encoding: "utf8",
  }).trim();
} catch {
  /* a transcript from outside a checkout is still worth having */
}

const transcript = {
  issue: "aria.fm-lzfg",
  pass: "signed-in session",
  commit,
  origin: ORIGIN,
  served_assets: assets.sort(),
  policy,
  enforcing: !!headers["content-security-policy"],
  off_origin_requests: [...new Set(offOrigin)],
  rows,
};

const lines = [
  `CSP violation sweep — SIGNED-IN SESSION — ${commit}`,
  `origin:  ${ORIGIN}`,
  `assets:  ${assets.sort().join(", ") || "(none)"}`,
  `mode:    ${headers["content-security-policy"] ? "ENFORCING" : "report-only"}`,
  `policy:  ${policy || "(none served)"}`,
  "",
];
for (const r of rows) {
  const status = !r.reached ? "UNREACHED" : r.violations.length === 0 ? "clean" : "VIOLATIONS";
  lines.push(`${status.padEnd(10)}  ${r.surface}`);
  for (const v of r.violations) lines.push(`              ${v.directive}  ${v.blocked}`);
  if (r.note) lines.push(`              note: ${r.note}`);
}
if (transcript.off_origin_requests.length) {
  lines.push("", "requests that left this origin:");
  for (const u of transcript.off_origin_requests) lines.push(`  ${u}`);
}

fs.mkdirSync(path.join(ROOT, "artifacts"), { recursive: true });
const stem = path.join(ROOT, "artifacts", `csp-sweep-live-${commit}`);
fs.writeFileSync(`${stem}.json`, JSON.stringify(transcript, null, 2));
fs.writeFileSync(`${stem}.txt`, lines.join("\n") + "\n");
console.log("\n" + lines.join("\n"));
console.log(`\nwrote ${path.relative(ROOT, stem)}.txt and .json`);

await browser.close();

// An unreached surface is a hole: it reports nothing and looks identical to a
// clean one in a summary. Exit non-zero so a run with holes cannot be filed
// as a completed sweep.
const holes = rows.filter((r) => !r.reached);
process.exit(holes.length ? 1 : 0);
