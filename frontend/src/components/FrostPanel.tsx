import { useEffect, useState } from "react";
import { useTrackArt } from "../lib/imageCache";
import { heroFadeSeen, markHeroFadeSeen } from "./HeroBackdrop";

// Translucent panel for track lists sitting over the hero backdrop
// (aria.fm-6al). The frost is NOT backdrop-filter: PageStack cards animate
// opacity, which makes the card a backdrop root while it's in flight, so a
// backdrop-filter inside could only sample the hero after the transition
// settled — the blur visibly popped in late. Instead the panel clips its own
// blurred copy of the hero image. position:fixed anchors it to the nearest
// transformed ancestor — the PageStack card (its translate3d is always set) —
// so the frost mirrors the persistent hero layer's geometry, stays put while
// the panel scrolls past, and fades/slides WITH the card during transitions.
//
// The knobs stay tiny on purpose: the frost is a soft color glow inside the
// panel, never a visible photo (the sharp-hero rule in DESIGN taste stands).
const FROST_BLUR = 24;
const FROST_OPACITY = 0.12;

interface Props {
  // Hero image URL — the same images[0] the page registers with
  // useRegisterHeroBackdrop, so the frost always matches the backdrop.
  heroUrl?: string;
  className?: string;
  children: React.ReactNode;
}

export function FrostPanel({ heroUrl, className = "", children }: Props) {
  const src = useTrackArt(heroUrl);
  // Fade in on the hero photo's trigger (same shownSrcs registry — see
  // HeroBackdropLayer's img), so the frost arrives WITH the backdrop instead
  // of popping in after its own load event. 300ms, the same clock as the
  // page sections and cover art (aria.fm-2ew3), so nothing on the page
  // fades on a beat of its own.
  const [loaded, setLoaded] = useState(() => (src ? heroFadeSeen(src) : false));
  useEffect(() => {
    setLoaded(src ? heroFadeSeen(src) : false);
  }, [src]);
  return (
    <div
      className={`relative overflow-hidden rounded-lg border border-border/50 bg-card/40 ${className}`}
    >
      {src && (
        <img
          src={src}
          alt=""
          aria-hidden
          onLoad={() => {
            markHeroFadeSeen(src);
            setLoaded(true);
          }}
          className="fixed top-0 left-0 w-full object-cover pointer-events-none transition-opacity duration-300 ease-out motion-reduce:transition-none"
          style={{
            // Mirror HeroBackdropLayer's media box (100vh, top-anchored,
            // same crop) so the glow lines up with the photo behind.
            height: "100vh",
            objectPosition: "center 20%",
            filter: `blur(${FROST_BLUR}px)`,
            opacity: loaded ? FROST_OPACITY : 0,
          }}
        />
      )}
      <div className="relative">{children}</div>
    </div>
  );
}
