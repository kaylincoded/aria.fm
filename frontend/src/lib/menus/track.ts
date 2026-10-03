import type { ToastFn } from "../../components/Toast";
import type { Track } from "@aria-fm/sdk";
import { legacyId, legacyTrack, legacyUri } from "../legacy";
import { addUrisToPlaylist } from "../addToPlaylist";
import * as backend from "../backend";
import { formatError } from "../format";
import type { ContextMenuItem } from "../contextMenu";
import { goToRadioItem, startRadioItem } from "./radio";
import * as lib from "../librarySet";
import { requestNewPlaylist } from "../playlistOps";
import { creditsAvailable, requestCredits } from "../creditsOps";
import { copyToClipboard } from "../spotifyURL";
import {
  ensureCurrentUserID,
  ensureUserPlaylists,
  peekCurrentUserID,
  peekUserPlaylists,
} from "../userContext";

export interface TrackMenuCallbacks {
  navArtist: (id: string) => void;
  navAlbum: (id: string) => void;
  // Navigate to a radio station's browse page. When omitted, the
  // "Go to radio" entry is hidden ("Start radio" still shows).
  navRadio?: (seedUri: string) => void;
  // Push a toast. kind defaults to "error" in the underlying provider,
  // so confirmation toasts must opt into "info".
  toast: ToastFn;
  // Open the credits modal (aria.fm-mtcj). Defaults to requestCredits, so
  // no call site can forget to OFFER the entry; a site with teardown of
  // its own overrides it to run that first. The command palette has to:
  // opening a modal leaves the palette, and it does not close itself.
  viewCredits?: (track: Track) => void;
}

// buildTrackMenu produces the right-click items for a single track.
// Saved-state is read synchronously from librarySet; if unknown, the
// "Save" label is shown and an async refresh kicks off so the next
// open is accurate.
export function buildTrackMenu(
  track: Track,
  cb: TrackMenuCallbacks,
): ContextMenuItem[] {
  const id = legacyId(track.refs);
  const uri = legacyUri(track.refs);
  const saved = lib.isSaved("track", id);

  // Add-to-playlist submenu: "+ New playlist" + the user's own playlists
  // (filtered to owned — adding to a followed-but-not-owned playlist
  // 403s). Lazily loads the playlist list; the open menu re-renders via
  // userContext's subscribe once it arrives.
  ensureUserPlaylists();
  ensureCurrentUserID();
  const uid = peekCurrentUserID();
  const ownPlaylists = (peekUserPlaylists() ?? []).filter(
    (p) => !uid || p.owner?.id === uid,
  );
  const addToPlaylistSub: ContextMenuItem[] = [
    {
      label: "+ New playlist",
      onSelect: () => requestNewPlaylist([uri]),
    },
  ];
  if (ownPlaylists.length > 0) {
    addToPlaylistSub.push({ kind: "separator" });
    for (const p of ownPlaylists) {
      addToPlaylistSub.push({
        label: p.name,
        onSelect: () => addUrisToPlaylist(p.id, p.name, [uri], cb.toast),
      });
    }
  }

  const items: ContextMenuItem[] = [
    {
      label: saved ? "Remove from Liked Songs" : "Save to Liked Songs",
      leading: saved ? "check" : undefined,
      onSelect: async () => {
        const cur = lib.isSaved("track", id) ?? false;
        lib.setSaved("track", id, !cur);
        try {
          if (cur) {
            await backend.RemoveSavedTracks([id]);
          } else {
            await backend.SaveTracks([id]);
          }
        } catch (e) {
          lib.invalidate("track", id);
          cb.toast(formatError(e, "Could not update Liked Songs"));
        }
      },
    },
    {
      label: "Add to playlist",
      trailing: "submenu",
      submenu: addToPlaylistSub,
    },
    {
      label: "Add to queue",
      onSelect: async () => {
        try {
          await backend.AddToQueue(uri);
          cb.toast("Added to queue", "info", "queue");
        } catch (e) {
          cb.toast(formatError(e, "Could not add to queue"));
        }
      },
    },
    startRadioItem(uri, cb.toast),
    ...(cb.navRadio ? [goToRadioItem(uri, cb.navRadio)] : []),
    { kind: "separator" },
  ];

  // Multi-artist tracks open a submenu listing the artists by name;
  // single-artist tracks navigate directly. Matches Spotify desktop.
  if (track.artists.length === 1) {
    const a = track.artists[0];
    items.push({
      label: "Go to artist",
      onSelect: () => cb.navArtist(legacyId(a.refs)),
    });
  } else if (track.artists.length > 1) {
    items.push({
      label: "Go to artist",
      trailing: "submenu",
      submenu: track.artists.map((a) => ({
        label: a.name,
        onSelect: () => cb.navArtist(legacyId(a.refs)),
      })),
    });
  }

  const albumId = legacyId(track.album?.refs);
  if (albumId) {
    items.push({
      label: "Go to album",
      onSelect: () => cb.navAlbum(albumId),
    });
  }

  // Before the separator, with the other things you can do WITH the track
  // rather than to it. Hidden when no provider is mounted, rather than
  // offered as an entry that would do nothing.
  if (creditsAvailable()) {
    items.push({
      label: "View credits",
      onSelect: () => (cb.viewCredits ? cb.viewCredits(track) : requestCredits(legacyTrack(track))),
    });
  }

  items.push({ kind: "separator" });

  const link = track.share?.url;
  if (link) items.push({
    label: "Copy link to song",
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

  if (saved === undefined) {
    void lib.fetchSaved("track", id);
  }

  return items;
}
