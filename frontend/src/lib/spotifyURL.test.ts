import { describe, expect, it } from "vitest";
import { albumURL, artistURL, playlistURL, trackURL } from "./spotifyURL";

// These build the links the share menu puts on the clipboard. A wrong path
// segment produces a URL that loads someone else's entity type.
describe("share URL builders", () => {
  it("puts each id under its own entity path", () => {
    expect(trackURL("abc")).toBe("https://open.spotify.com/track/abc");
    expect(albumURL("abc")).toBe("https://open.spotify.com/album/abc");
    expect(artistURL("abc")).toBe("https://open.spotify.com/artist/abc");
    expect(playlistURL("abc")).toBe("https://open.spotify.com/playlist/abc");
  });

  it("always targets open.spotify.com over https", () => {
    for (const url of [trackURL("x"), albumURL("x"), artistURL("x"), playlistURL("x")]) {
      expect(new URL(url).protocol).toBe("https:");
      expect(new URL(url).host).toBe("open.spotify.com");
    }
  });
});
