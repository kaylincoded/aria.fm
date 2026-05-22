import type { Artist } from "../../types/spotify";
import * as backend from "../backend";
import type { ContextMenuItem } from "../contextMenu";
import * as lib from "../librarySet";
import { artistURL, copyToClipboard } from "../spotifyURL";

export interface ArtistMenuCallbacks {
  toast: (msg: string, kind?: "info" | "error") => void;
}

export function buildArtistMenu(
  artist: Artist,
  cb: ArtistMenuCallbacks,
): ContextMenuItem[] {
  const followed = lib.isSaved("artist", artist.id);

  const items: ContextMenuItem[] = [
    {
      label: followed ? "Unfollow" : "Follow",
      leading: followed ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("artist", artist.id) ?? false;
        lib.setSaved("artist", artist.id, !cur);
        try {
          if (cur) {
            await backend.UnfollowArtists([artist.id]);
          } else {
            await backend.FollowArtists([artist.id]);
          }
        } catch (e) {
          lib.invalidate("artist", artist.id);
          cb.toast(`Could not update follow: ${describe(e)}`);
        }
      },
    },
    { kind: "separator" },
    {
      label: "Share",
      trailing: "submenu",
      submenu: [
        {
          label: "Copy link to artist",
          trailing: "external",
          onSelect: async () => {
            const ok = await copyToClipboard(artistURL(artist.id));
            cb.toast(
              ok ? "Link copied to clipboard" : "Could not copy link",
              ok ? "info" : "error",
            );
          },
        },
      ],
    },
  ];

  if (followed === undefined) {
    void lib.fetchSaved("artist", artist.id);
  }

  return items;
}

function describe(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
