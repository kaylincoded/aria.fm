import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// aria.fm-qdud: connectivity loss blanked the library and lost scroll
// position. LibraryPage never clears its own items — the list was destroyed
// by UNMOUNT, because a terminal session state swapped the whole subtree out
// through a ternary and React takes every child's state with it.
//
// Induced through the session state the app actually reacts to, never by
// reaching into a component (w4/w5's rule: the drop is induced at the
// interface, not by calling a setter).

const tracks = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    added_at: "2026-01-01T00:00:00Z",
    track: {
      uri: `spotify:track:t${i}`,
      name: `Saved Track ${i}`,
      duration_ms: 200_000,
      artists: [{ uri: "spotify:artist:a", name: "An Artist" }],
      album: { uri: "spotify:album:a", name: "An Album", images: [] },
    },
  }));

const libraryFixture = {
  ...signedInDefaults,
  GetSavedTracks: { items: tracks(50), total: 50, limit: 50, offset: 0 },
  GetSavedAlbums: { items: [], total: 0, limit: 50, offset: 0 },
  GetFollowedArtists: { items: [], total: 0 },
  GetPlaylists: { items: [], total: 0, limit: 50, offset: 0 },
};

// What distinguishes "kept" from "rebuilt" is NOT whether the rows are
// visible afterwards — an unmounted LibraryPage remounts and refetches, and
// the rows come back looking identical while the scroll position and every
// loaded page beyond the first are gone. The observable difference is the
// refetch itself.
test("a terminal account state does not remount the library", async ({ page }) => {
  const log = await installBackend(page, libraryFixture);
  const socket = await installSocket(page);
  await page.goto("/");

  const firstRow = page.getByText("Saved Track 0").first();
  await expect(firstRow).toBeVisible({ timeout: 5_000 });
  const before = log.calls.filter((c) => c === "GetSavedTracks").length;
  expect(before).toBeGreaterThan(0); // the fixture is actually feeding the page

  // Force the state that used to swap the whole subtree out.
  await socket.emit("session:state", { state: "premium-required", attempt: 0, next_retry_ms: 0 });
  await expect(page.getByText(/premium/i).first()).toBeVisible({ timeout: 5_000 });

  await socket.emit("session:state", { state: "connected", attempt: 0, next_retry_ms: 0 });
  await expect(firstRow).toBeVisible({ timeout: 5_000 });
  await page.waitForTimeout(500);

  const after = log.calls.filter((c) => c === "GetSavedTracks").length;
  expect(after).toBe(before);
});

// Scroll position is the user-visible half of the same thing.
test("scroll position survives a terminal account state", async ({ page }) => {
  await installBackend(page, libraryFixture);
  const socket = await installSocket(page);
  await page.goto("/");
  await expect(page.getByText("Saved Track 0").first()).toBeVisible({ timeout: 5_000 });

  const scroller = page.locator("main").first();
  await scroller.evaluate((el) => el.scrollTo(0, 600));
  await page.waitForTimeout(200);
  const scrolled = await scroller.evaluate((el) => el.scrollTop);
  expect(scrolled).toBeGreaterThan(0);

  await socket.emit("session:state", { state: "premium-required", attempt: 0, next_retry_ms: 0 });
  await expect(page.getByText(/premium/i).first()).toBeVisible({ timeout: 5_000 });
  await socket.emit("session:state", { state: "connected", attempt: 0, next_retry_ms: 0 });
  await page.waitForTimeout(500);

  const restored = await scroller.evaluate((el) => el.scrollTop);
  expect(restored).toBe(scrolled);
});

// The two cases above induce a TERMINAL account state (premium-required),
// which is what aria.fm-jabx fixed. Neither covers the scenario in the
// report, which was an ordinary connectivity blip: reconnecting, then
// disconnected, then back. That path renders a different affordance (the slim
// ConnectionBanner rather than the covering prompt), so a regression there
// would not be caught by either test above.
//
// The banner is asserted as well as the rows, because "the library survived"
// is only half the contract — the outage still has to be VISIBLE. A version
// that silently ignored the state entirely would pass a rows-only assertion.
test("a connectivity blip keeps the library and shows the banner", async ({ page }) => {
  const log = await installBackend(page, libraryFixture);
  const socket = await installSocket(page);
  await page.goto("/");

  const firstRow = page.getByText("Saved Track 0").first();
  await expect(firstRow).toBeVisible({ timeout: 5_000 });
  const before = log.calls.filter((c) => c === "GetSavedTracks").length;
  expect(before).toBeGreaterThan(0);

  const scroller = page.locator("main").first();
  await scroller.evaluate((el) => el.scrollTo(0, 600));
  await page.waitForTimeout(200);
  const scrolled = await scroller.evaluate((el) => el.scrollTop);
  expect(scrolled).toBeGreaterThan(0);

  // The drop, as the backend reports it: the reconnect scheduler's first
  // attempt, then giving up. app/app.go takes this path for a network-level
  // token failure (status 0 is transient, not ErrRefreshTokenRevoked), so
  // this is the state sequence a real outage produces.
  await socket.emit("session:state", {
    state: "reconnecting",
    attempt: 1,
    max_attempts: 5,
    next_retry_in_ms: 2_000,
  });
  await expect(page.getByText(/Reconnecting to Spotify/i).first()).toBeVisible({
    timeout: 5_000,
  });
  await expect(firstRow).toBeVisible();

  await socket.emit("session:state", { state: "disconnected", attempt: 5, max_attempts: 5 });
  await expect(page.getByText(/Disconnected from Spotify/i).first()).toBeVisible({
    timeout: 5_000,
  });
  await expect(firstRow).toBeVisible();

  await socket.emit("session:state", { state: "connected", attempt: 0, next_retry_in_ms: 0 });
  await expect(page.getByText(/Disconnected from Spotify/i)).toHaveCount(0, { timeout: 5_000 });
  await page.waitForTimeout(500);

  // Never unmounted: no refetch, and the scroll position is where it was.
  expect(log.calls.filter((c) => c === "GetSavedTracks").length).toBe(before);
  expect(await scroller.evaluate((el) => el.scrollTop)).toBe(scrolled);
});
