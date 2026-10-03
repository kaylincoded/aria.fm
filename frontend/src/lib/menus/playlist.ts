import type { ToastFn } from "../../components/Toast";
import type { Playlist } from "@aria-fm/sdk";
import type { Playlist as LegacyPlaylist } from "../../types/spotify";
import { legacyId, legacyPlaylist, legacyUri } from "../legacy";
import * as backend from "../backend";
import { formatError } from "../format";
import type { ContextMenuItem } from "../contextMenu";
import { goToRadioItem, startRadioItem } from "./radio";
import * as lib from "../librarySet";
import { copyToClipboard } from "../spotifyURL";

export interface PlaylistMenuCallbacks {
  navRadio?: (seedUri: string) => void;
  toast: ToastFn;
  // Owner-only ops, supplied by usePlaylistOps(). When omitted the
  // Edit / Delete rows are skipped even for an owned playlist. They take
  // the legacy shape: the playlist editor is legacy until lf48.3.4.
  onEdit?: (p: LegacyPlaylist) => void;
  onDelete?: (p: LegacyPlaylist) => void;
}

// buildPlaylistMenu produces the playlist context menu. The listener's own
// playlists (ownedByListener, decided by the provider) get Edit details +
// Delete and no save toggle: they're in the library by being theirs. Others
// get the save toggle. Both get a share link.
export function buildPlaylistMenu(
  playlist: Playlist,
  cb: PlaylistMenuCallbacks,
): ContextMenuItem[] {
  const id = legacyId(playlist.refs);
  const uri = legacyUri(playlist.refs);
  const saved = lib.isSaved("playlist", id);
  const isOwn = playlist.ownedByListener;

  const items: ContextMenuItem[] = [];

  if (isOwn) {
    if (cb.onEdit) {
      items.push({ label: "Edit details", onSelect: () => cb.onEdit!(legacyPlaylist(playlist)) });
    }
    if (cb.onDelete) {
      items.push({
        label: "Delete playlist",
        danger: true,
        onSelect: () => cb.onDelete!(legacyPlaylist(playlist)),
      });
    }
    if (items.length > 0) items.push({ kind: "separator" });
  } else {
    items.push({
      label: saved ? "Remove from your library" : "Save to your library",
      leading: saved ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("playlist", id) ?? false;
        lib.setSaved("playlist", id, !cur);
        try {
          if (cur) {
            await backend.UnfollowPlaylist(id);
          } else {
            await backend.FollowPlaylist(id);
          }
        } catch (e) {
          lib.invalidate("playlist", id);
          cb.toast(formatError(e, "Could not update library"));
        }
      },
    });
    items.push({ kind: "separator" });
  }

  // Radio applies to owned and followed playlists alike.
  items.push(startRadioItem(uri, cb.toast));
  if (cb.navRadio) items.push(goToRadioItem(uri, cb.navRadio));
  const link = playlist.share?.url;
  if (link) items.push({ kind: "separator" }, {
    label: "Copy link to playlist",
    trailing: "external",
    onSelect: async () => {
      const ok = await copyToClipboard(link);
      cb.toast(
        ok ? "Link copied to clipboard" : "Could not copy link",
        ok ? "info" : "error",
        ok ? "link" : "error",
      );
    },
  });

  if (!isOwn && saved === undefined) {
    void lib.fetchSaved("playlist", id);
  }

  return items;
}
