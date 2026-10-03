import { describe, expect, it } from "vitest";
import { AlbumType, EntityKind } from "@aria-fm/sdk";
import type { Album, Artist, Playlist, Track } from "../types/spotify";
import {
  legacyAlbum,
  legacyArtist,
  legacyId,
  legacyPlaylist,
  legacyTrack,
  legacyUri,
  sdkAlbum,
  sdkArtist,
  sdkPlaylist,
  sdkTrack,
} from "./legacy";

const img = { url: "https://i.example/a.jpg", width: 640, height: 640 };
const artist: Artist = { id: "ar1", name: "Artist", uri: "spotify:artist:ar1", images: [img], genres: ["house"] };
const album: Album = {
  id: "al1",
  name: "Album",
  uri: "spotify:album:al1",
  images: [img],
  artists: [artist],
  release_date: "1981",
  release_date_precision: "year",
  album_type: "single",
  total_tracks: 2,
  label: "Label",
};
const track: Track = {
  id: "t1",
  name: "Track",
  uri: "spotify:track:t1",
  duration_ms: 1000,
  explicit: true,
  artists: [artist],
  album,
  track_number: 3,
};
const playlist: Playlist = {
  id: "p1",
  name: "Mix",
  uri: "spotify:playlist:p1",
  description: "d",
  images: [img],
  owner: { id: "me", display_name: "Me", uri: "spotify:user:me" },
  public: true,
  tracks: { items: [], limit: 0, offset: 0, total: 42 },
};

// The bridge between legacy shapes and the SDK's, while M2 moves the
// frontend over (aria.fm-lf48.3).
describe("legacy → SDK", () => {
  it("maps a track, with refs carrying the URI as the id", () => {
    const t = sdkTrack(track);
    expect(t.refs[0]).toMatchObject({ provider: "spotify", kind: EntityKind.TRACK, id: "spotify:track:t1" });
    expect(t.title).toBe("Track");
    expect(t.durationMs).toBe(1000);
    expect(t.explicit).toBe(true);
    expect(t.trackNumber).toBe(3);
    expect(t.artists[0].refs[0].id).toBe("spotify:artist:ar1");
    expect(t.album?.refs[0].id).toBe("spotify:album:al1");
    expect(t.share?.url).toBe("https://open.spotify.com/track/t1");
  });

  // TrackRow is memoized on its track's identity: the same legacy object
  // must convert to the same SDK object, render after render.
  it("returns the same object for the same input", () => {
    expect(sdkTrack(track)).toBe(sdkTrack(track));
    expect(sdkAlbum(album)).toBe(sdkAlbum(album));
    expect(sdkArtist(artist)).toBe(sdkArtist(artist));
    expect(sdkTrack({ ...track })).not.toBe(sdkTrack(track));
  });

  it("keeps a year-only release date year-only (aria.fm-px0i)", () => {
    const a = sdkAlbum(album);
    expect(a.releaseDate).toMatchObject({ year: 1981, month: 0, day: 0 });
    expect(a.albumType).toBe(AlbumType.SINGLE);
    expect(a.recordLabel).toBe("Label");
  });

  // Ownership is the listener's: the same playlist reads as owned for its
  // owner and not for anyone else, and the cache can't mix the two up.
  it("decides ownedByListener per listener", () => {
    expect(sdkPlaylist(playlist, "me").ownedByListener).toBe(true);
    expect(sdkPlaylist(playlist, "someone").ownedByListener).toBe(false);
    expect(sdkPlaylist(playlist, undefined).ownedByListener).toBe(false);
    expect(sdkPlaylist(playlist, "me")).toBe(sdkPlaylist(playlist, "me"));
    expect(sdkPlaylist(playlist, "me").totalItems).toBe(42);
  });
});

describe("SDK → legacy ids and objects", () => {
  it("gives back the URI and the bare id", () => {
    const refs = sdkTrack(track).refs;
    expect(legacyUri(refs)).toBe("spotify:track:t1");
    expect(legacyId(refs)).toBe("t1");
    expect(legacyId(undefined)).toBe("");
    expect(legacyUri([])).toBe("");
  });

  it("round-trips the fields the hint cache and credits use", () => {
    const a = legacyAlbum(sdkAlbum(album));
    expect(a).toMatchObject({
      id: "al1",
      name: "Album",
      uri: "spotify:album:al1",
      release_date: "1981",
      release_date_precision: "year",
      album_type: "single",
      total_tracks: 2,
      label: "Label",
    });
    expect(a.artists?.[0]).toMatchObject({ id: "ar1", name: "Artist", uri: "spotify:artist:ar1" });
    expect(legacyArtist(sdkArtist(artist))).toMatchObject({ id: "ar1", name: "Artist", genres: ["house"] });
    expect(legacyPlaylist(sdkPlaylist(playlist, "me"))).toMatchObject({ id: "p1", name: "Mix", tracks: { total: 42 } });
    expect(legacyTrack(sdkTrack(track))).toMatchObject({
      id: "t1",
      name: "Track",
      uri: "spotify:track:t1",
      duration_ms: 1000,
      track_number: 3,
      album: { id: "al1", name: "Album" },
    });
  });
});
