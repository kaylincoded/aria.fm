import { expect, test, type Page } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers } from "./fixtures/catalog";

// The seek bar must not keep the keyboard after a mouse seek, and must never
// draw a focus ring (aria.fm-yvdb). The shortcut guard must not treat the
// range input as a typing target, and :focus-visible must not ring an element
// that spans the window.

const SEEK = 'input[aria-label="Seek"]';

async function barReady(page: Page) {
  await expect(page.getByRole("button", { name: "Pause" }).first()).toBeVisible({
    timeout: 10_000,
  });
}

/** Click the middle of the seek bar, the way a seek actually happens. */
async function clickSeekBar(page: Page) {
  const box = (await page.locator(SEEK).boundingBox())!;
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
}

const focusedLabel = (page: Page) =>
  page.evaluate(() => document.activeElement?.getAttribute("aria-label") ?? null);

test("space still pauses after a click on the seek bar", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  await clickSeekBar(page);
  await expect.poll(() => log.calls).toContain("Seek");

  // The call is the assertion: the button label flips optimistically and
  // would flip with the backend unplugged.
  await page.keyboard.press("Space");
  await expect.poll(() => log.calls).toContain("Pause");
});

test("space still pauses after a drag on the seek bar", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const box = (await page.locator(SEEK).boundingBox())!;
  const y = box.y + box.height / 2;
  await page.mouse.move(box.x + box.width * 0.3, y);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * 0.6, y);
  await page.mouse.up();
  await expect.poll(() => log.calls).toContain("Seek");

  await page.keyboard.press("Space");
  await expect.poll(() => log.calls).toContain("Pause");
});

test("a pointer seek does not leave the bar holding focus", async ({ page }) => {
  await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  await clickSeekBar(page);
  expect(await focusedLabel(page)).not.toBe("Seek");
});

/** Tab until the seek bar has focus. Real keyboard focus, so :focus-visible
 *  matches and the shortcut guard sees a genuinely focused range. */
async function tabToSeekBar(page: Page) {
  for (let i = 0; i < 60; i++) {
    await page.keyboard.press("Tab");
    if ((await focusedLabel(page)) === "Seek") return;
  }
  throw new Error("never reached the seek bar by tabbing");
}

// Isolates the shortcut guard from the blur: a pointer seek leaves no focus
// here, so only keyboard focus proves a focused slider doesn't swallow space.
test("space pauses while the seek bar holds keyboard focus", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  await tabToSeekBar(page);
  await page.keyboard.press("Space");
  await expect.poll(() => log.calls).toContain("Pause");
});

// The other side of that carve-out: arrows belong to the slider, and the
// global ±5s binding has to stand aside rather than fire as well.
test("an arrow on the focused seek bar steps once, not twice", async ({ page }) => {
  const seeks: number[] = [];
  const log = await installBackend(page, {
    ...catalogHandlers,
    Seek: (args: unknown[]) => {
      seeks.push(Number(args[0]));
      return null;
    },
  });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  await tabToSeekBar(page);
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => log.calls).toContain("Seek");

  // One step of the input's own step={1000} from the fixture's 42s. Not 47s
  // (the global binding winning) and not two calls (both firing).
  expect(seeks).toHaveLength(1);
  expect(seeks[0]).toBeGreaterThanOrEqual(43_000);
  expect(seeks[0]).toBeLessThan(44_000);
});

test("the seek bar is still reachable by keyboard, and draws no ring when it is", async ({
  page,
}) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // Real tabbing, so :focus-visible matches (a programmatic .focus() may not)
  // and the bar is proven to stay in the tab order; tabToSeekBar throws if it
  // never arrives.
  await tabToSeekBar(page);

  const ring = await page.locator(SEEK).evaluate((el) => {
    const cs = getComputedStyle(el);
    return { style: cs.outlineStyle, width: cs.outlineWidth };
  });
  expect(ring.style).toBe("none");

  // ...but focus is still visible, via the treatment hover already uses: the
  // line thickens from 2px to 3px.
  const h = await page
    .locator(".seek-fill")
    .evaluate((el) => getComputedStyle(el).height);
  expect(h).toBe("3px");
});
