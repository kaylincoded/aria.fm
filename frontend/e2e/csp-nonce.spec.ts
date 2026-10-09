import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// Drives a REAL aria-server, because vite preview serves index.html verbatim
// with no policy. playwright.config starts one as a second webServer; this
// must never skip, or CI reports green without executing.
const SERVER = process.env.ARIA_PROBE_ORIGIN ?? "http://127.0.0.1:34230";

// aria.fm-x1a1. react-style-singleton (behind Radix's scroll-lock) appends a
// <style> on dialog open and labels it with __webpack_nonce__, which Vite
// never defines.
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
