import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers } from "./fixtures/catalog";

// Preferences. Five tabs, each of which used to be reachable only by hand —
// and the Cache tab in particular has never had a check that its numbers come
// from the backend rather than from a default the component made up.

const modal = (page: import("@playwright/test").Page) => page.getByRole("dialog");

// Opened by the sidebar button rather than the shortcut. The keyboard path
// has its own test below: it depends on the global listener already being
// attached, so using it here would make every preferences scenario fail
// intermittently for a reason that has nothing to do with preferences.
async function openPreferences(page: import("@playwright/test").Page) {
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });
  await page.getByRole("button", { name: "Preferences" }).first().click();
  await expect(modal(page)).toBeVisible({ timeout: 5_000 });
}

test("every tab renders its own panel", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  // The panel heading, not the tab button: a tab strip that highlights the
  // clicked tab while rendering nothing behind it would pass a check that
  // only asserted the button.
  for (const tab of ["General", "Playback", "Account", "Cache", "About"]) {
    await modal(page).getByRole("button", { name: tab, exact: true }).first().click();
    await expect(modal(page).getByRole("heading", { name: tab, level: 2 })).toBeVisible({
      timeout: 5_000,
    });
  }
});

// The shortcut, on its own, so that a regression in the global key handler
// reports as a shortcut failure rather than taking every scenario above with
// it. Retried because it races the listener being attached on mount.
test("Ctrl+, opens preferences", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });

  await expect
    .poll(
      async () => {
        await page.keyboard.press("Control+,");
        return await modal(page).count();
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
});

test("the cache tab reports the backend's numbers", async ({ page }) => {
  const log = await installBackend(page, {
    ...catalogHandlers,
    // A size no default would invent, in the shape CacheTab reads.
    GetCacheStats: {
      enabled: true,
      used_bytes: 1_610_612_736,
      file_count: 42,
      limit_bytes: 8 * 1024 * 1024 * 1024,
      path: "/tmp/aria-e2e/cache",
      // Three parts summing to the total, each a size no default would
      // invent. The panel used to show only the audio figure and call it
      // "used" (aria.fm-5eld).
      parts: [
        { name: "audio", used_bytes: 1_073_741_824, file_count: 30, limit_bytes: 8 * 1024 * 1024 * 1024 },
        { name: "images", used_bytes: 536_870_912, file_count: 11, limit_bytes: 256 * 1024 * 1024 },
        { name: "metadata", used_bytes: 0, file_count: 1, limit_bytes: 0 },
      ],
    },
  });
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  await modal(page).getByRole("button", { name: "Cache", exact: true }).first().click();
  await expect.poll(() => log.calls).toContain("GetCacheStats");
  await expect(modal(page).getByText(/1\.5 GiB/).first()).toBeVisible({ timeout: 10_000 });
  // The file count too: a panel that renders the size from a default and the
  // count from nowhere would pass on the size alone.
  await expect(modal(page).getByText(/42 files/).first()).toBeVisible();

  // And the breakdown, which is the point of the change: a single total is a
  // number the user cannot act on. 1 GiB of audio and 512 MiB of cover art
  // call for different responses.
  await expect(modal(page).getByText(/audio 1\.0 GiB/).first()).toBeVisible();
  await expect(modal(page).getByText(/images 512\.0 MiB/).first()).toBeVisible();
  await expect(modal(page).getByText(/metadata/).first()).toBeVisible();
});

test("toggling autoplay writes it through the backend", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  await modal(page).getByRole("button", { name: "Playback", exact: true }).first().click();
  // A switch, not a checkbox — the component renders role="switch".
  const autoplay = modal(page).getByRole("switch", { name: /Autoplay similar songs/i }).first();
  await expect(autoplay).toBeVisible({ timeout: 10_000 });
  await autoplay.click();

  // A preference that flips on screen and never reaches the backend is the
  // failure mode worth guarding: it looks saved and is gone on restart.
  await expect.poll(() => log.calls).toContain("SetAutoplay");
});

test("Escape closes preferences", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  await page.keyboard.press("Escape");
  await expect(modal(page)).toHaveCount(0, { timeout: 5_000 });
});
