import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// The What's New modal must bound its height: in a short window, centering
// an overflowing modal clips it at BOTH ends. Notes can be any length, so the
// constraint is the fix, not shorter copy.

const notes = {
  version: "v0.7.4",
  changelog_url: "https://gitlab.com/cmdly/aria.fm/-/releases/v0.7.4",
  bullets: [
    "➕ Add to queue, with a count — queue a song from any track menu and see how many are waiting",
    "🔊 Adjust volume from your desktop — the media controls and aria.fm's slider stay in step",
    "📚 Your library survives a dropped connection — still loaded, still where you left it",
    "⬆️ Update checks say what they actually found — including when yours needs a manual download",
  ],
};

// Deliberately more than any real release would carry.
const manyBullets = {
  ...notes,
  bullets: Array.from({ length: 12 }, (_, i) =>
    `✨ Bullet number ${i + 1} — with a supporting line long enough to wrap onto a second row in the modal`),
};

async function openModal(page: import("@playwright/test").Page, payload: unknown) {
  await installBackend(page, { ...signedInDefaults, PendingWhatsNew: payload });
  await installSocket(page);
  await page.goto("/");
  await expect(page.getByText("What's new in v0.7.4")).toBeVisible({ timeout: 10_000 });
}

// Wide and shallow. Uses the long release: four bullets fit at this height
// even unbounded.
test("both ends stay on screen in a short window", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 580 });
  await openModal(page, manyBullets);

  // The heading is the top edge and the changelog link is the bottom one.
  await expect(page.getByText("What's new in v0.7.4")).toBeInViewport();
  await expect(page.getByRole("link", { name: /full changelog/i })).toBeInViewport();
});

test("the close button is reachable in a short window", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 520 });
  await openModal(page, manyBullets);

  const close = page.getByRole("button", { name: /close what's new/i });
  await expect(close).toBeInViewport();
  await close.click();
  await expect(page.getByText("What's new in v0.7.4")).toHaveCount(0);
});

// More content than fits must scroll rather than overflow.
test("a long release scrolls instead of spilling", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 600 });
  await openModal(page, manyBullets);

  await expect(page.getByText("What's new in v0.7.4")).toBeInViewport();

  // The heading and the changelog link sit OUTSIDE the scroller.
  await expect(page.getByRole("link", { name: /full changelog/i })).toBeInViewport();

  const scroller = page.locator("ul.overflow-y-auto").first();
  const overflows = await scroller.evaluate(
    (el) => el.scrollHeight > el.clientHeight + 1,
  );
  expect(overflows).toBe(true);

  // And the last bullet is reachable by scrolling to it.
  await page.getByText("Bullet number 12").scrollIntoViewIfNeeded();
  await expect(page.getByText("Bullet number 12")).toBeInViewport();

  // Scrolling the list must not have moved the heading or the link.
  await expect(page.getByText("What's new in v0.7.4")).toBeInViewport();
  await expect(page.getByRole("link", { name: /full changelog/i })).toBeInViewport();
});

// The scrollbar must not run under the close button.
test("the scrollbar does not reach the close button", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 600 });
  await openModal(page, manyBullets);

  const closeBox = await page.getByRole("button", { name: /close what's new/i }).boundingBox();
  const scrollBox = await page.locator("ul.overflow-y-auto").first().boundingBox();
  if (!closeBox || !scrollBox) throw new Error("missing bounding box");

  expect(scrollBox.y).toBeGreaterThan(closeBox.y + closeBox.height);
});

// The ordinary case must not have gained a scrollbar.
test("a normal window does not scroll", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await openModal(page, notes);

  const scroller = page.locator("ul.overflow-y-auto").first();
  const overflows = await scroller.evaluate(
    (el) => el.scrollHeight > el.clientHeight + 1,
  );
  expect(overflows).toBe(false);
});
