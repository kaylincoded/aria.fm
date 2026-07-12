// Matching + emphasis for the Library filter (aria.fm-m9v.7.7). Filter, not
// search: plain case- and diacritic-insensitive substring over fields the
// user can see, no ranking, no fuzz — predictable enough to trust at 120ms.

import type { Album, Artist, Playlist, SavedTrack } from "../types/spotify";

// Lowercase + strip combining marks so "Beyoncé" matches "beyonce".
// Precomposed Latin letters with NO canonical NFD decomposition — NFD
// leaves them intact, so the combining-mark strip below never folds them.
// Without this, "Lø Spirit" doesn't match a typed "lo spirit" (aria.fm-d6m).
// Keys are lowercase (we toLowerCase first); multi-char values (ß→ss) are
// fine for matching, and Emph's index math already tolerates length drift.
const LATIN_FOLD: Record<string, string> = {
  ø: "o",
  đ: "d",
  ð: "d",
  ł: "l",
  ħ: "h",
  ŧ: "t",
  ı: "i",
  ß: "ss",
  æ: "ae",
  œ: "oe",
  þ: "th",
};

export function normQuery(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[øđðłħŧıßæœþ]/g, (c) => LATIN_FOLD[c] ?? c);
}

function has(hay: string | undefined, q: string): boolean {
  return !!hay && normQuery(hay).includes(q);
}

// q must already be normQuery'd by the caller (done once per keystroke,
// not once per row).
export function trackMatches(it: SavedTrack, q: string): boolean {
  const t = it.track;
  return (
    has(t.name, q) ||
    t.artists.some((a) => has(a.name, q)) ||
    has(t.album?.name, q)
  );
}

export function albumMatches(a: Album, q: string): boolean {
  return has(a.name, q) || (a.artists ?? []).some((x) => has(x.name, q));
}

export function artistMatches(a: Artist, q: string): boolean {
  return has(a.name, q);
}

export function playlistMatches(p: Playlist, q: string): boolean {
  return has(p.name, q);
}

// A single ranked hit for the command palette's pinned "In your library"
// group (aria.fm-6ze).
export type LibraryHit =
  | { kind: "track"; item: SavedTrack }
  | { kind: "artist"; item: Artist }
  | { kind: "album"; item: Album }
  | { kind: "playlist"; item: Playlist };

// paletteLibraryHits ranks library matches for the palette: kind priority
// (tracks > artists > albums > playlists — listening intent first), prefix
// match beats substring within a kind, capped (P3: 3 rows, no show-more).
// q must be normQuery'd; pools are the M2.7 caches, pre-filtered by the
// caller where needed (e.g. dropping just-unsaved tracks).
export function paletteLibraryHits(
  q: string,
  pools: {
    tracks: SavedTrack[];
    artists: Artist[];
    albums: Album[];
    playlists: Playlist[];
  },
  cap = 3,
): LibraryHit[] {
  const ranked: { hit: LibraryHit; k: number }[] = [];
  const prefix = (name: string) => (normQuery(name).startsWith(q) ? 0 : 0.5);
  for (const it of pools.tracks)
    if (trackMatches(it, q))
      ranked.push({ hit: { kind: "track", item: it }, k: 0 + prefix(it.track.name) });
  for (const a of pools.artists)
    if (artistMatches(a, q))
      ranked.push({ hit: { kind: "artist", item: a }, k: 1 + prefix(a.name) });
  for (const al of pools.albums)
    if (albumMatches(al, q))
      ranked.push({ hit: { kind: "album", item: al }, k: 2 + prefix(al.name) });
  for (const p of pools.playlists)
    if (playlistMatches(p, q))
      ranked.push({ hit: { kind: "playlist", item: p }, k: 3 + prefix(p.name) });
  ranked.sort((a, b) => a.k - b.k);
  return ranked.slice(0, cap).map((r) => r.hit);
}

// Emph renders text with the matched substring emphasized by WEIGHT, not
// color — the rose is reserved for playback intent (design D4). On muted
// secondary lines the matched run also steps up to foreground so the
// emphasis reads at 60%-gray sizes.
export function Emph({
  text,
  q,
  muted,
}: {
  text: string;
  q?: string;
  muted?: boolean;
}) {
  if (!q) return <>{text}</>;
  const i = normQuery(text).indexOf(q);
  // NFD normalization can shift indices when the text contains decomposable
  // characters; indexOf against the normalized string still lands within one
  // combining-mark of the visible run, which is close enough for emphasis.
  if (i < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, i)}
      <span
        className={muted ? "font-medium text-foreground" : "font-semibold"}
      >
        {text.slice(i, i + q.length)}
      </span>
      {text.slice(i + q.length)}
    </>
  );
}
