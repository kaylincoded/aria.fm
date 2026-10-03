import { create, toJson } from "@bufbuild/protobuf";
import { SearchResponseSchema } from "@aria-fm/sdk";
import { sdkAlbum, sdkArtist, sdkPlaylist, sdkTrack } from "../../src/lib/legacy";
import type { ApiHandlers } from "./backend";
import { signedInDefaults } from "./backend";

// A synthetic catalogue: enough entities, with enough shape, to reach every
// content surface the app can render. Nothing here is real — the point is to
// drive the renderer down each code path without a Spotify account, so a
// sweep produces the same rows on any machine and in CI.
//
// The image URLs matter more than they look. Covers go through the
// same-origin /img proxy (lib/imageCache proxies them), but StationPage
// renders `station.image_url` raw — so the remote host below is the one sink
// that reaches CSP as a cross-origin img. That asymmetry is the thing the
// sweep is meant to observe, not paper over (aria.fm-lzfg, aria.fm-9mnj).

/** A real remote host shape, never actually fetched: the harness aborts it. */
export const REMOTE_IMAGE = "https://i.scdn.co/image/ab67616d0000b273deadbeef";

const image = { url: REMOTE_IMAGE, width: 640, height: 640 };

export const artist = {
  id: "artist1",
  name: "Sweep Artist",
  uri: "spotify:artist:artist1",
  images: [image],
  genres: ["test-pop"],
  popularity: 50,
  followers: { total: 1234 },
};

export const album = {
  id: "album1",
  name: "Sweep Album",
  uri: "spotify:album:album1",
  images: [image],
  artists: [artist],
  release_date: "2026-01-01",
  album_type: "album",
  total_tracks: 2,
  label: "Sweep Records",
};

function track(n: number) {
  return {
    id: `track${n}`,
    name: `Sweep Track ${n}`,
    uri: `spotify:track:track${n}`,
    duration_ms: 180_000 + n * 1000,
    explicit: false,
    artists: [artist],
    album,
    track_number: n,
  };
}

export const tracks = [track(1), track(2)];

// An album that is NOT in the library, so search results have something the
// library groups cannot also claim.
//
// The palette de-duplicates: an entity you already have appears under "In your
// library" and is dropped from the remote group below it. That means whether
// the "Albums" group exists at all depends on whether the library caches have
// finished loading — a race that passes on a warm machine and fails in CI,
// which is exactly how it was found (aria.fm-m79r's first real pipeline).
export const searchOnlyAlbum = {
  id: "album2",
  name: "Sweep Search Album",
  uri: "spotify:album:album2",
  images: [image],
  artists: [artist],
  release_date: "2026-02-02",
  album_type: "album",
  total_tracks: 1,
  label: "Sweep Records",
};

export const playlist = {
  id: "playlist1",
  name: "Sweep Playlist",
  uri: "spotify:playlist:playlist1",
  description: "A playlist that exists only here.",
  images: [image],
  owner: { id: "user1", display_name: "Sweep User", uri: "spotify:user:user1" },
  public: false,
  tracks: {
    items: tracks.map((t) => ({ added_at: "2026-01-01T00:00:00Z", track: t })),
    limit: 50,
    offset: 0,
    total: tracks.length,
  },
};

export const station = {
  seed: "spotify:track:track1",
  name: "Sweep Radio",
  // Raw, un-proxied, cross-origin: StationPage's img sink.
  image_url: REMOTE_IMAGE,
  tracks,
};

export const lyrics = {
  syncType: "LINE_SYNCED",
  lines: [
    { startTimeMs: "0", words: "A first sweep line", endTimeMs: "0", syllables: [] },
    { startTimeMs: "4000", words: "A second sweep line", endTimeMs: "0", syllables: [] },
  ],
};

export const playingTrack = {
  is_playing: true,
  progress_ms: 42_000,
  item: tracks[0],
};

/**
 * Every handler a full sweep needs. Built on signedInDefaults so a scenario
 * only has to override what it is specifically about.
 */
export const catalogHandlers: ApiHandlers = {
  ...signedInDefaults,

  GetCurrentUserID: "user1",
  GetAccountProfile: {
    id: "user1",
    display_name: "Sweep User",
    images: [image],
    product: "premium",
  },
  IsManagedInstall: false,
  GetLocalVolume: 70,
  ActiveRadioSeed: "",

  // Library tabs.
  // Whole-library reads return the entity list itself, not a saved-at
  // envelope — userContext assigns the result straight to its cache.
  GetSavedAlbumsAll: [album],
  GetFollowedArtistsAll: [artist],
  GetMyPlaylistsAll: [playlist],
  GetSavedTracksAll: tracks.map((t) => ({ added_at: "2026-01-01T00:00:00Z", track: t })),
  GetSavedTracks: {
    items: tracks.map((t) => ({ added_at: "2026-01-01T00:00:00Z", track: t })),
    limit: 50,
    offset: 0,
    total: tracks.length,
  },

  // Detail surfaces.
  // Keyed off the requested id: the palette can navigate to either album, and
  // a handler that returns the same one regardless would let a spec claim it
  // arrived somewhere it did not.
  GetAlbum: (args: unknown[]) => (args?.[0] === searchOnlyAlbum.id ? searchOnlyAlbum : album),
  GetAlbums: [album],
  GetAlbumTracksAll: tracks,
  GetArtist: artist,
  GetArtists: [artist],
  GetArtistAlbums: [album],
  GetArtistTopTracks: tracks,
  GetPlaylist: playlist,
  GetPlaylistTracksAll: playlist.tracks.items,
  GetStation: station,
  GetLyrics: lyrics,

  // Save-state probes: every entity reads as unsaved, so no surface depends
  // on a toggle the sweep did not set.
  CheckSavedAlbums: [false],
  CheckSavedTracks: [false, false],
  CheckFollowingArtists: [false],
  CheckSavedPlaylist: false,

  // Playback surfaces.
  CurrentPlaybackSnapshot: playingTrack,
  GetPlaybackState: playingTrack,
  GetCurrentTrack: tracks[0],
  GetQueue: { currently_playing: tracks[0], queue: [tracks[1]] },

  // Preferences.
  GetCacheStats: {
    enabled: true,
    used_bytes: 1024,
    file_count: 3,
    limit_bytes: 8 * 1024 * 1024 * 1024,
    path: "/tmp/aria-e2e/cache",
  },
  GetEQPresets: [{ name: "Flat", gains: new Array(10).fill(0) }],
  GetEQBands: new Array(10).fill(0),

  // The Providers SDK's SearchResponse, as protojson: exactly what the server
  // sends since aria.fm-lf48.3.2. Built from the fixture entities through the
  // same converters the app uses, so it can't drift from the schema. The
  // search-only album keeps the Albums group there whether or not the library
  // caches have warmed.
  Search: toJson(
    SearchResponseSchema,
    create(SearchResponseSchema, {
      items: [
        ...tracks.map((t) => ({ item: { case: "track" as const, value: sdkTrack(t) } })),
        { item: { case: "album" as const, value: sdkAlbum(searchOnlyAlbum) } },
        { item: { case: "artist" as const, value: sdkArtist(artist) } },
        { item: { case: "playlist" as const, value: sdkPlaylist(playlist, undefined) } },
      ],
    }),
  ),
};
