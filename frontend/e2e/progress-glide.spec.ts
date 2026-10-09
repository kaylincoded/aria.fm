import { expect, test, type Page } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, playingTrack, tracks } from "./fixtures/catalog";

// The seek bar's glide (aria.fm-yvdb): a clock read per frame, written as one
// transform on one element.
//
// The VALUE has to change every frame and the PAINT has to change with it; a
// fill that snaps to whole pixels ticks even when the value glides. Specs
// about smoothness read pixels; specs about POSITION read the transform.

const SEEK = 'input[aria-label="Seek"]';
const FILL = ".seek-fill > i";
const THUMB = ".seek-thumb > i";

/** Where the filled part of the line ends, as a percentage of the bar. */
async function fillNow(page: Page): Promise<number> {
  const t = await page.locator(FILL).evaluate((el) => (el as HTMLElement).style.transform);
  const m = /translateX\((-?[\d.]+)%\)/.exec(t);
  return m ? 100 + Number(m[1]) : Number.NaN;
}

/** Every transform the fill takes over `ms`, one sample per animation frame. */
async function sampleFill(page: Page, ms: number): Promise<string[]> {
  return page.evaluate(
    ([sel, dur]) =>
      new Promise<string[]>((done) => {
        const el = document.querySelector(sel as string) as HTMLElement | null;
        if (!el) return done([]);
        const out: string[] = [];
        const t0 = performance.now();
        const tick = () => {
          out.push(el.style.transform);
          if (performance.now() - t0 >= (dur as number)) done(out);
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
    [FILL, ms] as const,
  );
}

/** What the top edge of the footer actually looks like, as pixels. */
async function stripShot(page: Page): Promise<string> {
  const box = (await page.getByRole("contentinfo").boundingBox())!;
  const buf = await page.screenshot({
    clip: { x: box.x, y: box.y, width: box.width, height: 4 },
  });
  return buf.toString("base64");
}

async function barReady(page: Page) {
  await expect(page.getByRole("button", { name: "Pause" }).first()).toBeVisible({
    timeout: 10_000,
  });
  // The transform is written by the glide and never rendered by React, so its
  // presence is also the check that the hook attached at all.
  await expect.poll(() => fillNow(page)).toBeGreaterThan(0);
}

// THE regression: everything else here can pass while the bar still ticks.
// Paused, positions set by hand ~0.2px apart (30ms of a 3-minute track on a
// 1280px bar); each must render differently. A whole-pixel fill renders at
// most two images across the sweep.
test("the line moves in fractions of a pixel, not whole ones", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const shots: string[] = [];
  for (let i = 0; i < 6; i++) {
    await socket.emit("playback:state", {
      ...playingTrack,
      is_playing: false,
      progress_ms: 60_000 + i * 30,
    });
    await expect
      .poll(() => fillNow(page), { timeout: 2_000 })
      .toBeCloseTo(((60_000 + i * 30) / tracks[0].duration_ms) * 100, 3);
    shots.push(await stripShot(page));
  }

  // Six positions spanning roughly one pixel of travel, six renderings.
  expect(new Set(shots).size).toBe(6);
});

test("the transform moves every frame, not four times a second", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const samples = await sampleFill(page, 800);
  expect(samples.length).toBeGreaterThan(20);

  // A 250ms interval could produce at most four distinct values in 800ms.
  expect(new Set(samples).size).toBeGreaterThan(20);

  // Only ever forwards; an over-eager correction would step back mid-glide.
  const values = samples.map((s) => 100 + Number(/\((-?[\d.]+)%\)/.exec(s)![1]));
  expect(values.every((v, i) => i === 0 || v >= values[i - 1])).toBe(true);
  expect(values[values.length - 1]).toBeGreaterThan(values[0]);
});

// The thumb must glide with the line rather than follow the input's value,
// which is quantized to whole seconds (aria.fm-v27k). Measured by rect, which
// is what the transform actually resolved to.
async function thumbLeft(page: Page): Promise<number> {
  return page.locator(THUMB).evaluate((el) => el.getBoundingClientRect().left);
}

test("the thumb moves every frame, like the line it rides", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const samples = await page.evaluate(
    ([sel, dur]) =>
      new Promise<number[]>((done) => {
        const el = document.querySelector(sel as string) as HTMLElement | null;
        if (!el) return done([]);
        const out: number[] = [];
        const t0 = performance.now();
        const tick = () => {
          out.push(el.getBoundingClientRect().left);
          if (performance.now() - t0 >= (dur as number)) done(out);
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
    [THUMB, 800] as const,
  );

  expect(samples.length).toBeGreaterThan(20);
  // A value-driven thumb takes at most two positions in 800ms.
  expect(new Set(samples).size).toBeGreaterThan(20);
  expect(samples.every((v, i) => i === 0 || v >= samples[i - 1])).toBe(true);
});

test("the thumb stays on the end of the line", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // Paused, so nothing moves between the two reads.
  for (const ms of [30_000, 90_000, 150_000]) {
    await socket.emit("playback:state", {
      ...playingTrack,
      is_playing: false,
      progress_ms: ms,
    });
    const want = (ms / tracks[0].duration_ms) * 100;
    await expect.poll(() => fillNow(page), { timeout: 2_000 }).toBeCloseTo(want, 3);

    const bar = (await page.locator(THUMB).boundingBox())!;
    const fillEnd = (await page.locator(FILL).evaluate((el) => {
      const r = el.getBoundingClientRect();
      return r.right;
    }))!;
    // The <i> is full width and slid right; its left edge is where the dot is
    // centered, the fill's leading edge.
    expect(Math.abs(bar.x - fillEnd)).toBeLessThan(1);
  }
});

test("the dot renders at sub-pixel steps, not whole ones", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // The dot is transparent at rest, so hover to reveal it.
  await page.locator(SEEK).hover();

  const box = (await page.getByRole("contentinfo").boundingBox())!;
  const shots: string[] = [];
  for (let i = 0; i < 6; i++) {
    await socket.emit("playback:state", {
      ...playingTrack,
      is_playing: false,
      progress_ms: 60_000 + i * 30,
    });
    await expect
      .poll(() => fillNow(page), { timeout: 2_000 })
      .toBeCloseTo(((60_000 + i * 30) / tracks[0].duration_ms) * 100, 3);
    // Tall enough to contain the dot, which sits 4px above the footer's edge.
    const buf = await page.screenshot({
      clip: { x: box.x, y: box.y - 5, width: box.width, height: 12 },
    });
    shots.push(buf.toString("base64"));
  }

  // Roughly one pixel of travel, six renderings.
  expect(new Set(shots).size).toBe(6);
});

// The 2s reconcile stays authoritative: a glide that drifts and then jumps at
// the poll is wrong for two seconds at a time.
test("a poll that disagrees wins, and wins promptly", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // 42s in, told it is really 150s in. 150000/181000 = 82.9%.
  await socket.emit("playback:state", { ...playingTrack, progress_ms: 150_000 });
  await expect.poll(() => fillNow(page), { timeout: 2_000 }).toBeGreaterThan(82);
  expect(await fillNow(page)).toBeLessThan(84);
});

