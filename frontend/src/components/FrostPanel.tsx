import { useLayoutEffect, useRef, useState } from "react";
import { frostArt } from "../lib/imageCache";
import { useImgRetry } from "./FadeImg";

// Translucent panel for track lists sitting over the hero backdrop
// (aria.fm-6al): a soft fill, a hairline, and a frosted copy of the hero
// showing through the rows.
//
// The frost is the image proxy's pre-blurred rendition of the hero
// (aria.fm-zdr6) — a plain <img>, no CSS filter, no backdrop-filter. It's
// absolutely positioned INSIDE the panel, so the panel's overflow clips it
// (the earlier position:fixed copy was never clipped and painted a blurred
// full-window layer on every frame, aria.fm-wmj1). To read as a window
// onto the hero rather than a picture stuck to the panel, it's sized and
// placed to coincide with the hero layer behind the page — the card's box,
// 100vh tall from its top — and re-anchored on every scroll of the page
// with a transform, which the compositor moves without layout or paint.
// The panel's fill stays translucent, so the real hero shows through as
// well; the frost is the faint soft echo laid over that.
const FROST_OPACITY = 0.12;

interface Props {
  // Hero image URL — the same images[0] the page registers with
  // useRegisterHeroBackdrop, so the frost always matches the backdrop.
  heroUrl?: string;
  className?: string;
  children: React.ReactNode;
}

export function FrostPanel({ heroUrl, className = "", children }: Props) {
  const src = frostArt(heroUrl);
  const { src: attemptSrc, onError } = useImgRetry(src);
  const panelRef = useRef<HTMLDivElement>(null);
  const imgRef = useRef<HTMLImageElement>(null);
  const [loaded, setLoaded] = useState(false);

  useLayoutEffect(() => {
    const panel = panelRef.current;
    const img = imgRef.current;
    if (!panel || !img || !src) return;
    const scroller = panel.closest<HTMLElement>("[data-page-scroll]");
    if (!scroller) return;
    // Where the panel's padding box sits in the scroller's content space,
    // from layout offsets rather than rects: the sections' entry animation
    // translates the panel for 300ms, and a rect read mid-rise would pin
    // the frost 6px off for good.
    const place = () => {
      let top = panel.clientTop;
      let left = panel.clientLeft;
      for (
        let el: HTMLElement | null = panel;
        el && el !== scroller;
        el = el.offsetParent as HTMLElement | null
      ) {
        top += el.offsetTop;
        left += el.offsetLeft;
      }
      img.style.width = `${scroller.getBoundingClientRect().width}px`;
      // The hero layer's top-left is the scroller's top-left; in content
      // space that's (0, scrollTop).
      img.style.transform = `translate3d(${-left}px, ${scroller.scrollTop - top}px, 0)`;
    };
    place();
    scroller.addEventListener("scroll", place, { passive: true });
    const ro = new ResizeObserver(place);
    ro.observe(scroller);
    ro.observe(panel);
    return () => {
      scroller.removeEventListener("scroll", place);
      ro.disconnect();
    };
  }, [src]);

  return (
    <div
      ref={panelRef}
      className={`relative overflow-hidden rounded-lg border border-border/50 bg-card/40 ${className}`}
    >
      {src && (
        <img
          ref={imgRef}
          src={attemptSrc}
          alt=""
          aria-hidden
          onLoad={() => setLoaded(true)}
          onError={onError}
          // max-w-none: preflight caps <img> at 100% of its containing block,
          // which here is the panel — the frost must be the stage's width.
          className="absolute left-0 top-0 max-w-none object-cover pointer-events-none transition-opacity duration-300 ease-out motion-reduce:transition-none"
          style={{
            // Mirror HeroBackdropLayer's media box (100vh, top-anchored,
            // same crop) so the frost lines up with the photo behind.
            height: "100vh",
            objectPosition: "center 20%",
            opacity: loaded ? FROST_OPACITY : 0,
            willChange: "transform",
          }}
        />
      )}
      <div className="relative">{children}</div>
    </div>
  );
}
