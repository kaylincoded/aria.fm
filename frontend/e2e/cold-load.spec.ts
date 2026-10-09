import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// aria.fm-31dr: playback:state is emitted only on a CHANGE, so a client that
// loads mid-track must seed the now-playing bar at mount. The fixture emits
// NO playback:state event here: if the bar appears, it came from the seed.

const playingTrack = {
  is_playing: true,
  progress_ms: 42_000,
  item: {
    uri: "spotify:track:abc",
    name: "A Track That Is Playing",
    duration_ms: 210_000,
    artists: [{ uri: "spotify:artist:a", name: "An Artist" }],
    album: { uri: "spotify:album:a", name: "An Album", images: [] },
  },
};

test("cold load with active playback renders the now-playing bar", async ({ page }) => {
  const log = await installBackend(page, {
    ...signedInDefaults,
    CurrentPlaybackSnapshot: playingTrack,
  });
  await installSocket(page);

  await page.goto("/");

  // The track title is what a user would look for to know the bar is there.
  await expect(page.getByText("A Track That Is Playing").first()).toBeVisible({ timeout: 5_000 });

  // And it came from the seed, not from an event — the fixture sent none.
  expect(log.calls).toContain("CurrentPlaybackSnapshot");
});

test("a cold load shows the track's metadata, not just an idle strip", async ({ page }) => {
  await installBackend(page, {
    ...signedInDefaults,
    CurrentPlaybackSnapshot: playingTrack,
  });
  await installSocket(page);
  await page.goto("/");

  // The transport buttons render on the idle strip too, so assert the artist
  // name, which can only have come from the snapshot.
  await expect(page.getByText("An Artist").first()).toBeVisible({ timeout: 5_000 });

  // With the metadata present, these are the controls C-1 will drive.
  await expect(page.getByRole("button", { name: /^next$/i }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: /^previous$/i }).first()).toBeVisible();
});

// The seed must not overwrite a live event: the event is the fresher of the
// two. This passes with or without the seed; it pins the precedence rule.
test("a playback:state event wins over the mount-time seed", async ({ page }) => {
  await installBackend(page, {
    ...signedInDefaults,
    CurrentPlaybackSnapshot: playingTrack,
  });
  const socket = await installSocket(page);
  await page.goto("/");

  await socket.emit("playback:state", {
    ...playingTrack,
    item: { ...playingTrack.item, name: "The Fresher Event Track" },
  });

  await expect(page.getByText("The Fresher Event Track").first()).toBeVisible({ timeout: 5_000 });
});
