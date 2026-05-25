// Shared actions behind the "Add to playlist" submenu, so the track
// menu builder doesn't need extra callbacks threaded through every page
// that renders it (TrackRow, NowPlayingBar, …). Toasts come from the
// menu's own toast callback.

import * as backend from "./backend";
import { formatError } from "./format";
import { addCreatedPlaylist } from "./userContext";

type Toast = (msg: string, kind?: "info" | "error") => void;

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

// createPlaylistWithUris creates a fresh private playlist and seeds it
// with the given URIs. The new playlist is pushed into the userContext
// cache so it shows up in the submenu right away.
export async function createPlaylistWithUris(
  uris: string[],
  toast: Toast,
): Promise<void> {
  try {
    const p = await backend.CreatePlaylist("New Playlist", "");
    addCreatedPlaylist(p);
    if (uris.length > 0) {
      await backend.AddTracksToPlaylist(p.id, uris);
    }
    toast(`Created "${p.name}"`, "info");
  } catch (e) {
    toast(formatError(e, "Couldn't create playlist"));
  }
}
