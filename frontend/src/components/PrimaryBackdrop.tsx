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
      className="pointer-events-none absolute inset-0 overflow-hidden"
      // Fades with the base it belongs to. The detail stack has its own hero.
      style={{ opacity: hidden ? 0 : 1, transition: "opacity 200ms ease-out" }}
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
      <div className="absolute inset-0 bg-gradient-to-b from-scrim-artwork/35 via-scrim-artwork/75 via-55% to-background" />
    </div>
  );
}
