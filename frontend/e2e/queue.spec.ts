import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, tracks } from "./fixtures/catalog";

// The queue panel. Everything is scoped to the panel's landmark: the fixture
// tracks also appear as library rows and in the now-playing bar.

const panel = (page: import("@playwright/test").Page) =>
  page.getByRole("complementary").filter({ has: page.getByRole("button", { name: "Close queue" }) });

test("the queue panel opens and shows what the backend queued", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  const toggle = page.getByRole("button", { name: /Toggle queue/ }).first();
  await expect(toggle).toBeVisible({ timeout: 10_000 });
  await toggle.click();

  await expect(page.getByRole("button", { name: "Close queue" })).toBeVisible({ timeout: 5_000 });
  await expect.poll(() => log.calls).toContain("GetQueue");

  // Both tracks, so the current track rendered twice cannot pass.
  await expect(panel(page).getByText(tracks[0].name)).toBeVisible();
  await expect(panel(page).getByText(tracks[1].name)).toBeVisible();
});

test("closing the queue puts it away", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  await page.getByRole("button", { name: /Toggle queue/ }).first().click();
  const close = page.getByRole("button", { name: "Close queue" });
  await expect(close).toBeVisible({ timeout: 10_000 });

  await close.click();
  await expect(close).toHaveCount(0, { timeout: 5_000 });
});

test("clicking a queued track plays from that position", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  await page.getByRole("button", { name: /Toggle queue/ }).first().click();
  await expect(page.getByRole("button", { name: "Close queue" })).toBeVisible({ timeout: 10_000 });

  await panel(page).getByText(tracks[1].name).click();

  // PlayQueueAt, not Play: jumping within the queue keeps the queue, and
  // calling Play here would silently replace it with a one-track context.
  await expect.poll(() => log.calls).toContain("PlayQueueAt");
  expect(log.calls).not.toContain("Play");
});
