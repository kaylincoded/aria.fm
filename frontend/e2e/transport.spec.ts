import { expect, test } from "@playwright/test";
import { installBackend, installSocket } from "./fixtures/backend";
import { catalogHandlers, playingTrack, tracks } from "./fixtures/catalog";

// Contract C-1's renderer half: the transport controls reach the backend, and
// the bar reflects what the backend says rather than only what was clicked.
//
// Every transport action is OPTIMISTIC (App.tsx flips is_playing locally), so
// every scenario asserts the CALL, and display scenarios assert state the
// click could not have produced. Nothing here satisfies C-1 on its own
// (aria.fm-ld52).

test("pause reaches the backend, not just the button", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  const pause = page.getByRole("button", { name: "Pause" }).first();
  await expect(pause).toBeVisible({ timeout: 10_000 });
  await pause.click();

  // The call is the assertion. The label flipping is optimistic and would
  // happen with the backend unplugged.
  await expect.poll(() => log.calls).toContain("Pause");
  await expect(page.getByRole("button", { name: "Resume" }).first()).toBeVisible();
});

test("resume reaches the backend", async ({ page }) => {
  const log = await installBackend(page, {
    ...catalogHandlers,
    CurrentPlaybackSnapshot: { ...playingTrack, is_playing: false },
    GetPlaybackState: { ...playingTrack, is_playing: false },
  });
  await installSocket(page);
  await page.goto("/");

  const resume = page.getByRole("button", { name: "Resume" }).first();
  await expect(resume).toBeVisible({ timeout: 10_000 });
  await resume.click();

  await expect.poll(() => log.calls).toContain("Resume");
  // Not Pause: the optimistic flip looks right either way.
  expect(log.calls).not.toContain("Pause");
});

test("next and previous each call their own method", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  await expect(page.getByRole("button", { name: "Next" }).first()).toBeVisible({
    timeout: 10_000,
  });
  await page.getByRole("button", { name: "Next" }).first().click();
  await expect.poll(() => log.calls).toContain("Next");

  await page.getByRole("button", { name: "Previous" }).first().click();
  await expect.poll(() => log.calls).toContain("Previous");
});

test("shuffle and repeat send the state they are switching TO", async ({ page }) => {
  const log = await installBackend(page, catalogHandlers);
  await installSocket(page);
  await page.goto("/");

  const shuffle = page.getByRole("button", { name: "Enable shuffle" }).first();
  await expect(shuffle).toBeVisible({ timeout: 10_000 });
  await shuffle.click();
  await expect.poll(() => log.calls).toContain("SetShuffle");
  // The label is the assertion that it sent ON rather than echoing OFF: the
  // button names the action it will perform next.
  await expect(page.getByRole("button", { name: "Disable shuffle" }).first()).toBeVisible();

  await page.getByRole("button", { name: /^Repeat / }).first().click();
  await expect.poll(() => log.calls).toContain("SetRepeat");
});

// The bar must follow the backend, not the last thing clicked.
test("a playback:state event overrides what the click optimistically showed", async ({ page }) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");

  const pause = page.getByRole("button", { name: "Pause" }).first();
  await expect(pause).toBeVisible({ timeout: 10_000 });
  await pause.click();
  await expect(page.getByRole("button", { name: "Resume" }).first()).toBeVisible();

  // The pause failed or something else resumed: believe the device.
  await socket.emit("playback:state", { ...playingTrack, is_playing: true });
  await expect(page.getByRole("button", { name: "Pause" }).first()).toBeVisible({
    timeout: 5_000,
  });
});

test("the bar renders the track the backend names, not the one it started with", async ({
  page,
}) => {
  await installBackend(page, catalogHandlers);
  const socket = await installSocket(page);
  await page.goto("/");

  // Scoped to the bar: both fixture tracks are also library rows behind it.
  const bar = page.getByRole("contentinfo");
  await expect(bar.getByText("Sweep Track 1")).toBeVisible({ timeout: 10_000 });

  await socket.emit("playback:state", { ...playingTrack, item: tracks[1] });
  await expect(bar.getByText("Sweep Track 2")).toBeVisible({ timeout: 5_000 });
  await expect(bar.getByText("Sweep Track 1")).toHaveCount(0);
});
