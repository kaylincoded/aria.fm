import type { Track } from "../../types/spotify";
import * as backend from "../backend";
import type { ContextMenuItem } from "../contextMenu";
import * as lib from "../librarySet";
import { copyToClipboard, trackURL } from "../spotifyURL";

export interface TrackMenuCallbacks {
  navArtist: (id: string) => void;
  navAlbum: (id: string) => void;
  // Push a toast. kind defaults to "error" in the underlying provider,
  // so confirmation toasts must opt into "info".
  toast: (msg: string, kind?: "info" | "error") => void;
}

// buildTrackMenu produces the right-click items for a single track.
// Saved-state is read synchronously from librarySet; if unknown, the
// "Save" label is shown and an async refresh kicks off so the next
// open is accurate.
export function buildTrackMenu(
  track: Track,
  cb: TrackMenuCallbacks,
): ContextMenuItem[] {
  const saved = lib.isSaved("track", track.id);

  const items: ContextMenuItem[] = [
    {
      label: saved ? "Remove from Liked Songs" : "Save to Liked Songs",
      leading: saved ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("track", track.id) ?? false;
        lib.setSaved("track", track.id, !cur);
        try {
          if (cur) {
            await backend.RemoveSavedTracks([track.id]);
          } else {
            await backend.SaveTracks([track.id]);
          }
        } catch (e) {
          lib.invalidate("track", track.id);
          cb.toast(`Could not update Liked Songs: ${describe(e)}`);
        }
      },
    },
    {
      label: "Add to queue",
      onSelect: async () => {
        try {
          await backend.AddToQueue(track.uri);
          cb.toast("Added to queue", "info");
        } catch (e) {
          cb.toast(`Could not add to queue: ${describe(e)}`);
        }
      },
    },
    { kind: "separator" },
  ];

  // Multi-artist tracks open a submenu listing the artists by name;
  // single-artist tracks navigate directly. Matches Spotify desktop.
  if (track.artists.length === 1) {
    const a = track.artists[0];
    items.push({
      label: "Go to artist",
      onSelect: () => cb.navArtist(a.id),
    });
  } else if (track.artists.length > 1) {
    items.push({
      label: "Go to artist",
      trailing: "submenu",
      submenu: track.artists.map((a) => ({
        label: a.name,
        onSelect: () => cb.navArtist(a.id),
      })),
    });
  }

  if (track.album?.id) {
    items.push({
      label: "Go to album",
      onSelect: () => cb.navAlbum(track.album.id),
    });
  }

  items.push({ kind: "separator" });

  items.push({
    label: "Share",
    trailing: "submenu",
    submenu: [
      {
        label: "Copy link to song",
        trailing: "external",
        onSelect: async () => {
          const ok = await copyToClipboard(trackURL(track.id));
          cb.toast(
            ok ? "Link copied to clipboard" : "Could not copy link",
            ok ? "info" : "error",
          );
        },
      },
    ],
  });

  if (saved === undefined) {
    void lib.fetchSaved("track", track.id);
  }

  return items;
}

function describe(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