test("a track change lands on the new track's position", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // A different song at 0:00. There is no drift to absorb between two tracks,
  // so the bar belongs at the start immediately — not easing down to it.
  await socket.emit("playback:state", {
    ...playingTrack,
    item: tracks[1],
    progress_ms: 0,
  });
  await expect.poll(() => fillNow(page), { timeout: 2_000 }).toBeLessThan(1);

  const values = (await sampleFill(page, 500)).map(
    (s) => 100 + Number(/\((-?[\d.]+)%\)/.exec(s)![1]),
  );
  expect(values.every((v, i) => i === 0 || v >= values[i - 1])).toBe(true);
  expect(values[values.length - 1]).toBeGreaterThan(values[0]);
});

test("a pause freezes the bar, and a resume starts it again", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // Paused at 60s: 60000/181000 = 33.1%.
  await socket.emit("playback:state", {
    ...playingTrack,
    is_playing: false,
    progress_ms: 60_000,
  });
  await expect.poll(() => fillNow(page), { timeout: 2_000 }).toBeGreaterThan(33);

  const paused = await sampleFill(page, 500);
  expect(paused.length).toBeGreaterThan(10);
  expect(new Set(paused).size).toBe(1);

  await socket.emit("playback:state", {
    ...playingTrack,
    is_playing: true,
    progress_ms: 60_000,
  });
  const resumed = await sampleFill(page, 500);
  expect(new Set(resumed).size).toBeGreaterThan(10);
});

test("a wheel seek lands at once and reaches the backend", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const before = await fillNow(page);
  // The seek bar is the hairline across the top of the footer; a wheel over it
  // is a 5s nudge (SEEK_WHEEL_MS), committed after a 250ms settle.
  const box = (await page.locator(SEEK).boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.wheel(0, -100);

  // 5s of 181s is 2.76%, and half a second of playback is 0.28% — so the jump
  // is unambiguous even if a frame or two lands between the two reads.
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeGreaterThan(before + 2);
  await expect.poll(() => log.calls).toContain("Seek");
});

