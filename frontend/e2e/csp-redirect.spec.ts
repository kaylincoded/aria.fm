import { expect, test } from "@playwright/test";
import http from "node:http";
import type { AddressInfo } from "node:net";

// The single biggest open question w4-trust-boundary left: does CSP match an
// img-src source list against the TARGET of a redirect, or only against the
// URL the page asked for?
//
// It decides the whole shape of aria.fm's img-src. Every cover goes through
// the same-origin /img proxy, which 302s a non-allowlisted host — and any
// failed fetch — straight to the original URL. If CSP checks only the
// requested URL, `img-src 'self'` is sufficient and the policy stays tight.
// If it follows the redirect, the policy has to name every host the proxy can
// bounce to, which is most of the internet.
//
// w4 declined to assert this from memory and made two items depend on a
// measured answer. This measures it.
//
// ENFORCING, not report-only: report-only blocks nothing by definition.
//
// The discriminator is the securitypolicyviolation EVENT, not whether the
// image rendered. Playwright does not follow a redirect it fulfils itself —
// measured: the redirect target's own server recorded zero hits — so
// `loaded` conflates "CSP blocked it" with "the harness never fetched it".
// Whether the browser REPORTED a violation is unambiguous either way, and it
// is what actually answers the question.

const PAGE = "http://127.0.0.1:4321/__csp_probe__";

// A REAL second origin, really listening. An earlier version of this file
// pointed at an unbound port and relied on page.route to intercept the
// redirect target — which it did not, so the image failed with
// connection-refused and no violation. That made the control look like a CSP
// block when nothing had been blocked at all. A control that fails for the
// wrong reason is worse than no control, so this serves actual bytes.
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
  // A different port is a different origin, so 'self' cannot match it — and
  // it is on loopback, so nothing leaves the machine.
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

  // The redirect target is served by a real listener, not intercepted.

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
  // This is StationPage's shape — the one sink that loads a remote host
  // directly rather than through the proxy.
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

  // The answer: the browser reports a violation. A same-origin request that
  // redirects away is NOT covered by 'self' — the target is checked.
  expect(r.violations.length).toBeGreaterThan(0);
  expect(r.violations[0].directive).toContain("img-src");

  // And note WHAT it reports as blocked: the pre-redirect, same-origin URL,
  // not the target. That is CSP's deliberate design — reporting the target
  // would leak where a redirect goes to a page that could not otherwise
  // learn it. It also means a violation report cannot tell you which host to
  // add to the policy, which matters for reading the report-only output.
  expect(r.violations[0].blocked).toContain("/img");
});

// If the redirect IS followed, widening the policy to name the target must
// make it load — that is the escape hatch, and it should be verified before
// anyone relies on it.
// The control that makes the result above mean something: naming the target
// in the policy silences the violation. Without this, "a violation fired"
// could have been any img-src problem rather than the redirect specifically.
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

  // Deliberately NOT asserting r.loaded. Playwright does not follow a
  // redirect it fulfilled — targetHits stays 0 — so the image errors for a
  // reason that has nothing to do with the policy. Asserting it here would
  // fail for the wrong reason and make this control useless.
});
