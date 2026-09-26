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

// Instant album-colored fill painted behind the hero photo. The full-res photo
// cold-loads in ~0.5s on first view, and it can't be reliably prefetched (most
// artist links don't carry the hero URL), so without this the hero holds dark
// until the image lands and then pops bright. The palette is pre-warmed (see
// imageCache.warmHero) so this field is ready +0ms — the hero reads as ambient
// color immediately and the photo crossfades in over it (aria.fm-d7z).
function rgb([r, g, b]: RGB): string {
  return `rgb(${Math.round(r * 255)} ${Math.round(g * 255)} ${Math.round(b * 255)})`;
}
function paletteGradient(p: Palette): string {
  // Accent glow up top (the least-scrimmed band), settling to the tinted-dark
  // base at the bottom — mirrors the shader's mood and the scrim's direction.
  return `radial-gradient(120% 100% at 50% 12%, ${rgb(p.b)} 0%, ${rgb(p.c)} 42%, ${rgb(p.a)} 100%)`;
}

// The faint full-page hero photo behind detail pages (ArtistPage, AlbumPage)
// is NOT rendered per page. If each page drew its own, navigating between two
// pages that share the same artwork would slide + fade the backdrop along with
// PageStack's card transition — even though the image is identical.
//
// Instead there's ONE persistent <HeroBackdropLayer> behind the (transparent)
// detail cards, owned by PageStack. Pages just register their hero URL by
// route key via useRegisterHeroBackdrop; the layer paints the URL of whichever
// card is front. When the front route changes but the URL doesn't, the layer
// doesn't repaint at all, so the backdrop holds dead still while the content
// cards slide/fade over it.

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
  // We deliberately don't unregister on unmount: covered detail cards stay
  // mounted, and a stale entry for a popped route is harmless — the layer only
  // reads the front card's key.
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
// The cover photo is the hero of the backdrop (blurred, prominent). The
// ShaderBackdrop sits OVER it in "screen" blend, so its dark base drops out
// and only the bright accent pools drift across as colored light-leaks —
// alive, without hiding the art. The scrim keeps detail-page text legible.
//   PHOTO_OPACITY  — cover prominence (0 = pure palette field, no photo)
//   PHOTO_BLUR     — px of blur on the cover (0 = sharp); blur also aids
//                    legibility of content sitting over it
//   SHADER_BLEND   — "screen" = additive light-leaks; "normal" = opaque field
//   SHADER_OPACITY — strength of the drifting color
//   SCRIM_CLASS    — darkening for text contrast (lower alpha = more color/art)
const PHOTO_OPACITY = 0.7;
const PHOTO_BLUR = 0;
const SHADER_BLEND = "screen";
// 0.82 → 0.5 (aria.fm-6al): the palette light-leaks over the now-lighter
// header scrim read as too intense once the flat 72% wash became a gradient.
const SHADER_OPACITY = 0.5;
// Vertical gradient, not a flat wash (aria.fm-6al): the hero keeps its
// full mood behind the page header, then the scrim deepens to solid page
// background at the bottom. The mid-section stays gentler than the old
// flat 72% — track lists sit on their own translucent panel now, so the
// scrim doesn't have to do all the legibility work itself.
// The two upper stops are --color-scrim-artwork (black, fixed) and NOT the
// page ground (aria.fm-3qjt). They sit over artist photography, whose colours
// aria.fm never controls, so their job is to DARKEN — and a ground that is not
// black washes instead. Measured over a mid-grey photo pixel, white text at
// the 70% stop reads 15.06 on aria.fm's black and 8.77 on Nord's #2e3440: the
// same markup, 42% less contrast, and a slate veil rather than a shadow.
//
// The final stop stays --color-background on purpose. It is not doing
// legibility work, it is dissolving the hero into the page, and it has to land
// on whatever colour the page actually is or there is a visible seam.
const SCRIM_CLASS =
  "bg-gradient-to-b from-scrim-artwork/30 via-scrim-artwork/70 via-55% to-background";
// NO blurred hero variants (aria.fm-6al): a frosted copy was tried for
// track-list legibility and read as bloom/halation at every strength.
// The photo stays sharp, exactly as 0.5.0 shipped it; the gradient scrim
// plus the track-list panels carry legibility on their own.

