import { expect, test, type Page } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import http from "node:http";
import type { AddressInfo } from "node:net";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers } from "./fixtures/catalog";

// aria.fm-lzfg (w4-trust-boundary-06) — the violation-collection run.
//
// The report-only policy has been live since aria.fm-3mqe, and "no reports
// arrived" is not evidence: a surface nobody opened reports nothing, and the
// server log cannot distinguish that from a clean surface. So this drives a
// headless Chromium over every content surface the app can render and records
// what the browser reported on EACH — including the surfaces that reported
// nothing, because a transcript of only the failures is indistinguishable
// from a transcript of a sweep that never ran.
//
// The discriminator is the securitypolicyviolation event rather than the
// /csp-report sink: the event is synchronous with the block, carries the
// directive, and arrives even when the harness aborts the request (which it
// does for anything off-localhost). The sink is a server-side convenience;
// the event is the measurement. Established in csp-redirect.spec.ts.
//
// Runs against a REAL aria-server, because the policy exists nowhere else —
// vite preview serves no CSP at all, so a sweep against :4321 would report a
// clean run for the wrong reason.
//
// One stand-in, named because it changes what a clean row means: /img is
// fulfilled with a local pixel for the content surfaces. The proxy only
// fetches *.scdn.co, and a synthetic catalogue cannot host an image on a
// Spotify CDN, so without this EVERY cover takes the proxy's 302 fallback and
// every surface reports the same violation — which would say nothing about
// the surfaces themselves. The fulfilled pixel is the healthy proxy; the
// fallback is measured separately, once, by the surface that provokes the
// real server into it.

const SERVER = process.env.ARIA_PROBE_ORIGIN ?? "http://127.0.0.1:34230";

/** A 1x1 transparent GIF — the bytes a healthy proxy would return. */
const PIXEL = Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64");

// A real second origin, really listening, really serving bytes. Loopback, so
// nothing leaves the machine; a different port, so 'self' cannot match it.
//
// It exists to answer one question the rest of the sweep cannot: whether the
// policy is ENFORCED. Report-only carries the same policy and reports the same
// violations — the only observable difference is whether the image rendered,
// and that is only meaningful for an image that would otherwise render. The
// two proxy-fallback targets are deliberately unroutable, so neither of them
// can serve as this control (the trap csp-redirect.spec.ts names by hand).
let OTHER_ORIGIN = "";
let otherServer: http.Server;
let otherHits = 0;

