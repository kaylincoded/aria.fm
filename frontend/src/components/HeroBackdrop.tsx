import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
} from "react";
import { useTrackArt } from "../lib/imageCache";
import { useImgRetry } from "./FadeImg";
import { useAlbumPalette, type Palette, type RGB } from "../lib/palette";
import { ShaderBackdrop } from "./ShaderBackdrop";

// Instant album-colored fill painted behind the hero photo, which cold-loads
// in ~0.5s and can't be reliably prefetched. The palette is pre-warmed
// (imageCache.warmHero), so the photo crossfades in over color rather than
// popping in over dark (aria.fm-d7z).
function rgb([r, g, b]: RGB): string {
  return `rgb(${Math.round(r * 255)} ${Math.round(g * 255)} ${Math.round(b * 255)})`;
}
function paletteGradient(p: Palette): string {
  // Accent glow up top (the least-scrimmed band), settling to the dark base.
  return `radial-gradient(120% 100% at 50% 12%, ${rgb(p.b)} 0%, ${rgb(p.c)} 42%, ${rgb(p.a)} 100%)`;
}

// The hero photo behind detail pages is NOT rendered per page, or two pages
// sharing artwork would slide the backdrop along with PageStack's card
// transition. ONE persistent <HeroBackdropLayer>, owned by PageStack, paints
// the URL the front card registered via useRegisterHeroBackdrop, and holds
// still when only the route changes.

// --- registry: route key -> hero URL ---

type Registry = Map<string, string | undefined>;
const RegisterCtx = createContext<
  (key: string, url: string | undefined) => void
>(() => {});
const RegistryCtx = createContext<Registry>(new Map());

export function HeroBackdropProvider({
  children,
}: {
  children: React.ReactNode;
}) {
  const [registry, setRegistry] = useState<Registry>(() => new Map());
  const register = useCallback((key: string, url: string | undefined) => {
    setRegistry((prev) => {
      if (prev.has(key) && prev.get(key) === url) return prev;
      const next = new Map(prev);
      next.set(key, url);
      return next;
    });
  }, []);
  // No unregister on unmount: covered detail cards stay mounted, and the
  // layer only reads the front card's key.
  return (
    <RegisterCtx.Provider value={register}>
      <RegistryCtx.Provider value={registry}>{children}</RegistryCtx.Provider>
    </RegisterCtx.Provider>
  );
}

// Pages call this with their route key + resolved hero URL (e.g.
// artist.images[0].url). url may be undefined before the page's data loads;
// the layer then just shows its dark backing until it resolves.
export function useRegisterHeroBackdrop(
  routeKey: string,
  url: string | undefined,
) {
  const register = useContext(RegisterCtx);
  useEffect(() => {
    register(routeKey, url);
  }, [register, routeKey, url]);
}

// URLs whose hero has already faded in once this session. A revisit (or
// cross-navigation to a page with the same art) then starts opaque instead of
// fading up from black again.
const shownSrcs = new Set<string>();

// --- backdrop composition knobs (tune for vibrance vs. legibility) ---
// The ShaderBackdrop sits OVER the cover photo in "screen" blend, so its dark
// base drops out and only the bright accent pools add colored light. The
// scrim keeps detail-page text legible.
//   PHOTO_OPACITY  — cover prominence (0 = pure palette field, no photo)
//   PHOTO_BLUR     — px of blur on the cover (0 = sharp); blur also aids
//                    legibility of content sitting over it
//   SHADER_BLEND   — "screen" = additive light-leaks; "normal" = opaque field
//   SHADER_OPACITY — strength of the drifting color
//   SCRIM_CLASS    — darkening for text contrast (lower alpha = more color/art)
const PHOTO_OPACITY = 0.7;
const PHOTO_BLUR = 0;
const SHADER_BLEND = "screen";
// Kept low: stronger light-leaks read too intense over the light header
// scrim (aria.fm-6al).
const SHADER_OPACITY = 0.5;
// Vertical gradient (aria.fm-6al): full mood behind the header, deepening to
// page background; track lists carry their own translucent panel.
// The upper stops are --color-scrim-artwork (fixed black), NOT the page
// ground (aria.fm-3qjt): over uncontrolled photography a non-black ground
// washes instead of darkening (42% less text contrast on Nord).
// The final stop is --color-background so the hero dissolves into whatever
// color the page is, with no seam.
const SCRIM_CLASS =
  "bg-gradient-to-b from-scrim-artwork/30 via-scrim-artwork/70 via-55% to-background";
// The backdrop photo stays sharp (aria.fm-6al): blurring it read as bloom.

interface LayerProps {
  // Front card's route key; selects which registered hero to show. undefined
  // collapses the layer (no detail page in front).
  routeKey: string | undefined;
  // True when the front route always registers a hero once its data lands
  // (artist, album). Until it does, the layer HOLDS the previous hero, or the
  // registration gap turns the cross-fade into a hard cut. Other routes fade
  // to the dark backing.
  heroRoute: boolean;
  // Faded out (with the page transition) while the stack is popping to root,
  // so the backdrop cross-fades with the base instead of popping away.
  visible: boolean;
  transition: string;
}

// Hero cross-fade when the front page's artwork changes (aria.fm-2ew3).
// Deliberately slower than the 200ms card slide: the backdrop is the largest,
// least urgent surface.
const HERO_CROSSFADE_MS = 700;
// Expo-out so the incoming hero takes over within the 200ms card slide and
// spends the rest on a long tail; plain ease-out left the old art dominant
// for ~350ms.
const HERO_CROSSFADE_EASE = "cubic-bezier(0.16, 1, 0.3, 1)";

