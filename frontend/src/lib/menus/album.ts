import type { ToastFn } from "../../components/Toast";
import type { Album } from "../../types/spotify";
import * as backend from "../backend";
import { formatError } from "../format";
import type { ContextMenuItem } from "../contextMenu";
import { goToRadioItem, startRadioItem } from "./radio";
import * as lib from "../librarySet";
import { albumURL, copyToClipboard } from "../spotifyURL";

export interface AlbumMenuCallbacks {
  navArtist: (id: string) => void;
  navRadio?: (seedUri: string) => void;
  toast: ToastFn;
}

// buildAlbumMenu produces the right-click items for an album. The
// "Add to queue" item (which would loop over the album's tracks) is
// deliberately deferred to M2.4 alongside the playlist queue work —
// pulling it in here requires reasoning about partial track-list pages.
export function buildAlbumMenu(
  album: Album,
  cb: AlbumMenuCallbacks,
): ContextMenuItem[] {
  const saved = lib.isSaved("album", album.id);
  const artists = album.artists ?? [];

  const items: ContextMenuItem[] = [
    {
      label: saved ? "Remove from your library" : "Save to your library",
      leading: saved ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("album", album.id) ?? false;
        lib.setSaved("album", album.id, !cur);
        try {
          if (cur) {
            await backend.RemoveSavedAlbums([album.id]);
          } else {
            await backend.SaveAlbums([album.id]);
          }
        } catch (e) {
          lib.invalidate("album", album.id);
          cb.toast(formatError(e, "Could not update library"));
        }
      },
    },
    startRadioItem(album.uri, cb.toast),
    ...(cb.navRadio ? [goToRadioItem(album.uri, cb.navRadio)] : []),
    { kind: "separator" },
  ];

  if (artists.length === 1) {
    const a = artists[0];
    items.push({
      label: "Go to artist",
      onSelect: () => cb.navArtist(a.id),
    });
  } else if (artists.length > 1) {
    items.push({
      label: "Go to artist",
      trailing: "submenu",
      submenu: artists.map((a) => ({
        label: a.name,
        onSelect: () => cb.navArtist(a.id),
      })),
    });
  }

  items.push({ kind: "separator" });

  items.push({
    label: "Copy link to album",
    trailing: "external",
    onSelect: async () => {
      const ok = await copyToClipboard(albumURL(album.id));
      cb.toast(
        ok ? "Link copied to clipboard" : "Could not copy link",
        ok ? "info" : "error",
        ok ? "link" : "error",
      );
    },
  });

  if (saved === undefined) {
    void lib.fetchSaved("album", album.id);
  }

  return items;
}
