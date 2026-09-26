import { useEffect, useState } from "react";
import { useBackdropURL } from "../lib/backdropSource";

// The user's own image behind Library and Search (aria.fm-vq11).
//
// NOT HeroBackdropLayer. That one is gated on the detail stack, carries a
// registry keyed by route, and screens an album-derived palette over the
// photo — none of which applies here: there are exactly two routes, they
// share one persisted base, and there is no album. Its gating also encodes
// fixes for real cross-fade flashes (aria.fm-2ew3) that this has no way to
// hit. Reuse the scrim, not the machinery.
//
// Presence is the image loading or not. There is no "is a backdrop set"
// state anywhere, because the file on disk is the only truth and a second
// copy of it can disagree (aria.fm-6bn0). A 404 fires onError and this
// renders nothing.

export function PrimaryBackdrop({ hidden }: { hidden?: boolean }) {
  const src = useBackdropURL();
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const height = usePrimaryHeaderHeight();

  // A new version is a new image: give it a fresh chance to load, or a
  // previously-missing backdrop stays missing after the first upload.
  useEffect(() => {
    setFailed(false);
    setLoaded(false);
  }, [src]);

  if (failed) return null;

  return (
    <div
      aria-hidden
      data-primary-backdrop
      className="pointer-events-none absolute inset-x-0 top-0 overflow-hidden"
      // A BANNER, not a wallpaper (aria.fm-vq11). Full-bleed behind a dense
      // list is mud: no scrim setting makes small text over photography work
      // — either the scrim kills the image or the image eats the text, and at
      // inset-0 it managed both. Confined to a band that is gone before the
      // rows start, the photo is a photo and the list is legible.
      // Fades with the base it belongs to. The detail stack has its own hero.
      style={{
        height: height ? `${height}px` : 0,
        opacity: hidden ? 0 : 1,
        transition: "opacity 200ms ease-out",
      }}
    >
      <img
        src={src}
        alt=""
        onLoad={() => setLoaded(true)}
        onError={() => setFailed(true)}
        className="h-full w-full object-cover"
        // Fade in rather than snapping: the first paint of the library should
        // not flash an image in after the rows have already settled.
        style={{ opacity: loaded ? 1 : 0, transition: "opacity 320ms ease-out" }}
      />
      {/* The same two-family rule aria.fm-3qjt landed. The legibility stops
          are --color-scrim-artwork — black, fixed, not the theme's ground —
          because this sits over a photograph whose colours aria.fm does not
          control, and a ground that is not black washes instead of darkening.
          The final stop IS --color-background: it is not doing legibility
          work, it is dissolving the image into the page, and it has to land
          on whatever colour the page actually is. */}
      {/* Lands fully on the page ground before the band ends, so there is no
          edge — the image dissolves rather than stopping. */}
      <div className="absolute inset-0 bg-gradient-to-b from-scrim-artwork/30 via-scrim-artwork/65 via-55% to-background" />
    </div>
  );
}

/**
 * The height of the primary page's sticky header, tracked as it changes.
 *
 * The band is exactly that region and not a pixel more, which is the whole
 * fix. Measured: the header is 150px and the first track row starts at 194,
 * so a 300px band — let alone the 520 tried first — sat behind two to five
 * rows of body text. No scrim setting rescues that; either the scrim kills
 * the photo or the photo eats the text, and a full-bleed one managed both.
 *
 * Measured rather than hardcoded because the header is content-sized: it
 * grows when the tab row wraps at narrow widths, and a fixed 150 would put
 * the seam back over the rows exactly where the window is smallest.
 */
function usePrimaryHeaderHeight(): number {
  const [h, setH] = useState(0);
  useEffect(() => {
    const header = document.querySelector<HTMLElement>("[data-primary-header]");
    if (!header) return;
    const measure = () => setH(header.getBoundingClientRect().height);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(header);
    return () => ro.disconnect();
  });
  return h;
}
