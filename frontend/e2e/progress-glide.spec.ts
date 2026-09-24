import { expect, test, type Page } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, playingTrack, tracks } from "./fixtures/catalog";

// The seek bar's glide (aria.fm-yvdb). It used to add 250ms to a state value
// on a 250ms interval — four visible steps a second — and emitLoop's 2s poll
// reset it on top of that. It now reads a clock per frame and writes one
// transform on one element.
//
// Two different things have to be true, and the first version of this file
// only checked one of them. The VALUE has to change every frame, and the PAINT
// has to change with it. They came apart: the fill was a gradient hard stop,
// which cannot land between two pixels, so a property moving 60 times a second
// rendered about eight times a second and the bar still ticked. Every spec
// here that is about smoothness reads pixels. The ones about POSITION read the
// transform, which is exact and needs no screenshot.
//
// The honest limit of this tier is unchanged: it proves the renderer given
// these frames, not that the Go side sends them.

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

// THE regression. Everything else here can pass while the bar still ticks.
//
// Nothing moves during this one: the player is paused and the position is set
// by hand, so there is no timing in it at all. The positions are a fifth of a
// pixel apart — 30ms of a three-minute track across a 1280px bar is about
// 0.2px — and each one has to render differently from the last. A fill that
// snaps to whole pixels renders at most two images across the whole sweep,
// which is what the gradient hard stop this replaced did.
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

  // The assertion that fails against the interval this replaced: at 250ms it
  // could produce at most four distinct values in 800ms, whatever the sample
  // rate. A frame-driven bar produces one per frame.
  expect(new Set(samples).size).toBeGreaterThan(20);

  // And it only ever goes forwards. A correction absorbed at more than real
  // speed would show up here as a step back mid-glide.
  const values = samples.map((s) => 100 + Number(/\((-?[\d.]+)%\)/.exec(s)![1]));
  expect(values.every((v, i) => i === 0 || v >= values[i - 1])).toBe(true);
  expect(values[values.length - 1]).toBeGreaterThan(values[0]);
});

// The 2s reconcile stays authoritative. A glide that drifts from the real
// position and then jumps at the poll is worse than the staircase, because it
// is wrong for two seconds at a time rather than merely stepped.
// The thumb, which had the fill's disease one level up (aria.fm-v27k). It was
// the native range thumb, positioned from the input's VALUE — and that value is
// quantised twice, by displayMs moving once a second and by step=1000 snapping
// a range value to whole seconds. So the dot jumped ~9px once a second while
// the line it rides moved every frame.
//
// Measured through the element's own rect rather than its style string: the
// rect is what the transform actually resolved to, and it is fractional.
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
  // The assertion that fails against a value-driven thumb: quantised to whole
  // seconds it can take at most two distinct positions in 800ms, however often
  // it is sampled.
  expect(new Set(samples).size).toBeGreaterThan(20);
  expect(samples.every((v, i) => i === 0 || v >= samples[i - 1])).toBe(true);
});

test("the thumb stays on the end of the line", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // Paused, so nothing moves between the two reads and the comparison is of
  // one instant. A dot that lags the line by even a few pixels reads as the
  // two being different controls.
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
    // centred, and that is the fill's leading edge.
    expect(Math.abs(bar.x - fillEnd)).toBeLessThan(1);
  }
});

test("the dot renders at sub-pixel steps, not whole ones", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  // The dot is transparent at rest by design, so hover to reveal it. Without
  // this the strip below is six identical images of an empty line and the test
  // passes for the wrong reason.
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

  // Same sweep the line's own spec uses: roughly one pixel of travel, six
  // renderings. A dot snapped to the input's value renders one.
  expect(new Set(shots).size).toBe(6);
});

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

test("a drag owns the bar; the glide does not fight it", async ({ page }) => {
  const log = await installBackend(page, { ...catalogHandlers, Seek: null });
  const socket = await installSocket(page);
  await page.goto("/");
  await barReady(page);

  const box = (await page.locator(SEEK).boundingBox())!;
  const y = box.y + box.height / 2;
  const at = (frac: number) => box.x + box.width * frac;

  // Press three quarters of the way along and hold. The clock is still
  // running underneath; what must not happen is the bar creeping away from
  // the thumb while the user holds it.
  await page.mouse.move(at(0.75), y);
  await page.mouse.down();
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeGreaterThan(70);

  // A poll lands mid-gesture, as one will every two seconds. Authoritative is
  // not the same as unconditional: the thumb is under the user's finger, and
  // the bar yanking out from under it to 5% would be the control fighting the
  // hand holding it.
  await socket.emit("playback:state", { ...playingTrack, progress_ms: 10_000 });

  const held = await sampleFill(page, 600);
  expect(held.length).toBeGreaterThan(10);
  // Both halves matter. Constant alone would also be true of a bar that
  // snapped to the poll's 5% and sat there, which is the failure.
  expect(new Set(held).size).toBe(1);
  expect(100 + Number(/\((-?[\d.]+)%\)/.exec(held[0])![1])).toBeGreaterThan(70);

  // Drag back down, still holding: the bar follows the pointer, including
  // backwards, which the clock would never do on its own.
  await page.mouse.move(at(0.25), y);
  await expect.poll(() => fillNow(page), { timeout: 1_000 }).toBeLessThan(30);

  await page.mouse.up();
  await expect.poll(() => log.calls).toContain("Seek");

  // And it picks the clock back up from where it was dropped, rather than
  // from wherever the last poll left it (10s, 5.5%).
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

  // Functional, not decorative: the bar still tracks real time, at the cadence
  // of the timestamp beside it. What it must not do is animate.
  const samples = await sampleFill(page, 1_200);
  expect(samples.length).toBeGreaterThan(20);
  expect(new Set(samples).size).toBeLessThanOrEqual(3);
});
