import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, searchOnlyAlbum } from "./fixtures/catalog";

// The command palette, the app's only search entry point.
//
// Assertions are scoped to the dialog throughout: every fixture entity is
// also rendered in the library behind it, so an unscoped match is a false
// green.

const dialog = (page: import("@playwright/test").Page) => page.getByRole("dialog");

/**
 * Presses Ctrl+K until the palette is actually open. The listener attaches in
 * an effect, so an early press can be missed. Nothing else opens this dialog,
 * so retrying still proves the binding works.
 */
async function openPalette(page: import("@playwright/test").Page) {
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });
  await expect
    .poll(
      async () => {
        await page.keyboard.press("Control+k");
        return await dialog(page).count();
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
}

/**
 * The album result inside the Albums group, not the album label on a track
 * row, which also navigates to the album and would mask a dead album row.
 *
 * Uses the SEARCH-ONLY album: a saved album moves under "In your library"
 * once the library caches load, which races.
 */
const albumResult = (page: import("@playwright/test").Page) =>
  dialog(page)
    .getByRole("group", { name: "Albums" })
    .getByRole("option", { name: new RegExp(searchOnlyAlbum.name) });

test("Ctrl+K opens the palette", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });

  // Closed until the shortcut is pressed.
  await expect(dialog(page)).toHaveCount(0);
  await openPalette(page);
  await expect(dialog(page)).toBeVisible();
});

test("typing queries the backend and renders what came back", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPalette(page);
  await page.keyboard.type("sweep");

  // The call proves this is search, not a local filter over the library.
  await expect.poll(() => log.calls, { timeout: 10_000 }).toContain("Search");

  // Scoped to the Albums group; see albumResult.
  await expect(albumResult(page)).toBeVisible({ timeout: 10_000 });
});

test("choosing a result navigates to it", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPalette(page);
  await page.keyboard.type("sweep");
  await expect(albumResult(page)).toBeVisible({ timeout: 10_000 });
  await albumResult(page).click();

  // The palette closes AND a detail route is pushed. Either alone is
  // ambiguous: the dialog closes on Escape too, and the heading exists in
  // search results as well.
  await expect(dialog(page)).toHaveCount(0, { timeout: 5_000 });
  await expect(page.getByRole("button", { name: "Back" }).first()).toBeVisible({
    timeout: 10_000,
  });
  await expect(page.getByRole("heading", { name: searchOnlyAlbum.name })).toBeVisible();
});

test("Escape closes the palette without navigating", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await openPalette(page);
  await page.keyboard.press("Escape");

  await expect(dialog(page)).toHaveCount(0, { timeout: 5_000 });
  // Still on the library root: no detail route was pushed on the way out.
  await expect(page.getByRole("button", { name: "Back" })).toHaveCount(0);
});
