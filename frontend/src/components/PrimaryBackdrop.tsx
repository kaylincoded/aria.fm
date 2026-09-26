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

/**
 * The frosted bar's missing right edge, drawn outside <main>.
 *
 * Kaylin, twice: the blurred part has a hard cutoff where the scrollbar is.
 * Measured off the Electron window at the bar's row, the frost read
 * srgb(12,19,24) out to x=808 and then srgb(40,62,79) — brighter,
 * un-frosted photograph — for the last ten pixels. The image itself was
 * already right there, passing under the scrollbar as asked; only the bar's
 * own surface stopped short.
 *
 * It stops short because <main> is the scroll container. Its reserved
 * scrollbar gutter lies outside its content box and a scroller clips its own
 * overflow, so nothing inside main can paint there. A negative margin was
 * tried and could never have worked — it extended the bar's RECTANGLE, so
 * getBoundingClientRect reported the full window width while the paint
 * stopped exactly where it had before. A box is not a pixel.
 *
 * So the strip is a sibling of main, in the same full-width stage the
 * backdrop uses, carrying the bar's surface across the gutter.
 *
 * It TRACKS the bar rather than assuming where it is. Pinning it to the top
 * of the stage was the second bug: the bar is sticky inside main, so it only
 * reaches the top once the hero has scrolled away. Scrolled up, the strip sat
 * over the hero — a dark tab in the corner — while the bar's real row stayed
 * uncovered, so the original cutoff was still there and there was now a
 * second artefact above it.
 */
export function PrimaryHeaderGutter({
  hidden,
  route,
}: {
  hidden?: boolean;
  route?: string;
}) {
  const box = useStickyBarBox(route);
  if (!box) return null;
  return (
    <div
      aria-hidden
      data-primary-header-gutter
      className="pointer-events-none absolute bg-background/70 backdrop-blur-md"
      style={{
        // Butt-jointed to the bar's OWN right edge rather than given a width
        // of its own. --scrollbar-gutter is offsetWidth - clientWidth, both
        // integers, but the bar's edge lands on a fractional pixel at some
        // window widths — so a rounded 10px strip anchored to right:0 left a
        // hairline of untouched photo between the two. Taking the edge from
        // getBoundingClientRect keeps the fraction and they meet exactly.
        //
        // Overlapping by a pixel instead would be worse: two backdrop-blur
        // layers both tinting at 70% would darken the overlap into a line as
        // visible as the gap.
        //
        // left === the stage width means no gutter (overlay scrollbars) and
        // the strip has no area, which is correct.
        left: `${box.left}px`,
        right: 0,
        // From the very top of the stage to the bar's bottom edge, not the
        // bar alone. The hero carries the same frost and sits directly above
        // the bar, so the surface to continue across the gutter is the whole
        // header block — and once the hero has scrolled away this is exactly
        // the bar again, with no second case to get wrong.
        top: 0,
        height: `${box.top + box.height}px`,
        opacity: hidden ? 0 : 1,
        transition: "opacity 200ms ease-out",
      }}
    />
  );
}

/**
 * The pinned bar's box in stage coordinates, followed as the page scrolls.
 *
 * Null on a route with no pinned bar, which is how Search stays untouched.
 */
function useStickyBarBox(
  route?: string,
): { top: number; height: number; left: number } | null {
  const [box, setBox] = useState<{
    top: number;
    height: number;
    left: number;
  } | null>(null);
  useEffect(() => {
    const bar = document.querySelector<HTMLElement>("[data-primary-header]");
    const stage =
      document.querySelector<HTMLElement>("[data-primary-backdrop]")
        ?.parentElement ?? null;
    const scroller = document.querySelector<HTMLElement>("main");
    if (!bar || !stage) {
      setBox(null);
      return;
    }
    let raf = 0;
    const measure = () => {
      const b = bar.getBoundingClientRect();
      const s = stage.getBoundingClientRect();
      const next = {
        top: Math.round(b.top - s.top),
        height: Math.round(b.height),
        // NOT rounded: the fraction here is the whole point (see the style
        // comment). Rounding it back is what produced the hairline.
        left: b.right - s.left,
      };
      // Same box, same object: a sticky bar reports an unchanged rect for
      // most of a scroll, and re-setting state on every frame of one would
      // re-render the whole shell for nothing.
      setBox((prev) =>
        prev &&
        prev.top === next.top &&
        prev.height === next.height &&
        prev.left === next.left
          ? prev
          : next,
      );
    };
    const onScroll = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(measure);
    };
    measure();
    scroller?.addEventListener("scroll", onScroll, { passive: true });
    const ro = new ResizeObserver(measure);
    ro.observe(bar);
    ro.observe(stage);
    return () => {
      scroller?.removeEventListener("scroll", onScroll);
      ro.disconnect();
      cancelAnimationFrame(raf);
    };
    // route: Library and Search swap which element carries the bar, and
    // Search has none at all.
  }, [route]);
  return box;
}
