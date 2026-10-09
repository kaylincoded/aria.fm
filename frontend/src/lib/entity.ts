// Small readers over the Providers SDK's entity types (aria.fm-lf48.3.2).
// Nothing here knows which provider an entity came from: refs are opaque,
// and artwork is whatever images the provider supplied.

import type { ArtistCredit, Artwork, Date as SdkDate, EntityRef } from "@aria-fm/sdk";

// The entity's own ref: the first one. An entity can carry refs from more
// than one provider once identity matching lands; the first is the one it
// was issued with.
export function primaryRef(refs: readonly EntityRef[] | undefined): EntityRef | undefined {
  return refs?.[0];
}

// A stable key for React lists and caches: provider + id.
export function refKey(refs: readonly EntityRef[] | undefined): string {
  const r = primaryRef(refs);
  return r ? `${r.provider}\u0000${r.id}` : "";
}

// artUrl picks an image for a slot: "small" for row thumbnails, "large" for
// covers and heroes. Sizes are used when the provider gives them; otherwise
// the provider's order is taken as largest first.
export function artUrl(art: Artwork | undefined, size: "small" | "large"): string | undefined {
  const imgs = art?.images ?? [];
  if (imgs.length === 0) return undefined;
  const sized = imgs.filter((i) => i.width > 0);
  if (sized.length === imgs.length) {
    const sorted = [...sized].sort((a, b) => a.width - b.width);
    return (size === "small" ? sorted[0] : sorted[sorted.length - 1]).url || undefined;
  }
  return (size === "small" ? imgs[imgs.length - 1] : imgs[0]).url || undefined;
}

export function artistNames(credits: readonly ArtistCredit[] | undefined): string {
  return (credits ?? []).map((a) => a.name).join(", ");
}

// The year of a release date, or undefined when the provider doesn't know
// it. Year-only dates stay year-only (aria.fm-px0i).
export function releaseYearOf(d: SdkDate | undefined): number | undefined {
  return d && d.year > 0 ? d.year : undefined;
}
