import { describe, expect, it } from "vitest";
import { plural } from "./plural";

// aria.fm-o27b. Every album with one track said "1 tracks" — which is every
// single, so it was on screen constantly and went unnoticed for as long as it
// did because development data always has more than one of everything.

describe("plural", () => {
  it("agrees in number at the boundary", () => {
    expect(plural(1, "track")).toBe("1 track");
    expect(plural(2, "track")).toBe("2 tracks");
  });

  it("treats zero as plural, which is what English does", () => {
    expect(plural(0, "track")).toBe("0 tracks");
  });

  it("groups large counts", () => {
    // A library is four figures. "1234 tracks" reads like an id.
    expect(plural(1234, "track")).toBe("1,234 tracks");
  });

  it("covers the nouns the app actually counts", () => {
    expect(plural(1, "album")).toBe("1 album");
    expect(plural(1, "artist")).toBe("1 artist");
    expect(plural(1, "playlist")).toBe("1 playlist");
    expect(plural(3, "playlist")).toBe("3 playlists");
  });

  it("takes an explicit plural for anything irregular", () => {
    expect(plural(1, "entry", "entries")).toBe("1 entry");
    expect(plural(2, "entry", "entries")).toBe("2 entries");
  });

  it("renders a broken count rather than throwing mid-render", () => {
    expect(plural(NaN, "track")).toBe("NaN tracks");
  });
});
