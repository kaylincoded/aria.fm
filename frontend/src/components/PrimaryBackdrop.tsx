import { useEffect, useState } from "react";
import { useBackdropURL } from "../lib/backdropSource";

// The user's own image behind Library and Search (aria.fm-vq11).
//
// NOT HeroBackdropLayer. That one is gated on the detail stack, carries a
// registry keyed by route, and screens an album-derived palette over the
// photo — none of which applies here: there are exactly two routes, they
// share one persisted base, and there is no album. Its gating also encodes
// fixes for real cross-fade flashes (aria.fm-2ew3) that this has no way to
// hit. Reuse the geometry and the scrim, not the machinery.
//
// Presence is the image loading or not. There is no "is a backdrop set"
// state anywhere, because the file on disk is the only truth and a second
// copy of it can disagree (aria.fm-6bn0). A 404 fires onError and this
// renders nothing.

/**
 * Exactly HeroBackdropLayer's scrim, which is the point.
 *
 * Kaylin, three times: it should be the full app background, the way the
 * artist and album heroes are. Two earlier attempts were neither. The first
 * used inset-0, which on a scrolling list is the whole scroll height, so a
 * photograph stretched behind every row and no scrim setting rescued it.
 * The second over-corrected to a band tied to the sticky header, which ended
 * at 190px and read as a letterbox.
 *
 * The hero is neither: a 100vh top-anchored layer the page scrolls over,
 * strong at the top and fully the page ground by the bottom of the first
 * screen. The list stays legible because the scrim has a whole viewport to
 * get there, not 150 pixels.
 */
//
// The alphas are heavier than HeroBackdropLayer's 30/70, and deliberately.
// Those pages can afford a gentle mid-section because their track lists sit
// on a FrostPanel (bg-card/40) that carries legibility for them. Library
// cannot take one: its list is 800 virtualized rows whose panel would be the
// height of the whole page, tinting every screen past the hero — including
// for people who never set a backdrop. So here the scrim does the job the
// panel does there. Same geometry, same two-family stops, more weight.
const SCRIM_CLASS =
  "bg-gradient-to-b from-scrim-artwork/35 via-scrim-artwork/82 via-50% to-background";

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
      data-primary-backdrop
      className="pointer-events-none absolute inset-0 overflow-hidden"
      // Fades with the base it belongs to. The detail stack has its own hero.
      style={{ opacity: hidden ? 0 : 1, transition: "opacity 200ms ease-out" }}
    >
      {/* Anchored to the top at a fixed 100vh, for HeroBackdropLayer's reason:
          the object-cover crop then depends on the viewport and not on the
          content stage, which shrinks by the now-playing bar's 96px when
          playback starts. Without the anchor the backdrop re-crops on that
          change. It also keeps the image off the rest of a long list. */}
      <div className="absolute top-0 left-0 right-0" style={{ height: "100vh" }}>
        <img
          src={src}
          alt=""
          onLoad={() => setLoaded(true)}
          onError={() => setFailed(true)}
          className="h-full w-full object-cover"
          // Fade in rather than snapping: the first paint of the library
          // should not flash an image in after the rows have settled.
          style={{
            opacity: loaded ? 1 : 0,
            transition: "opacity 320ms ease-out",
          }}
        />
        {/* The two-family rule aria.fm-3qjt landed. The legibility stops are
            --color-scrim-artwork — black, fixed, not the theme's ground —
            because this sits over a photograph whose colours aria.fm does not
            control, and a ground that is not black washes instead of
            darkening. The final stop IS --color-background: it is not doing
            legibility work, it is dissolving the image into the page, and it
            has to land on whatever colour the page actually is. */}
        <div className={`absolute inset-0 ${SCRIM_CLASS}`} />
      </div>
    </div>
  );
}
