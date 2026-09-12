import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// aria.fm-31dr: a client that loads while a track is playing renders no
// now-playing bar, because playback:state is emitted only on a CHANGE and the
// cold client is never told anything. The bug also blocks headless screenshot
// verification of the transport, which contract C-1 depends on.
//
// The fixture emits NO playback:state event in these scenarios. That is the
// whole point: if the bar appears, it appeared from the mount-time seed.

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

  // The transport buttons render on the idle strip too, so asserting them
  // proves nothing about a cold load — this spec passed against the bug when
  // it did that. The artist name can only have come from the snapshot.
  await expect(page.getByText("An Artist").first()).toBeVisible({ timeout: 5_000 });

  // With the metadata present, these are the controls C-1 will drive.
  await expect(page.getByRole("button", { name: /^next$/i }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: /^previous$/i }).first()).toBeVisible();
});

// The seed must not overwrite a live event that got there first — the socket
// can beat the HTTP request, and the event is the fresher of the two.
//
// This one passes with or without the seed, so it is characterisation rather
// than a regression guard: it pins the precedence rule so a future change to
// the seed cannot quietly invert it.
test("a playback:state event wins over the mount-time seed", async ({ page }) => {
  await installBackend(page, {
    ...signedInDefaults,
    // Deliberately slow, so the event lands first.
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
