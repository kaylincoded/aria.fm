import { describe, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import { ArtworkSchema, SearchResponseSchema, TrackSchema } from "@aria-fm/sdk";
import { artistNames, artUrl, refKey, releaseYearOf } from "./entity";
import { groupResults } from "./searchResults";

describe("artUrl", () => {
  it("picks by size when every image has one", () => {
    const art = create(ArtworkSchema, {
      images: [
        { url: "mid", width: 300, height: 300 },
        { url: "big", width: 640, height: 640 },
        { url: "small", width: 64, height: 64 },
      ],
    });
    expect(artUrl(art, "small")).toBe("small");
    expect(artUrl(art, "large")).toBe("big");
  });

  it("falls back to the provider's order, largest first", () => {
    const art = create(ArtworkSchema, { images: [{ url: "first" }, { url: "last" }] });
    expect(artUrl(art, "large")).toBe("first");
    expect(artUrl(art, "small")).toBe("last");
    expect(artUrl(undefined, "large")).toBeUndefined();
  });
});

describe("entity readers", () => {
  it("keys by provider and id, and joins artist names", () => {
    const t = create(TrackSchema, {
      refs: [{ provider: "p", id: "x" }],
      artists: [{ name: "A" }, { name: "B" }],
    });
    expect(refKey(t.refs)).toBe("p\u0000x");
    expect(refKey([])).toBe("");
    expect(artistNames(t.artists)).toBe("A, B");
  });

  it("reads a year only when the provider knows it", () => {
    expect(releaseYearOf({ $typeName: "aria.sdk.v1alpha1.Date", year: 1981, month: 0, day: 0 })).toBe(1981);
    expect(releaseYearOf({ $typeName: "aria.sdk.v1alpha1.Date", year: 0, month: 0, day: 0 })).toBeUndefined();
    expect(releaseYearOf(undefined)).toBeUndefined();
  });
});

describe("groupResults", () => {
  it("groups by kind, keeping the provider's order within each", () => {
    const r = create(SearchResponseSchema, {
      items: [
        { item: { case: "track", value: { title: "t1" } } },
        { item: { case: "album", value: { title: "a1" } } },
        { item: { case: "track", value: { title: "t2" } } },
        { item: { case: "playlist", value: { title: "p1" } } },
        { item: { case: "artist", value: { name: "ar1" } } },
        { item: { case: "station", value: {} } },
      ],
    });
    const g = groupResults(r);
    expect(g.tracks.map((t) => t.title)).toEqual(["t1", "t2"]);
    expect(g.albums.map((a) => a.title)).toEqual(["a1"]);
    expect(g.artists.map((a) => a.name)).toEqual(["ar1"]);
    expect(g.playlists.map((p) => p.title)).toEqual(["p1"]);
  });
});
