import { useEffect, useState } from "react";
import { useTrackArt } from "../lib/imageCache";

interface Props {
  // Raw Spotify image URL (e.g. artist.images[0].url). Routed through the
  // image proxy internally. Renders nothing until/unless a URL is provided.
  url: string | undefined;
}

// A faint, full-page artist photo pinned behind a detail page (ArtistPage,
// AlbumPage). Place it as the FIRST child of a `relative isolate` page root:
// `sticky top-0` + `h-screen` + `-mb-[100vh]` pin it to the viewport and
// collapse its layout footprint, so it stays put behind the (later-painted)
// content as the page scrolls, while the near-opaque overlay keeps the UI
// contrast intact.
export function HeroBackdrop({ url }: Props) {
  const src = useTrackArt(url);
  // The URL often isn't known until the page's data fetch resolves — i.e.
  // after the page-transition slide has finished. Without a transition the
  // backdrop hard-pops in late; fade it in on load instead so its arrival is
  // smooth whenever it lands (instant on a warm cache, a quick fade on cold).
  const [loaded, setLoaded] = useState(false);
  useEffect(() => {
    setLoaded(false);
  }, [src]);

  if (!src) return null;
  return (
    <div
      className="sticky top-0 -z-10 -mb-[100vh] h-screen overflow-hidden pointer-events-none"
      // Promote to its own compositor layer so scrolling just translates the
      // content over a static GPU layer instead of re-blending/repainting this
      // full-viewport translucent backdrop every frame (WebKitGTK jank).
      style={{ willChange: "transform", transform: "translateZ(0)", contain: "paint" }}
    >
      <img
        src={src}
        alt=""
        onLoad={() => setLoaded(true)}
        className="w-full h-full object-cover transition-opacity duration-150 ease-out motion-reduce:transition-none"
        style={{ objectPosition: "center 20%", opacity: loaded ? 1 : 0 }}
      />
      {/* Almost fully opaque — tune this alpha to taste: higher = darker
          (less hero, more contrast), lower = more hero. */}
      <div className="absolute inset-0 bg-background/90" />
    </div>
  );
}