interface LayerProps {
  // Front card's route key; selects which registered hero to show. undefined
  // collapses the layer (no detail page in front).
  routeKey: string | undefined;
  // True when the front route is one that always registers a hero once its
  // data lands (artist, album). While such a page has no URL yet the layer
  // HOLDS the previous hero rather than fading to dark — the new page
  // registers a beat after it mounts, and without the hold that gap dropped
  // the outgoing image, turning the cross-fade into a hard cut. A route
  // that never registers (playlist, station) fades to the dark backing.
  heroRoute: boolean;
  // Faded out (with the page transition) while the stack is popping to root,
  // so the backdrop cross-fades with the base instead of popping away.
  visible: boolean;
  transition: string;
}

// How long the incoming hero takes to rise over the outgoing one when the
// front page's artwork changes (aria.fm-2ew3). A single <img> whose src
// swapped was a hard cut — or, for art not yet seen, a dip to the palette
// floor and back — and read as the one jump left on the page. Deliberately
// slower than the 200ms card slide and the 300ms section rise: the backdrop
// is the largest surface and the least urgent, and a slow dissolve is what
// makes the page feel like it's moving on rather than being replaced.
const HERO_CROSSFADE_MS = 700;
// Expo-out, not ease-out: the incoming hero must take over within the
// 200ms card slide (it's past halfway by ~70ms, ~75% by 140ms) so the
// backdrop never says the previous page while the content says the new
// one, and the remaining time is spent on a long soft tail. With the
// plain ease-out the outgoing art dominated for ~350ms after a pop.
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
      {/* Opaque base. The palette floor and the photo are both 70% by
          design, so without this an entry is translucent, and during a
          cross-fade the 30% showing through the incoming photo was the
          OUTGOING photo instead of the page's black — brighter than the
          steady state, so the backdrop stepped darker the moment the old
          hero unmounted (aria.fm-wmj1). With the base, both sides of the
          dissolve are opaque and the end of it changes nothing. */}
      <div className="absolute inset-0 bg-background" />
      {/* Instant palette base: album-colored ambient light, ready +0ms from
          the pre-warmed palette. It's a STABLE color floor — never faded —
          so the photo fading in over it is a single opacity animation with
          no mid-crossfade luminance dip. During load this is the whole hero
          (no dark hold); once loaded it's the palette floor the semi-opaque
          photo composites over (aria.fm-d7z). */}
      {palette && (
        <div
          className="absolute inset-0"
          style={{
            opacity: PHOTO_OPACITY,
            background: paletteGradient(palette),
          }}
        />
      )}
      {/* Hero: the cover photo, prominent. Promoted to its own compositor
          layer (translateZ) so the opacity fade is GPU-composited and doesn't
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
// render (not in an effect) so a src change never paints one frame of hard
// cut before the fade begins.
interface HeroFade {
  from?: string;
  to?: string;
  risen: boolean;
}

// The single persistent backdrop, rendered once by PageStack behind all detail
// cards. It also serves as the uniform opaque background for detail pages whose
// cards are transparent: the bg-background/90 overlay reads as solid dark over
// the app's black root, with the hero faintly showing through for pages that
// have one.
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
  // Dominant-color stops for the drifting shader, derived from the same
  // (same-origin, untainted) cover the photo layer uses. The shader lerps
  // toward new colors on its own, so it needs no cross-fade of its own.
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
      {/* Stable-height media region. Anchored to the top at a fixed 100vh so
          the cover's object-cover crop (and the shader's aspect) depend on the
          viewport, NOT on the content stage's height. The stage shrinks by the
          now-playing bar's 96px when playback starts; without this anchor the
          backdrop re-cropped/rescaled on that change. Now the stage's
          overflow-hidden just clips a bottom sliver (a reveal), and the image
          itself never moves. */}
      <div
        className="absolute top-0 left-0 right-0"
        style={{ height: "100vh" }}
      >
        {/* Outgoing hero: full under the incoming one, so the dissolve is
            exact (only the top layer animates — no dip). With no incoming
            hero (the front page has none) it fades out to the dark backing
            instead. */}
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
      {/* Scrim over photo + gradient — keeps detail-page text legible while
          letting the art and palette read through. Fills the visible stage. */}
      <div className={`absolute inset-0 ${SCRIM_CLASS}`} />
    </div>
  );
}
