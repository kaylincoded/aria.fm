import { expect, test } from "@playwright/test";
import http from "node:http";
import type { AddressInfo } from "node:net";

// Measures whether CSP matches img-src against the TARGET of a redirect or
// only the requested URL. The /img proxy 302s anything it cannot serve to the
// original URL, so the answer decides whether `img-src 'self'` is enough.
//
// The discriminator is the securitypolicyviolation EVENT, not whether the
// image rendered: Playwright does not follow a redirect it fulfills itself, so
// `loaded` cannot tell a CSP block from a fetch that never happened.

const PAGE = "http://127.0.0.1:4321/__csp_probe__";

// A REAL second origin serving actual bytes, so the cross-origin control
// cannot fail with connection-refused and pass for a CSP block.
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
  const { port } = otherServer.address() as AddressInfo;
  // A different port is a different origin; loopback keeps it on-machine.
  OTHER_ORIGIN = `http://127.0.0.1:${port}`;
});

test.afterAll(async () => {
  await new Promise<void>((resolve) => otherServer.close(() => resolve()));
});

// A 1x1 transparent GIF.
const PIXEL = Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64");

interface Probe {
  loaded: boolean;
  violations: { directive: string; blocked: string }[];
}

/**
 * Serves a page under an enforcing CSP with one <img>, and reports whether it
 * loaded and what the browser reported as violated.
 */
async function probeImage(
  page: import("@playwright/test").Page,
  opts: { policy: string; imgSrc: string; redirectTo?: string },
): Promise<Probe> {
  await page.route(PAGE, (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/html",
      headers: { "content-security-policy": opts.policy },
      body: `<!doctype html><html><body>
        <img id="probe" src="${opts.imgSrc}">
        <script>
          window.__violations = [];
          document.addEventListener("securitypolicyviolation", (e) => {
            window.__violations.push({ directive: e.violatedDirective, blocked: e.blockedURI });
          });
          const img = document.getElementById("probe");
          window.__loaded = null;
          img.addEventListener("load", () => { window.__loaded = true; });
          img.addEventListener("error", () => { window.__loaded = false; });
        </script>
      </body></html>`,
    }),
  );

  // The same-origin proxy URL: either serves the bytes, or redirects away.
  await page.route("**/img*", (route) => {
    if (opts.redirectTo) {
      return route.fulfill({ status: 302, headers: { location: opts.redirectTo } });
    }
    return route.fulfill({ status: 200, contentType: "image/gif", body: PIXEL });
  });

  await page.goto(PAGE);
  await page.waitForTimeout(600);

  return page.evaluate(() => ({
    loaded: (window as any).__loaded,
    violations: (window as any).__violations,
  }));
}

test("control: a same-origin image loads under img-src 'self'", async ({ page }) => {
  const r = await probeImage(page, { policy: "img-src 'self'", imgSrc: "/img?u=x" });
  expect(r.loaded).toBe(true);
  expect(r.violations).toEqual([]);
});

test("control: a cross-origin image is blocked under img-src 'self'", async ({ page }) => {
  // StationPage's shape: the one sink that loads a remote host directly.
  const r = await probeImage(page, {
    policy: "img-src 'self'",
    imgSrc: `${OTHER_ORIGIN}/direct.gif`,
  });
  expect(r.loaded).toBe(false);
  expect(r.violations.length).toBeGreaterThan(0);
  expect(r.violations[0].directive).toContain("img-src");
});

// THE QUESTION.
test("img-src IS matched against the target of a redirect", async ({ page }) => {
  const r = await probeImage(page, {
    policy: "img-src 'self'",
    imgSrc: "/img?u=https%3A%2F%2Fexample.invalid%2Fcover.jpg",
    redirectTo: `${OTHER_ORIGIN}/redirected.gif`,
  });

  console.log(
    `\n  REDIRECT ANSWER: img-src 'self' + 302 to another origin -> ` +
      `violations=${JSON.stringify(r.violations)}\n`,
  );

  // A same-origin request that redirects away is NOT covered by 'self'.
  expect(r.violations.length).toBeGreaterThan(0);
  expect(r.violations[0].directive).toContain("img-src");

  // The report names the pre-redirect URL, not the target (CSP avoids leaking
  // redirect destinations), so a report cannot tell you which host to add.
  expect(r.violations[0].blocked).toContain("/img");
});

// The control for the test above: naming the target silences the violation,
// so the violation there was the redirect and not some other img-src problem.
test("naming the redirect target silences the violation", async ({ page }) => {
  otherHits = 0;
  const r = await probeImage(page, {
    policy: `img-src 'self' ${OTHER_ORIGIN}`,
    imgSrc: "/img?u=x",
    redirectTo: `${OTHER_ORIGIN}/redirected.gif`,
  });
  console.log(
    `\n  WIDENED-POLICY ANSWER: violations=${JSON.stringify(r.violations)} targetHits=${otherHits}\n`,
  );

  // No violation: the policy permits the target, so CSP is satisfied.
  expect(r.violations).toEqual([]);

  // Deliberately NOT asserting r.loaded: Playwright does not follow a
  // redirect it fulfilled (targetHits stays 0), so the image errors anyway.
});
