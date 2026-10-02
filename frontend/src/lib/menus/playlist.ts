import type { ToastFn } from "../../components/Toast";
import type { Playlist } from "../../types/spotify";
import * as backend from "../backend";
import { formatError } from "../format";
import type { ContextMenuItem } from "../contextMenu";
import { goToRadioItem, startRadioItem } from "./radio";
import * as lib from "../librarySet";
import { copyToClipboard, playlistURL } from "../spotifyURL";

export interface PlaylistMenuCallbacks {
  // The signed-in user's Spotify ID. When set and matching the
  // playlist's owner, "Save / Unsave" is hidden (your own playlists
  // are implicitly in your library, and Spotify rejects follow on
  // playlists you own) and the owner ops (Edit / Delete) appear
  // instead. Pass undefined to fall back to the public surface.
  currentUserID?: string;
  navRadio?: (seedUri: string) => void;
  toast: ToastFn;
  // Owner-only ops, supplied by usePlaylistOps(). When omitted the
  // Edit / Delete rows are skipped even for an owned playlist.
  onEdit?: (p: Playlist) => void;
  onDelete?: (p: Playlist) => void;
}

// buildPlaylistMenu produces the playlist context menu. Owned playlists
// get Edit details + Delete (and no save toggle); others get the
// save/unsave toggle. Both get a share link.
export function buildPlaylistMenu(
  playlist: Playlist,
  cb: PlaylistMenuCallbacks,
): ContextMenuItem[] {
  const saved = lib.isSaved("playlist", playlist.id);
  const isOwn =
    !!cb.currentUserID && playlist.owner?.id === cb.currentUserID;

  const items: ContextMenuItem[] = [];

  if (isOwn) {
    if (cb.onEdit) {
      items.push({ label: "Edit details", onSelect: () => cb.onEdit!(playlist) });
    }
    if (cb.onDelete) {
      items.push({
        label: "Delete playlist",
        danger: true,
        onSelect: () => cb.onDelete!(playlist),
      });
    }
    if (items.length > 0) items.push({ kind: "separator" });
  } else {
    items.push({
      label: saved ? "Remove from your library" : "Save to your library",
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
          cb.toast(formatError(e, "Could not update library"));
        }
      },
    });
    items.push({ kind: "separator" });
  }

  // Radio applies to owned and followed playlists alike.
  items.push(startRadioItem(playlist.uri, cb.toast));
  if (cb.navRadio) items.push(goToRadioItem(playlist.uri, cb.navRadio));
  items.push({ kind: "separator" });

  items.push({
    label: "Copy link to playlist",
    trailing: "external",
    onSelect: async () => {
      const ok = await copyToClipboard(playlistURL(playlist.id));
      cb.toast(
        ok ? "Link copied to clipboard" : "Could not copy link",
        ok ? "info" : "error",
        ok ? "link" : "error",
      );
    },
  });

  if (!isOwn && saved === undefined) {
    void lib.fetchSaved("playlist", playlist.id);
  }

  return items;
}
