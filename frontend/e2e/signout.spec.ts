import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers } from "./fixtures/catalog";

// aria.fm-al4i: sign out was a single click in the sidebar footer, a few
// pixels from the settings gear, with no undo — recovering means a full OAuth
// round trip through the browser.
//
// The fix is a confirmation dialog, and the only assertion that matters is
// the negative one: clicking the sidebar button must NOT sign you out. A spec
// that only checked "a dialog appears" would pass against a dialog that fires
// SignOut anyway, which is the failure worth guarding (aria.fm-j74d).

test("the sidebar button asks, and does not sign out on its own", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  const signOut = page.getByRole("button", { name: "Sign out" }).first();
  await expect(signOut).toBeVisible({ timeout: 10_000 });
  await signOut.click();

  await expect(page.getByRole("dialog", { name: "Sign out" })).toBeVisible({ timeout: 5_000 });
  await expect(page.getByText("Sign out of aria.fm?")).toBeVisible();

  // The assertion the bug is actually about.
  expect(log.calls, "clicking the sidebar button must not sign out by itself").not.toContain(
    "SignOut",
  );
});

test("Cancel leaves the session alone", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  await page.getByRole("button", { name: "Sign out" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Sign out" });
  await expect(dialog).toBeVisible({ timeout: 10_000 });

  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toHaveCount(0, { timeout: 5_000 });
  expect(log.calls).not.toContain("SignOut");

  // Still signed in: the library is there rather than a signed-out stage.
  await expect(page.getByRole("button", { name: "Library", exact: true }).first()).toBeVisible();
});

// Cancel is focused on open, so the reflex of hitting Enter or Space on a
// dialog you did not expect cancels rather than confirms. That is the
// difference between a confirmation and a speed bump.
test("Cancel holds focus when the dialog opens", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  await page.getByRole("button", { name: "Sign out" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Sign out" });
  await expect(dialog).toBeVisible({ timeout: 10_000 });

  await expect(dialog.getByRole("button", { name: "Cancel" })).toBeFocused();
});

test("confirming does sign out", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, SignOut: null });
  await installSocket(page);
  await page.goto("/");

  await page.getByRole("button", { name: "Sign out" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Sign out" });
  await expect(dialog).toBeVisible({ timeout: 10_000 });

  // The confirm button carries the same label as the sidebar control, so it
  // is scoped to the dialog rather than matched by name alone.
  await dialog.getByRole("button", { name: "Sign out" }).click();
  await expect.poll(() => log.calls, { timeout: 10_000 }).toContain("SignOut");
});
