import type { ToastFn } from "../components/Toast";
// Shared actions behind the "Add to playlist" submenu, so the track menu
// builder doesn't need callbacks threaded through every page that renders it.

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

// addCreatedPlaylistWithUris creates a private playlist seeded with the URIs
// and pushes it into the userContext cache so the submenu and Library tab
// show it right away.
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
