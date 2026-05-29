import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
} from "react";
import { useTrackArt } from "../lib/imageCache";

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
const RegisterCtx = createContext<(key: string, url: string | undefined) => void>(
  () => {},
);
const RegistryCtx = createContext<Registry>(new Map());

export function HeroBackdropProvider({ children }: { children: React.ReactNode }) {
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
export function useRegisterHeroBackdrop(routeKey: string, url: string | undefined) {
  const register = useContext(RegisterCtx);
  useEffect(() => {
    register(routeKey, url);
  }, [register, routeKey, url]);
}

// URLs whose hero has already faded in once this session. A revisit (or
// cross-navigation to a page with the same art) then starts opaque instead of
// fading up from black again.
const shownSrcs = new Set<string>();

interface LayerProps {
  // Front card's route key; selects which registered hero to show. undefined
  // collapses the layer (no detail page in front).
  routeKey: string | undefined;
  // Faded out (with the page transition) while the stack is popping to root,
  // so the backdrop cross-fades with the base instead of popping away.
  visible: boolean;
  transition: string;
}

// The single persistent backdrop, rendered once by PageStack behind all detail
// cards. It also serves as the uniform opaque background for detail pages whose
// cards are transparent: the bg-background/90 overlay reads as solid dark over
// the app's black root, with the hero faintly showing through for pages that
// have one.
export function HeroBackdropLayer({ routeKey, visible, transition }: LayerProps) {
  const registry = useContext(RegistryCtx);
  const url = routeKey != null ? registry.get(routeKey) : undefined;
  const src = useTrackArt(url);

  const [loaded, setLoaded] = useState(() => (src ? shownSrcs.has(src) : false));
  useEffect(() => {
    setLoaded(src ? shownSrcs.has(src) : false);
  }, [src]);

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
      {src && (
        <img
          src={src}
          alt=""
          onLoad={() => {
            shownSrcs.add(src);
            setLoaded(true);
          }}
          className="w-full h-full object-cover transition-opacity duration-150 ease-out motion-reduce:transition-none"
          style={{ objectPosition: "center 20%", opacity: loaded ? 1 : 0 }}
        />
      )}
      {/* Almost fully opaque — higher = darker (more contrast), lower = more
          hero. Doubles as the solid background for non-hero detail pages. */}
      <div className="absolute inset-0 bg-background/90" />
    </div>
  );
}
