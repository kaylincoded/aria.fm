import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// Drives a REAL aria-server, because the nonce only exists there: vite
// preview serves index.html verbatim, placeholder and all, and no policy. The
// port matches scripts/probe-surface.sh's default scratch range; skipped when
// nothing is listening so the suite stays runnable without one.
const SERVER = process.env.ARIA_PROBE_ORIGIN ?? "http://127.0.0.1:34230";

test.beforeEach(async ({ request }) => {
  try {
    const r = await request.get(SERVER + "/health", { timeout: 2000 });
    test.skip(!r.ok(), "no aria-server on " + SERVER);
  } catch {
    test.skip(true, "no aria-server on " + SERVER + " — start one with ARIA_SERVER_ADDR");
  }
});

// aria.fm-x1a1. A real session reported style-src-elem on the first dialog it
// opened: react-style-singleton, three deps behind Radix's scroll-lock,
// appends a <style> and reads __webpack_nonce__ to label it, which Vite never
// defines. Proven both ways against the same server and the same dialog —
// without the nonce script the report is
// [{"directive":"style-src-elem","blocked":"inline"}]; with it, empty.
test("opening a dialog no longer violates style-src", async ({ page }) => {
  await installBackend(page, signedInDefaults);
  await installSocket(page);

  await page.addInitScript(() => {
    (window as any).__v = [];
    document.addEventListener("securitypolicyviolation", (e: any) => {
      (window as any).__v.push({ directive: e.violatedDirective, blocked: e.blockedURI });
    });
  });

  await page.goto(SERVER + "/");
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });

  // The global the injector reads must be set, and set to the nonce the
  // policy named — not the placeholder.
  const nonce = await page.evaluate(() => (window as any).__webpack_nonce__);
  console.log(`\n  __webpack_nonce__ = ${JSON.stringify(nonce)}\n`);
  expect(nonce).toBeTruthy();
  expect(nonce).not.toBe("__ARIA_CSP_NONCE__");

  // Ctrl+K opens the command palette — a Radix dialog, which is what pulls in
  // the scroll-lock that injects the <style>.
  await page.keyboard.press("Control+k");
  await page.waitForTimeout(1200);

  const violations = await page.evaluate(() => (window as any).__v ?? []);
  console.log(`  violations after opening a dialog: ${JSON.stringify(violations)}\n`);

  const styleViolations = violations.filter((v: any) => v.directive.includes("style-src"));
  expect(styleViolations).toEqual([]);
});
