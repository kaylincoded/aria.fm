import type { ToastFn } from "../../components/Toast";
import type { Artist } from "@aria-fm/sdk";
import { legacyId, legacyUri } from "../legacy";
import * as backend from "../backend";
import { formatError } from "../format";
import type { ContextMenuItem } from "../contextMenu";
import { goToRadioItem, startRadioItem } from "./radio";
import * as lib from "../librarySet";
import { copyToClipboard } from "../spotifyURL";

export interface ArtistMenuCallbacks {
  navRadio?: (seedUri: string) => void;
  toast: ToastFn;
}

export function buildArtistMenu(
  artist: Artist,
  cb: ArtistMenuCallbacks,
): ContextMenuItem[] {
  const id = legacyId(artist.refs);
  const uri = legacyUri(artist.refs);
  const followed = lib.isSaved("artist", id);

  const items: ContextMenuItem[] = [
    {
      label: followed ? "Unfollow" : "Follow",
      leading: followed ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("artist", id) ?? false;
        lib.setSaved("artist", id, !cur);
        try {
          if (cur) {
            await backend.UnfollowArtists([id]);
          } else {
            await backend.FollowArtists([id]);
          }
        } catch (e) {
          lib.invalidate("artist", id);
          cb.toast(formatError(e, "Could not update follow"));
        }
      },
    },
    startRadioItem(uri, cb.toast),
    ...(cb.navRadio ? [goToRadioItem(uri, cb.navRadio)] : []),
  ];
  const link = artist.share?.url;
  if (link) {
    items.push({ kind: "separator" }, {
      label: "Copy link to artist",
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
  }

  if (followed === undefined) {
    void lib.fetchSaved("artist", id);
  }

  return items;
}
