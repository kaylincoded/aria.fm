import type { ToastFn } from "../components/Toast";
// Shared actions behind the "Add to playlist" submenu, so the track
// menu builder doesn't need extra callbacks threaded through every page
// that renders it (TrackRow, NowPlayingBar, …). Toasts come from the
// menu's own toast callback.

import * as backend from "./backend";
import { formatError } from "./format";
import { addCreatedPlaylist } from "./userContext";

type Toast = ToastFn;

// addUrisToPlaylist appends the given track URIs to an existing playlist.
export async function addUrisToPlaylist(
  playlistID: string,
  playlistName: string,
  uris: string[],
  toast: Toast,
): Promise<void> {
  try {
    await backend.AddTracksToPlaylist(playlistID, uris);
    toast(`Added to ${playlistName}`, "info");
  } catch (e) {
    toast(formatError(e, "Couldn't add to playlist"));
  }
}

// addCreatedPlaylistWithUris creates a private playlist with the given
// name and seeds it with the URIs. The new playlist is pushed into the
// userContext cache so it shows up in the submenu + Library tab right
// away. Called by the "+ New playlist" name prompt.
export async function addCreatedPlaylistWithUris(
  name: string,
  uris: string[],
  toast: Toast,
): Promise<void> {
  try {
    const p = await backend.CreatePlaylist(name, "");
    addCreatedPlaylist(p);
    if (uris.length > 0) {
      await backend.AddTracksToPlaylist(p.id, uris);
    }
    toast(`Created "${p.name}"`, "info");
  } catch (e) {
    toast(formatError(e, "Couldn't create playlist"));
  }
}
