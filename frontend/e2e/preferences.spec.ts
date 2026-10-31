import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers } from "./fixtures/catalog";

// Preferences: every tab, and that the Cache tab's numbers come from the
// backend rather than a component default.

const modal = (page: import("@playwright/test").Page) => page.getByRole("dialog");

// Opened by the sidebar button: the shortcut races the global listener's
// attachment and has its own test below.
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

  // The panel heading, not the tab button, which highlights even if nothing
  // renders behind it.
  for (const tab of ["General", "Playback", "Account", "Cache", "About"]) {
    await modal(page).getByRole("button", { name: tab, exact: true }).first().click();
    await expect(modal(page).getByRole("heading", { name: tab, level: 2 })).toBeVisible({
      timeout: 5_000,
    });
  }
});

// Retried because it races the listener being attached on mount.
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
      // invent (aria.fm-5eld).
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
  // The file count too, so the size alone cannot pass.
  await expect(modal(page).getByText(/42 files/).first()).toBeVisible();

  // And the per-part breakdown.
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

  // Guards a toggle that flips on screen but never persists.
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

// aria.fm-34hv: at narrow widths (reported at 463x885) the settings-path
// footer was cut by the dialog's overflow-hidden. Below sm the dialog is a
// flex COLUMN, whose content child needs min-h-0, and only the Playback tab
// (with the EQ block) is tall enough to overflow the 520px dialog.
const SETTINGS_PATH = "/home/example/.config/aria.fm/settings.json";

const LOUD_EQ = {
  SettingsPath: SETTINGS_PATH,
  GetEQBands: [31, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000],
  GetEQPresets: [
    { name: "Flat", gains: new Array(10).fill(0) },
    { name: "Rock", gains: [4, 3, 1, -1, -2, -1, 2, 4, 5, 5] },
  ],
  GetSettings: {
    cache: { audio_limit_bytes: 8_589_934_592 },
    audio: {
      volume_percent: 75,
      // Enabled, or the slider block never renders and the tab is short.
      eq: { enabled: true, preset: "rock", gains: [4, 3, 1, -1, -2, -1, 2, 4, 5, 5] },
    },
    update: { auto_check: true, whats_new_auto_show: true, last_seen_version: "v0.7.5" },
    ui: { hotkey_hints: "" },
    playback: { autoplay: "", normalisation: "auto" },
  },
};

for (const width of [463, 520, 600, 900]) {
  test(`the settings path stays inside the dialog at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 885 });
    await installBackend(page, { ...catalogHandlers, ...LOUD_EQ });
    await installSocket(page);
    await page.goto("/");
    await expect(page.locator("#root")).not.toBeEmpty({ timeout: 10_000 });
    // Below xs the sidebar is off-canvas, so the shortcut is the only way in
    // at the width that actually reproduces this.
    await page.keyboard.press("Control+,");
    await expect(modal(page)).toBeVisible({ timeout: 5_000 });
    await modal(page).getByRole("button", { name: "Playback", exact: true }).first().click();
    await expect(page.getByText(/Volume normalisation/i).first()).toBeVisible();

    const { dialogBottom, footerTop, footerBottom, footerHeight, footerNeeds } =
      await page.evaluate(() => {
        const dialog = document.querySelector('[role="dialog"]') as HTMLElement;
        const footer = dialog.querySelector("footer") as HTMLElement;
        const d = dialog.getBoundingClientRect();
        const f = footer.getBoundingClientRect();
        return {
          dialogBottom: d.bottom,
          footerTop: f.top,
          footerBottom: f.bottom,
          footerHeight: f.height,
          footerNeeds: footer.scrollHeight,
        };
      });

    // Neither past the dialog's edge nor squeezed below its own text height.
    expect(footerBottom).toBeLessThanOrEqual(dialogBottom + 1);
    expect(footerTop).toBeLessThan(dialogBottom);
    expect(footerHeight).toBeGreaterThanOrEqual(footerNeeds);
  });
}

// The update channel (aria.fm-pekr.3). A self-updating install chooses
// Stable or Beta, and the choice is written through.
test("the update channel writes the choice through", async ({ page }) => {
  let wrote: unknown[] | null = null;
  await installBackend(page, {
    ...catalogHandlers,
    SetUpdateChannel: (args: unknown[]) => {
      wrote = args;
      return null;
    },
  });
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  const channel = modal(page).getByRole("radiogroup", { name: "Update channel" });
  await expect(channel.getByRole("radio", { name: "Stable" })).toHaveAttribute("aria-checked", "true");
  await channel.getByRole("radio", { name: "Beta" }).click();
  await expect(channel.getByRole("radio", { name: "Beta" })).toHaveAttribute("aria-checked", "true");
  await expect.poll(() => wrote).toEqual(["beta"]);
});

// A package manager's install has no toggle: it gets the command that swaps
// in the beta package, to copy, never run.
test("an AUR install shows the command to switch, not the toggle", async ({ page }) => {
  await installBackend(page, {
    ...catalogHandlers,
    GetInstallSource: {
      manager: "aur",
      package: "aria-fm-bin",
      channel: "stable",
      other_package: "aria-fm-beta-bin",
      switch_command: "yay -S aria-fm-beta-bin",
    },
  });
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  await expect(modal(page).getByText("Installed from the AUR as aria-fm-bin. To get beta builds, run:")).toBeVisible();
  await expect(modal(page).getByText("yay -S aria-fm-beta-bin", { exact: true })).toBeVisible();
  await expect(modal(page).getByRole("radiogroup", { name: "Update channel" })).toHaveCount(0);
  await modal(page).getByRole("button", { name: "Copy", exact: true }).click();
  await expect(modal(page).getByRole("button", { name: "Copied", exact: true })).toBeVisible();
});

test("a manager with no beta package says where betas are", async ({ page }) => {
  await installBackend(page, {
    ...catalogHandlers,
    GetInstallSource: { manager: "copr", package: "aria-fm", channel: "stable", other_package: "", switch_command: "" },
  });
  await installSocket(page);
  await page.goto("/");
  await openPreferences(page);

  await expect(modal(page).getByText(/Installed from COPR, which has no beta builds yet\./)).toBeVisible();
  await expect(modal(page).getByRole("radiogroup", { name: "Update channel" })).toHaveCount(0);
});
