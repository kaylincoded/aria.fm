import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, searchOnlyAlbum } from "./fixtures/catalog";

// The command palette: the app's only search entry point since the Search
// sidebar row became the palette itself.
//
// Assertions are scoped to the dialog throughout. Every fixture entity is
// also rendered in the library behind it, so an unscoped getByText finds a
// result whether or not the palette ever queried anything — the false green
// this file would otherwise be built on.

const dialog = (page: import("@playwright/test").Page) => page.getByRole("dialog");

/**
 * Presses Ctrl+K until the palette is actually open.
 *
 * The shortcut is a global keydown listener attached in an effect, so a press
 * issued the instant #root has content can land before anything is listening.
 * It never misses on a warm machine and missed twice on the first CI run.
 *
 * Retrying does not weaken what the specs assert: nothing else opens this
 * dialog, so the palette being open still means the binding worked.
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
 * The album result itself, inside the Albums group — not the album label on a
 * track row, which carries the same text and its own navigation. Clicking the
 * wrong one still navigates to the album, so a spec that grabs the first match
 * passes while the album row is dead: verified by mutating the album option's
 * select handler to a no-op, which this file did not catch until it was
 * scoped.
 *
 * It names the SEARCH-ONLY album deliberately. The palette drops a remote
 * result that is already in your library, so an album the fixture also saves
 * appears under "In your library" instead — and which group renders then
 * depends on whether the library caches have loaded yet. That race passed here
 * and failed in CI.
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

  // Closed until the shortcut is pressed: without this the test would pass
  // against a palette that was open the whole time.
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

  // The call is what proves this is search rather than a local filter over
  // the library the palette already had in memory.
  await expect.poll(() => log.calls, { timeout: 10_000 }).toContain("Search");

  // Scoped to the Albums group. "Sweep Album" also appears as the album label
  // on each track row in the results above it, so an unscoped match finds a
  // track and says nothing about whether albums came back at all.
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
