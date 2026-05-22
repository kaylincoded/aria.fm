import type { Playlist } from "../../types/spotify";
import * as backend from "../backend";
import type { ContextMenuItem } from "../contextMenu";
import * as lib from "../librarySet";
import { copyToClipboard, playlistURL } from "../spotifyURL";

export interface PlaylistMenuCallbacks {
  // The signed-in user's Spotify ID. When set and matching the
  // playlist's owner, "Save / Unsave" is hidden (your own playlists
  // are implicitly in your library, and Spotify rejects follow on
  // playlists you own). Pass undefined to fall back to the public
  // surface (save toggle visible).
  currentUserID?: string;
  toast: (msg: string, kind?: "info" | "error") => void;
}

// buildPlaylistMenu produces the M2.X tracer surface for a playlist.
// Owner-only ops — Edit details, Delete playlist, Add tracks via the
// add-to-playlist submenu — land in M2.4 (aria.fm-m9v.7.4) when the
// edit modal + create-playlist flows are in place.
export function buildPlaylistMenu(
  playlist: Playlist,
  cb: PlaylistMenuCallbacks,
): ContextMenuItem[] {
  const saved = lib.isSaved("playlist", playlist.id);
  const isOwn =
    !!cb.currentUserID && playlist.owner?.id === cb.currentUserID;

  const items: ContextMenuItem[] = [];

  if (!isOwn) {
    items.push({
      label: saved ? "Remove from Your Library" : "Save to Your Library",
      leading: saved ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("playlist", playlist.id) ?? false;
        lib.setSaved("playlist", playlist.id, !cur);
        try {
          if (cur) {
            await backend.UnfollowPlaylist(playlist.id);
          } else {
            await backend.FollowPlaylist(playlist.id);
          }
        } catch (e) {
          lib.invalidate("playlist", playlist.id);
          cb.toast(`Could not update library: ${describe(e)}`);
        }
      },
    });
    items.push({ kind: "separator" });
  }

  items.push({
    label: "Share",
    trailing: "submenu",
    submenu: [
      {
        label: "Copy link to playlist",
        trailing: "external",
        onSelect: async () => {
          const ok = await copyToClipboard(playlistURL(playlist.id));
          cb.toast(
            ok ? "Link copied to clipboard" : "Could not copy link",
            ok ? "info" : "error",
          );
        },
      },
    ],
  });

  if (!isOwn && saved === undefined) {
    void lib.fetchSaved("playlist", playlist.id);
  }

  return items;
}

function describe(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