test.beforeAll(async () => {
  otherServer = http.createServer((_req, res) => {
    otherHits++;
    res.writeHead(200, { "content-type": "image/gif" });
    res.end(PIXEL);
  });
  await new Promise<void>((resolve) => otherServer.listen(0, "127.0.0.1", resolve));
  OTHER_ORIGIN = `http://127.0.0.1:${(otherServer.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
  await new Promise<void>((resolve) => otherServer.close(() => resolve()));
});
const ARTIFACTS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../artifacts");

interface Violation {
  directive: string;
  blocked: string;
}

interface Row {
  surface: string;
  /** Directives this surface is EXPECTED to violate, with why. */
  expected: Record<string, string>;
  violations: Violation[];
  reached: boolean;
  note?: string;
}

/**
 * One content surface, and how to get to it from wherever the last one left
 * the app. Each drive() is responsible for arriving; a drive that throws is
 * recorded as unreached rather than aborting the sweep, because a sweep that
 * stops at the first snag produces a transcript that looks clean.
 */
interface Surface {
  name: string;
  expected?: Record<string, string>;
  drive: (page: Page) => Promise<void>;
}

/**
 * Back to the library root, whatever is open. The queue panel gets an
 * explicit close: Escape does not dismiss it, and left open it covers the
 * transport controls the next surface needs to click.
 */
/**
 * Presses a global shortcut until the dialog it opens is actually there.
 *
 * The bindings are keydown listeners attached in an effect, so a press issued
 * moments after mount can land before anything is listening. In a sweep that
 * matters more than in a scenario: a surface that never opened reports no
 * violations, which is indistinguishable from a surface that opened clean.
 */
async function openDialogVia(page: Page, key: string) {
  await expect
    .poll(
      async () => {
        await page.keyboard.press(key);
        return await page.getByRole("dialog").count();
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
}

async function home(page: Page) {
  await page.keyboard.press("Escape");
  const closeQueue = page.getByRole("button", { name: "Close queue" });
  if (await closeQueue.isVisible().catch(() => false)) await closeQueue.click();
  await page.getByRole("button", { name: "Library", exact: true }).first().click();
  await page.waitForTimeout(300);
}

const surfaces: Surface[] = [
  {
    name: "library · songs",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Songs", exact: true }).first().click();
      // A row, not the track's name: the name also appears in the now-playing
      // bar, so matching on it returns 2 and the surface would read as reached
      // whether or not the list rendered (aria.fm-01xx).
      await expect(page.getByTestId("track-row").first()).toBeVisible({ timeout: 5_000 });
    },
  },
  {
    name: "library · albums",
    drive: async (page) => {
      await page.getByRole("button", { name: "Albums", exact: true }).first().click();
      await expect(page.getByText("Sweep Album").first()).toBeVisible({ timeout: 5_000 });
    },
  },
  {
    name: "library · artists",
    drive: async (page) => {
      await page.getByRole("button", { name: "Artists", exact: true }).first().click();
      await expect(page.getByText("Sweep Artist").first()).toBeVisible({ timeout: 5_000 });
    },
  },
  {
    name: "library · playlists",
    drive: async (page) => {
      await page.getByRole("button", { name: "Playlists", exact: true }).first().click();
      await expect(page.getByText("Sweep Playlist").first()).toBeVisible({ timeout: 5_000 });
    },
  },
  {
    name: "album detail",
    drive: async (page) => {
      await page.getByRole("button", { name: "Albums", exact: true }).first().click();
      await page.getByTestId("album-card").first().click();
      // The hero heading, not the label: AlbumPage renders the title as an
      // <h1> and does not surface the record label at all.
      await expect(page.getByRole("heading", { name: "Sweep Album" })).toBeVisible({
        timeout: 5_000,
      });
    },
  },
  {
    name: "artist detail",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Artists", exact: true }).first().click();
      await page.getByTestId("artist-card").first().click();
      await page.waitForTimeout(800);
    },
  },
  {
    name: "playlist detail",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Playlists", exact: true }).first().click();
      await page.getByTestId("playlist-card").first().click();
      await page.waitForTimeout(800);
    },
  },
  {
    name: "command palette (Radix dialog)",
    drive: async (page) => {
      await home(page);
      await openDialogVia(page, "Control+k");
      await page.waitForTimeout(800);
    },
  },
  {
    name: "search results",
    drive: async (page) => {
      await page.keyboard.type("sweep");
      await page.waitForTimeout(1_200);
      await page.keyboard.press("Escape");
    },
  },
  {
    name: "preferences modal",
    drive: async (page) => {
      await home(page);
      await openDialogVia(page, "Control+,");
      await page.waitForTimeout(1_000);
      await page.keyboard.press("Escape");
    },
  },
  {
    name: "queue panel",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: /queue/i }).first().click();
      await page.waitForTimeout(600);
      await page.keyboard.press("Escape");
    },
  },
  {
    name: "lyrics",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Toggle lyrics" }).first().click();
      await expect(page.getByText("A first sweep line").first()).toBeVisible({ timeout: 5_000 });
      await page.getByRole("button", { name: "Toggle lyrics" }).first().click();
    },
  },
  {
    name: "context menu (album card)",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Albums", exact: true }).first().click();
      await page.getByTestId("album-card").first().click({ button: "right" });
      await page.waitForTimeout(600);
      await page.keyboard.press("Escape");
    },
  },
  {
    // Was the one violating surface on a healthy system: StationPage loaded
    // station.image_url raw rather than through /img. Routed through the
    // proxy in aria.fm-9mnj, so a clean row here is the fix's regression
    // guard — the sweep reported it violating on the commit before.
    name: "station detail",
    drive: async (page) => {
      await home(page);
      await page.getByRole("button", { name: "Albums", exact: true }).first().click();
      await page.getByTestId("album-card").first().click({ button: "right" });
      await page.getByText("Go to radio", { exact: true }).first().click();
      await expect(page.getByText("Sweep Radio").first()).toBeVisible({ timeout: 5_000 });
    },
  },
  {
    // The proxy answers anything it will not or cannot serve with a 302 to
    // the original URL, and CSP matches img-src against the TARGET of a
    // redirect (csp-redirect.spec.ts). So this is the path every cover takes
    // the moment the proxy has a bad day, and the reason img-src names the
    // Spotify CDNs rather than stopping at 'self' (aria.fm-9mnj).
    //
    // A clean row here IS the widening working. The host is deliberately
    // unroutable so the proxy fails fast without reaching Spotify — DNS is
    // enough to produce the 302, and the sweep stays offline-safe.
    name: "cover fallback to an allowlisted CDN host",
    drive: async (page) => {
      await home(page);
      await loadUnproxied(page, ALLOWLISTED_FALLBACK);
    },
  },
  {
    name: "cover fallback to a host the proxy will not serve",
    expected: {
      "img-src": "The other half of the same redirect: a host outside the proxy's allowlist is bounced to directly, and img-src does not name it. Blocked, deliberately — the policy follows the proxy's allowlist by construction, so widening it means teaching the proxy the host, not editing the directive. This row is also the control: without a violation that fires, a clean row proves nothing.",
    },
    drive: async (page) => {
      await home(page);
      await loadUnproxied(page, BLOCKED_FALLBACK);
    },
  },
];

/**
 * Loads one image through the REAL /img, bypassing the pixel stand-in, so the
 * server's own redirect behaviour is what gets measured. Records whether the
 * image actually rendered under `window.__loaded[target]`.
 *
 * Whether it LOADED is the part that distinguishes an enforcing policy from a
 * report-only one. Both report the same violation; only one stops the image.
 */
async function loadUnproxied(page: Page, target: string) {
  await page.evaluate((u) => {
    const w = window as any;
    w.__loaded = w.__loaded ?? {};
    const img = document.createElement("img");
    img.addEventListener("load", () => {
      w.__loaded[u] = true;
    });
    img.addEventListener("error", () => {
      w.__loaded[u] = false;
    });
    img.src = "/img?real=1&u=" + encodeURIComponent(u);
    document.body.appendChild(img);
  }, target);
  await page.waitForTimeout(2_500);
}

/** The two fallback targets, named once so the assertions cannot drift. */
const ALLOWLISTED_FALLBACK = "https://nonexistent.scdn.co/image/cover.jpg";
const BLOCKED_FALLBACK = "https://example.invalid/cover.jpg";

/**
 * Runs one surface under its own deadline. Without this a single missing
 * selector burns the whole test budget waiting, and the run dies with a
 * timeout instead of a transcript — the sweep's output is the artifact, so
 * it has to survive its own failures.
 */
async function withDeadline(fn: () => Promise<void>, ms: number): Promise<void> {
  let timer: NodeJS.Timeout;
  const deadline = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(`surface not reached within ${ms}ms`)), ms);
  });
  try {
    await Promise.race([fn(), deadline]);
  } finally {
    clearTimeout(timer!);
  }
}

test("CSP violation sweep over every content surface", async ({ page }) => {
  test.setTimeout(300_000);
  // Short, because every wait here is either instant or a miss. The default
  // 30s turns one bad selector into half the run.
  page.setDefaultTimeout(4_000);

  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);

  // Registered after installBackend's catch-all: Playwright matches handlers
  // most-recent-first, so this takes precedence over the fallback chain.
  // `real=1` opts a request out and lets it reach the server's own /img,
  // which is how the fallback surface below provokes a genuine 302.
  await page.route("**/img*", (route) => {
    if (new URL(route.request().url()).searchParams.get("real") === "1") {
      return route.fallback();
    }
    return route.fulfill({ status: 200, contentType: "image/gif", body: PIXEL });
  });

  // Installed before any document so no violation can fire before the
  // listener exists — the first paint is where an un-nonced style would
  // land, and an afterwards-attached listener would miss exactly that.
  await page.addInitScript(() => {
    (window as any).__v = [];
    document.addEventListener("securitypolicyviolation", (e: any) => {
      (window as any).__v.push({ directive: e.violatedDirective, blocked: e.blockedURI });
    });
  });

  await page.goto(SERVER + "/");
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 15_000 });

  const all = async (): Promise<Violation[]> =>
    (await page.evaluate(() => (window as any).__v ?? [])) as Violation[];

  const rows: Row[] = [];

  // The document's own load, before any interaction. A violation here is in
  // the bundle itself rather than in anything a user did.
  rows.push({
    surface: "cold document load",
    expected: {},
    violations: await all(),
    reached: true,
  });

  let seen = (await all()).length;
  for (const s of surfaces) {
    let reached = true;
    let note: string | undefined;
    try {
      await withDeadline(() => s.drive(page), 25_000);
    } catch (err) {
      reached = false;
      note = err instanceof Error ? err.message.split("\n")[0] : String(err);
    }
    const now = await all();
    rows.push({
      surface: s.name,
      expected: s.expected ?? {},
      violations: now.slice(seen),
      reached,
      note,
    });
    seen = now.length;
  }

  // What was actually being served, so a transcript cannot be mistaken for a
  // description of a different build. Asset names are content-hashed by Vite,
  // which is why scripts/verify-served-bundle.sh compares them rather than
  // hashing index.html.
  const index = await (await page.request.get(SERVER + "/")).text();
  const assets = [...new Set([...index.matchAll(/\/assets\/([A-Za-z0-9._-]+)/g)].map((m) => m[1]))];
  const headers = (await page.request.get(SERVER + "/")).headers();
  const enforcing = headers["content-security-policy"] ?? "";
  const policy = enforcing || (headers["content-security-policy-report-only"] ?? "");
  let commit = "unknown";
  try {
    commit = execFileSync("git", ["rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
  } catch {
    /* a sweep run outside a checkout still produces a usable transcript */
  }

  const transcript = {
    issue: "aria.fm-lzfg",
    commit,
    origin: SERVER,
    served_assets: assets.sort(),
    policy,
    mode: enforcing ? "enforcing" : policy ? "report-only" : "none",
    off_host_requests: log.offHost,
    rows,
  };

  fs.mkdirSync(ARTIFACTS, { recursive: true });
  const stem = path.join(ARTIFACTS, `csp-sweep-${commit}`);
  fs.writeFileSync(`${stem}.json`, JSON.stringify(transcript, null, 2));

  const lines: string[] = [
    `CSP violation sweep — ${commit}`,
    `origin:  ${SERVER}`,
    `assets:  ${assets.sort().join(", ") || "(none)"}`,
    `mode:    ${enforcing ? "ENFORCING" : policy ? "report-only" : "none"}`,
    `policy:  ${policy || "(none served)"}`,
    "",
  ];
  for (const r of rows) {
    const status = !r.reached ? "UNREACHED" : r.violations.length === 0 ? "clean" : "VIOLATIONS";
    lines.push(`${status.padEnd(10)}  ${r.surface}`);
    for (const v of r.violations) lines.push(`              ${v.directive}  ${v.blocked}`);
    if (r.note) lines.push(`              note: ${r.note}`);
  }
  fs.writeFileSync(`${stem}.txt`, lines.join("\n") + "\n");
  console.log("\n" + lines.join("\n") + "\n");

  // Every surface must have been reached. An unreached surface is a hole in
  // the sweep, and a sweep with holes reports "clean" for surfaces it never
  // opened — the exact failure this item exists to close.
  const unreached = rows.filter((r) => !r.reached).map((r) => `${r.surface}: ${r.note}`);
  expect(unreached, "surfaces the sweep could not reach").toEqual([]);

  // A violation is acceptable only where the surface declared it in advance,
  // with a reason. Anything else is new information and must fail.
  const undeclared = rows.flatMap((r) =>
    r.violations
      .filter((v) => !Object.keys(r.expected).some((d) => v.directive.includes(d)))
      .map((v) => `${r.surface}: ${v.directive} ${v.blocked}`),
  );
  expect(undeclared, "undeclared CSP violations").toEqual([]);

  // The policy must be ENFORCING, and must be shown to enforce. A report-only
  // header carries an identical policy, reports identical violations, and
  // blocks nothing — so every assertion above passes either way, and the
  // difference is visible only in whether the blocked image rendered.
  expect(enforcing, "the served policy is not enforcing").not.toBe("");

  // The fallback rows cannot answer this on their own: both targets are
  // unroutable by design, so neither renders whatever the policy says, and
  // "it did not load" would be true under report-only too. The control below
  // is a real listener on a real port that really serves bytes — the only
  // reason it can fail to render is the policy.
  const control = await page.evaluate(async (origin) => {
    return await new Promise<boolean>((resolve) => {
      const img = document.createElement("img");
      img.addEventListener("load", () => resolve(true));
      img.addEventListener("error", () => resolve(false));
      img.src = origin + "/control.gif";
      document.body.appendChild(img);
      setTimeout(() => resolve(false), 4_000);
    });
  }, OTHER_ORIGIN);

  // ZERO hits is the observation, not a problem: an enforced policy blocks the
  // image before the request is made, so the control server never hears from
  // it. Under report-only the browser reports the violation AND fetches
  // anyway, so this count would be 1 and the image would have rendered. The
  // two modes are distinguishable here and nowhere else in the sweep.
  const hitsUnderPolicy = otherHits;
  expect(
    control,
    "a cross-origin image rendered under img-src that does not name its host — " +
      "the policy is being reported, not enforced",
  ).toBe(false);
  expect(
    hitsUnderPolicy,
    "the control image reached its server despite being blocked — that is " +
      "report-only behaviour (report the violation, load it anyway)",
  ).toBe(0);

  // And the server it could not reach is provably alive, so the zero above is
  // the policy rather than a dead listener. This request is Playwright's own,
  // not the page's, so no policy applies to it.
  const aliveCheck = await page.request.get(OTHER_ORIGIN + "/alive.gif");
  expect(aliveCheck.ok(), "the control server never served anything at all").toBe(true);
  expect(
    otherHits,
    "the control server accepted a direct request without recording it — " +
      "the hit counter is broken, so the zero above proves nothing",
  ).toBeGreaterThan(hitsUnderPolicy);

  // And the declared ones must actually fire. A policy whose only evidence is
  // that nothing was ever reported is indistinguishable from no policy at
  // all, so the one surface expected to violate has to prove it does.
  for (const r of rows) {
    for (const directive of Object.keys(r.expected)) {
      expect(
        r.violations.some((v) => v.directive.includes(directive)),
        `${r.surface} was expected to violate ${directive} and did not — ` +
          `either the sink was fixed (update this expectation) or the sweep ` +
          `is not reaching it, which would make every other clean row suspect`,
      ).toBe(true);
    }
  }
});
