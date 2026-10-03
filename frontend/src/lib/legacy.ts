// TEMPORARY: the bridge between the legacy Spotify-shaped types
// (types/spotify.ts) and the Providers SDK's types, while M2 moves the
// frontend over one cluster at a time (aria.fm-lf48.3). Shared components
// take SDK types; pages not yet migrated convert their data here, and the
// machinery not yet migrated (the entity and hint caches, library state,
// URI-based play) gets legacy ids and URIs back from here. Each cluster
// removes its uses; the last one (lf48.3.5) deletes this file.
//
// This is the only frontend code that knows a Spotify ref's id is its URI
// ("spotify:<kind>:<id>").

import { create } from "@bufbuild/protobuf";
import {
  AlbumSchema,
  AlbumSummarySchema,
  AlbumType,
  ArtistCreditSchema,
  ArtistSchema,
  ArtworkSchema,
  EntityKind,
  PlaylistSchema,
  RefScope,
  TrackSchema,
  type Album as SdkAlbum,
  type AlbumSummary,
  type ArtistCredit,
  type Artist as SdkArtist,
  type Artwork,
  type EntityRef,
  type Playlist as SdkPlaylist,
  type Track as SdkTrack,
} from "@aria-fm/sdk";
import type { Album, Artist, Image, Playlist, Track } from "../types/spotify";
import { albumURL, artistURL, playlistURL, trackURL } from "./spotifyURL";

export const LEGACY_PROVIDER = "spotify";

// ---- SDK → legacy ids, for machinery that still takes them ---------------

// legacyUri is what URI-based calls (play, queue, radio, playlist add)
// take: a Spotify ref's id is its URI.
export function legacyUri(refs: readonly EntityRef[] | undefined): string {
  return refs?.[0]?.id ?? "";
}

// legacyId is the bare id the legacy endpoints, routes, the entity cache and
// library state take: the last part of the URI.
export function legacyId(refs: readonly EntityRef[] | undefined): string {
  const uri = legacyUri(refs);
  const i = uri.lastIndexOf(":");
  return i >= 0 ? uri.slice(i + 1) : uri;
}

// ---- legacy → SDK, for pages not yet migrated -----------------------------
//
// Cached per object: a row memoized on its track's identity (TrackRow) must
// get the same converted object for the same legacy object, render after
// render.

const converted = new WeakMap<object, unknown>();

function once<T extends object, R>(src: T, make: (s: T) => R): R {
  const hit = converted.get(src);
  if (hit !== undefined) return hit as R;
  const v = make(src);
  converted.set(src, v);
  return v;
}

function ref(kind: EntityKind, uri: string | undefined): EntityRef[] {
  return uri ? [{ $typeName: "aria.sdk.v1alpha1.EntityRef", provider: LEGACY_PROVIDER, kind, id: uri, scope: RefScope.CATALOG }] : [];
}

function artwork(images: Image[] | undefined): Artwork | undefined {
  if (!images?.length) return undefined;
  return create(ArtworkSchema, {
    images: images.map((i) => ({ url: i.url, width: Math.max(i.width || 0, 0), height: Math.max(i.height || 0, 0) })),
  });
}

function credits(artists: Artist[] | undefined): ArtistCredit[] {
  return (artists ?? []).map((a) => create(ArtistCreditSchema, { refs: ref(EntityKind.ARTIST, a.uri), name: a.name }));
}

function releaseDate(s: string | undefined, precision: string | undefined) {
  if (!s) return undefined;
  const parts = s.split("-").map((p) => Number.parseInt(p, 10));
  const n = ({ year: 1, month: 2, day: 3 } as Record<string, number>)[precision ?? ""] ?? parts.length;
  return {
    year: n >= 1 && parts[0] > 0 ? parts[0] : 0,
    month: n >= 2 && parts[1] > 0 ? parts[1] : 0,
    day: n >= 3 && parts[2] > 0 ? parts[2] : 0,
  };
}

const albumTypes: Record<string, AlbumType> = {
  album: AlbumType.ALBUM,
  single: AlbumType.SINGLE,
  compilation: AlbumType.COMPILATION,
};

export function sdkTrack(t: Track): SdkTrack {
  return once(t, (t) =>
    create(TrackSchema, {
      refs: ref(EntityKind.TRACK, t.uri),
      title: t.name,
      artists: credits(t.artists),
      album: create(AlbumSummarySchema, {
        refs: ref(EntityKind.ALBUM, t.album?.uri),
        title: t.album?.name ?? "",
        artwork: artwork(t.album?.images),
      }),
      durationMs: Math.max(t.duration_ms || 0, 0),
      explicit: t.explicit,
      trackNumber: Math.max(t.track_number || 0, 0),
      artwork: artwork(t.album?.images),
      share: t.id ? { url: trackURL(t.id) } : undefined,
    }),
  );
}