// One hero's media: the instant palette floor plus the photo that fades up
// over it once loaded. Keyed by src by the layer, so its load state is
// per-image and it can live on under a newer hero during the cross-fade.
function HeroMedia({ src }: { src: string }) {
  const palette = useAlbumPalette(src);
  const [loaded, setLoaded] = useState(() => shownSrcs.has(src));
  const { src: attemptSrc, onError } = useImgRetry(src);
  return (
    <div className="absolute inset-0">
      {/* Opaque base: the palette floor and photo are 70%, so without it the
          outgoing hero shows through mid-fade and the backdrop steps darker
          when it unmounts (aria.fm-wmj1). */}
      <div className="absolute inset-0 bg-background" />
      {/* Instant palette floor, never faded, so the photo's fade-in has no
          luminance dip (aria.fm-d7z). */}
      {palette && (
        <div
          className="absolute inset-0"
          style={{
            opacity: PHOTO_OPACITY,
            background: paletteGradient(palette),
          }}
        />
      )}
      {/* Own compositor layer (translateZ) so the opacity fade doesn't
          repaint the full-viewport backdrop each frame while the shader runs. */}
      {PHOTO_OPACITY > 0 && (
        <img
          src={attemptSrc}
          alt=""
          onLoad={() => {
            shownSrcs.add(src);
            setLoaded(true);
          }}
          onError={onError}
          className="w-full h-full object-cover transition-opacity duration-500 ease-out motion-reduce:transition-none"
          style={{
            objectPosition: "center 20%",
            opacity: loaded ? PHOTO_OPACITY : 0,
            willChange: "opacity",
            filter: PHOTO_BLUR ? `blur(${PHOTO_BLUR}px)` : undefined,
            transform: PHOTO_BLUR ? "scale(1.08)" : "translateZ(0)",
          }}
        />
      )}
    </div>
  );
}

// Cross-fade bookkeeping: `to` is the hero the front page wants, `from` the
// one it's replacing (kept mounted underneath until the fade ends), `risen`
// whether the incoming hero has been told to fade up yet. Derived during
// render, not in an effect, so a src change never paints a hard-cut frame.
interface HeroFade {
  from?: string;
  to?: string;
  risen: boolean;
}

// The single persistent backdrop, rendered once by PageStack behind all detail
// cards. It is also the background for detail pages whose cards are
// transparent.
export function HeroBackdropLayer({
  routeKey,
  heroRoute,
  visible,
  transition,
}: LayerProps) {
  const registry = useContext(RegistryCtx);
  const url = routeKey != null ? registry.get(routeKey) : undefined;
  const src = useTrackArt(url);
  // Hero-bearing page still resolving its artwork: keep showing what's up.
  const hold = heroRoute && url === undefined;
  // From the same (same-origin, untainted) cover the photo uses. The shader
  // lerps toward new colors itself, so it needs no cross-fade.
  const palette = useAlbumPalette(src);

  const [fade, setFade] = useState<HeroFade>({ to: src, risen: true });
  if (!hold && fade.to !== src) {
    // A hero with nothing to fade from (first art, or art after dark) shows
    // at once — its own photo fade-up handles a cold load.
    setFade({ from: fade.to, to: src, risen: fade.to === undefined });
  }
  useEffect(() => {
    if (!fade.from) return;
    // Double rAF: the incoming hero must paint at 0 before the flip, or
    // the transition has nothing to animate from (same trick as PageStack).
    let raf2 = 0;
    const raf1 = requestAnimationFrame(() => {
      raf2 = requestAnimationFrame(() => {
        setFade((f) => (f.risen ? f : { ...f, risen: true }));
      });
    });
    const t = setTimeout(
      () => setFade((f) => (f.from ? { ...f, from: undefined } : f)),
      HERO_CROSSFADE_MS + 80,
    );
    return () => {
      cancelAnimationFrame(raf1);
      cancelAnimationFrame(raf2);
      clearTimeout(t);
    };
  }, [fade.from, fade.to]);

  const crossfade = `opacity ${HERO_CROSSFADE_MS}ms ${HERO_CROSSFADE_EASE}`;

  return (
    <div
      className="absolute inset-0 overflow-hidden pointer-events-none"
      style={{
        zIndex: 0,
        opacity: visible ? 1 : 0,
        transition,
        // Own compositor layer so the content cards just translate over a
        // static GPU layer instead of re-blending this full-viewport backdrop.
        willChange: "opacity",
        contain: "paint",
      }}
      aria-hidden
    >
      {/* Fixed 100vh, top-anchored, so the crop depends on the viewport and
          not the stage, which shrinks when the now-playing bar appears. */}
      <div
        className="absolute top-0 left-0 right-0"
        style={{ height: "100vh" }}
      >
        {/* Outgoing hero: full under the incoming one, so only the top layer
            animates. With no incoming hero it fades out to the dark backing. */}
        {fade.from && (
          <div
            key={fade.from}
            className="absolute inset-0"
            style={{
              opacity: fade.to || !fade.risen ? 1 : 0,
              transition: fade.to ? "none" : crossfade,
            }}
          >
            <HeroMedia src={fade.from} />
          </div>
        )}
        {fade.to && (
          <div
            key={fade.to}
            className="absolute inset-0"
            style={{
              opacity: fade.risen ? 1 : 0,
              transition: fade.from ? crossfade : "none",
              willChange: fade.from ? "opacity" : "auto",
            }}
          >
            <HeroMedia src={fade.to} />
          </div>
        )}
        {/* Living color: the drifting album-palette field, screened OVER the
            cover so only the bright accent pools add colored light. */}
        <ShaderBackdrop
          colors={palette}
          blendMode={SHADER_BLEND}
          opacity={SHADER_OPACITY}
        />
      </div>
      {/* Scrim over photo + shader for text legibility. */}
      <div className={`absolute inset-0 ${SCRIM_CLASS}`} />
    </div>
  );
}
