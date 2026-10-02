import { expect, test } from "@playwright/test";
import { installBackend, installSocket, FIXTURE_CREDENTIAL } from "./fixtures/backend";

// Proves the harness itself, before any product scenario relies on it. The
// scenarios are w1-frontend-proof-05/-06; this file is the thing that says
// they would be running against something real.

test("the built bundle boots against the fixture backend", async ({ page }) => {
  const log = await installBackend(page);
  await installSocket(page);

  await page.goto("/");
  await expect(page.locator("#root")).not.toBeEmpty();

  // The mount reads actually happened — the fixture is wired, not bypassed.
  await expect.poll(() => log.calls).toContain("GetVersion");
  await expect.poll(() => log.calls).toContain("IsSignedIn");
});

test("no request leaves localhost", async ({ page }) => {
  const log = await installBackend(page);
  await installSocket(page);

  await page.goto("/");
  await expect(page.locator("#root")).not.toBeEmpty();
  await page.waitForTimeout(500);

  // A scenario that quietly reaches Spotify would pass for the wrong reason
  // and fail whenever the network does.
  expect(log.offHost).toEqual([]);
});

test("an unstubbed method is reported, not silently answered", async ({ page }) => {
  // The fixture must not paper over a hole in itself: a method with no
  // handler returns 501 so the gap is visible in the scenario that hit it.
  const log = await installBackend(page, {});
  await page.goto("/");

  // Carries the credential like any app call: this spec is about a missing
  // handler, and without it the fixture would answer 401 first
  // (aria.fm-hl3n.6).
  const status = await page.evaluate(async (cred) => {
    const r = await fetch("/api/ThisMethodHasNoFixture", {
      method: "POST",
      body: "[]",
      headers: { "Content-Type": "application/json", Authorization: `Bearer ${cred}` },
    });
    return r.status;
  }, FIXTURE_CREDENTIAL);
  expect(status).toBe(501);
  expect(log.calls).toContain("ThisMethodHasNoFixture");
});

test("a call without the api credential is refused, like the real server", async ({ page }) => {
  // The fixture enforces the credential the way aria-server does, so every
  // other spec passing also proves the UI sends it (aria.fm-hl3n.6).
  await installBackend(page, {});
  await page.goto("/");

  const status = await page.evaluate(async () => {
    const r = await fetch("/api/GetVersion", {
      method: "POST",
      body: "[]",
      headers: { "Content-Type": "application/json" },
    });
    return r.status;
  });
  expect(status).toBe(401);
});

test("the socket delivers events the app actually handles", async ({ page }) => {
  await installBackend(page);
  const socket = await installSocket(page);

  await page.goto("/");
  await expect(page.locator("#root")).not.toBeEmpty();

  // If this throws, the page never opened /ws and every event-driven
  // scenario would be asserting against a dead channel.
  await socket.emit("session:state", { state: "connected", attempt: 0, next_retry_ms: 0 });
});