export function sdkAlbum(a: Album): SdkAlbum {
  return once(a, (a) =>
    create(AlbumSchema, {
      refs: ref(EntityKind.ALBUM, a.uri),
      title: a.name,
      artists: credits(a.artists),
      albumType: albumTypes[a.album_type ?? ""] ?? AlbumType.UNSPECIFIED,
      releaseDate: releaseDate(a.release_date, a.release_date_precision),
      totalTracks: Math.max(a.total_tracks || 0, 0),
      recordLabel: a.label ?? "",
      artwork: artwork(a.images),
      share: a.id ? { url: albumURL(a.id) } : undefined,
    }),
  );
}

export function sdkArtist(a: Artist): SdkArtist {
  return once(a, (a) =>
    create(ArtistSchema, {
      refs: ref(EntityKind.ARTIST, a.uri),
      name: a.name,
      genres: a.genres ?? [],
      artwork: artwork(a.images),
      share: a.id ? { url: artistURL(a.id) } : undefined,
    }),
  );
}

// listenerId decides ownedByListener, as the provider would.
export function sdkPlaylist(p: Playlist, listenerId: string | undefined): SdkPlaylist {
  const key = listenerId ?? "";
  const hit = converted.get(p) as { key: string; v: SdkPlaylist } | undefined;
  if (hit && hit.key === key) return hit.v;
  const v = create(PlaylistSchema, {
    refs: ref(EntityKind.PLAYLIST, p.uri),
    title: p.name,
    description: p.description ?? "",
    owner: { displayName: p.owner?.display_name || p.owner?.id || "" },
    totalItems: Math.max(p.tracks?.total || 0, 0),
    public: p.public,
    ownedByListener: !!listenerId && p.owner?.id === listenerId,
    artwork: artwork(p.images),
    share: p.id ? { url: playlistURL(p.id) } : undefined,
  });
  converted.set(p, { key, v });
  return v;
}

// ---- SDK → legacy objects, for the hint cache -----------------------------
//
// The hint cache feeds the album, artist and playlist pages, which are still
// legacy until lf48.3.4. Partial projections are all it ever held.

function images(art: Artwork | undefined): Image[] | undefined {
  const imgs = art?.images ?? [];
  return imgs.length ? imgs.map((i) => ({ url: i.url, width: i.width, height: i.height })) : undefined;
}

function dateString(d: { year: number; month: number; day: number } | undefined) {
  if (!d || !d.year) return { release_date: undefined, release_date_precision: undefined };
  const pad = (n: number) => String(n).padStart(2, "0");
  if (d.day) return { release_date: `${d.year}-${pad(d.month)}-${pad(d.day)}`, release_date_precision: "day" };
  if (d.month) return { release_date: `${d.year}-${pad(d.month)}`, release_date_precision: "month" };
  return { release_date: String(d.year), release_date_precision: "year" };
}

export function legacyArtist(a: SdkArtist | ArtistCredit): Artist {
  const full = "genres" in a ? a : undefined;
  return {
    id: legacyId(a.refs),
    name: a.name,
    uri: legacyUri(a.refs),
    images: images(full?.artwork),
    genres: full?.genres,
  };
}

export function legacyAlbum(a: SdkAlbum | AlbumSummary): Album {
  const full = "albumType" in a ? a : undefined;
  const type = full ? Object.entries(albumTypes).find(([, v]) => v === full.albumType)?.[0] : undefined;
  return {
    id: legacyId(a.refs),
    name: a.title,
    uri: legacyUri(a.refs),
    images: images(a.artwork),
    artists: full?.artists.map(legacyArtist),
    ...dateString(full?.releaseDate),
    album_type: type,
    total_tracks: full?.totalTracks || undefined,
    label: full?.recordLabel || undefined,
  };
}

export function legacyPlaylist(p: SdkPlaylist): Playlist {
  return {
    id: legacyId(p.refs),
    name: p.title,
    uri: legacyUri(p.refs),
    description: p.description,
    images: images(p.artwork),
    owner: { id: "", display_name: p.owner?.displayName, uri: "" },
    public: p.public,
    tracks: { items: [], limit: 0, offset: 0, total: p.totalItems },
  };
}

// legacyTrack feeds the credits modal, which stays legacy until the metadata
// phase (M7).
export function legacyTrack(t: SdkTrack): Track {
  return {
    id: legacyId(t.refs),
    name: t.title,
    uri: legacyUri(t.refs),
    duration_ms: t.durationMs,
    explicit: t.explicit,
    artists: t.artists.map(legacyArtist),
    album: t.album ? legacyAlbum(t.album) : { id: "", name: "", uri: "" },
    track_number: t.trackNumber,
  };
}
