import { describe, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { PlaylistSchema } from "@aria-fm/sdk";

vi.mock("../librarySet", () => ({
  isSaved: () => false,
  setSaved: () => {},
  invalidate: () => {},
  fetchSaved: async () => {},
}));

import { buildPlaylistMenu } from "./playlist";

const labels = (owned: boolean) =>
  buildPlaylistMenu(
    create(PlaylistSchema, {
      refs: [{ provider: "spotify", id: "spotify:playlist:p1" }],
      title: "Mix",
      ownedByListener: owned,
      share: { url: "https://share.example/p1" },
    }),
    { toast: () => {}, onEdit: () => {}, onDelete: () => {} },
  ).flatMap((i) => ("label" in i && i.label ? [i.label] : []));

// Ownership comes from the provider (ownedByListener, aria.fm-lf48.3.2), not
// from comparing user ids in the frontend.
describe("buildPlaylistMenu", () => {
  it("offers edit and delete, and no save, on the listener's own playlist", () => {
    const l = labels(true);
    expect(l).toContain("Edit details");
    expect(l).toContain("Delete playlist");
    expect(l).not.toContain("Save to your library");
  });

  it("offers save, and no owner operations, on anyone else's", () => {
    const l = labels(false);
    expect(l).toContain("Save to your library");
    expect(l).not.toContain("Edit details");
    expect(l).not.toContain("Delete playlist");
  });

  it("copies the link the provider supplied", () => {
    expect(labels(false)).toContain("Copy link to playlist");
  });
});