// The dot sits above the input and must not eat the press. Inline
// pointerEvents from cell() beat the stylesheet's `pointer-events: none`.
// elementFromPoint reports exactly what a click would hit.
test("the dot does not intercept the grab", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await barReady(page);
  await page.locator(SEEK).hover();

  const under = await page.evaluate(() => {
    const i = document.querySelector(".seek-thumb > i") as HTMLElement;
    const r = i.getBoundingClientRect();
    // Down the dot, from its middle to the bottom of the grab band.
    return [1, 3, 5, 9].map((dy) => {
      const el = document.elementFromPoint(r.left, r.top + dy);
      return el ? el.tagName : "none";
    });
  });
  expect(under).toEqual(["INPUT", "INPUT", "INPUT", "INPUT"]);
});

// A pointerup the input never sees must not latch `scrubbing` on: the glide
// gates its frame loop and poll reconcile on it, so the bar would freeze.
test("a drag whose release goes missing does not kill the bar", async ({ page }) => {
  await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const box = (await page.locator(SEEK).boundingBox())!;
  await page.mouse.move(box.x + box.width * 0.6, box.y + box.height / 2);
  await page.mouse.down();
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeGreaterThan(55);

  // The release lands on the document and NEVER on the input. Deliberately no
  // page.mouse.up(), which would find the input and commit.
  await page.evaluate(() =>
    document.dispatchEvent(
      new PointerEvent("pointerup", { bubbles: true, composed: true }),
    ),
  );

  const after = await sampleFill(page, 400);
  expect(new Set(after).size).toBeGreaterThan(10);
});

// A drag that wanders off the 14px band must keep the pointer captured, or
// the pointerup misses the input, `scrubbing` never clears, and the bar
// freezes.
test("a drag that leaves the bar vertically still owns it", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const box = (await page.locator(SEEK).boundingBox())!;
  const y = box.y + box.height / 2;
  const at = (frac: number) => box.x + box.width * frac;

  await page.mouse.move(at(0.7), y);
  await page.mouse.down();
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeGreaterThan(65);

  // Straight up, far clear of the 14px band and into the track list.
  await page.mouse.move(at(0.3), y - 220);
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeLessThan(35);

  // Nothing may be selected: a drag is a drag, not a text sweep.
  expect(await page.evaluate(() => String(window.getSelection() ?? ""))).toBe("");

  await page.mouse.up();
  await expect.poll(() => log.calls).toContain("Seek");

  // And the bar is alive again.
  const after = await sampleFill(page, 400);
  expect(new Set(after).size).toBeGreaterThan(10);
});

test("a drag owns the bar; the glide does not fight it", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const box = (await page.locator(SEEK).boundingBox())!;
  const y = box.y + box.height / 2;
  const at = (frac: number) => box.x + box.width * frac;

  // Press and hold; the bar must not creep away from the held thumb.
  await page.mouse.move(at(0.75), y);
  await page.mouse.down();
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeGreaterThan(70);

  // A poll mid-gesture must not yank the bar out from under the pointer.
  await socket.emit("playback:state", { ...playingTrack, progress_ms: 10_000 });

  const held = await sampleFill(page, 600);
  expect(held.length).toBeGreaterThan(10);
  // Constant AND still where it was held, not snapped to the poll's 5%.
  expect(new Set(held).size).toBe(1);
  expect(100 + Number(/\((-?[\d.]+)%\)/.exec(held[0])![1])).toBeGreaterThan(70);

  // Drag back, still holding: the bar follows the pointer backwards.
  await page.mouse.move(at(0.25), y);
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeLessThan(30);

  await page.mouse.up();
  await expect.poll(() => log.calls).toContain("Seek");

  // It resumes from where it was dropped, not from the last poll (10s, 5.5%).
  const after = await sampleFill(page, 400);
  const values = after.map((s) => 100 + Number(/\((-?[\d.]+)%\)/.exec(s)![1]));
  expect(values[0]).toBeGreaterThan(20);
  expect(values[0]).toBeLessThan(30);
  expect(new Set(after).size).toBeGreaterThan(10);
  expect(values[values.length - 1]).toBeGreaterThan(values[0]);
});

test("reduced motion steps once a second instead of gliding", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // Still tracks real time at the timestamp's cadence, without animating.
  const samples = await sampleFill(page, 1_200);
  expect(samples.length).toBeGreaterThan(20);
  expect(new Set(samples).size).toBeLessThanOrEqual(3);
});
