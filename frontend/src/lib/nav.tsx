import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { PrimaryRouteKind, Route } from "../types/ui";
import { isPrimaryRoute, routeKey } from "../types/ui";

// NavDirection is how the stack last changed — drives the page-transition
// slide direction. "push" grows the stack (slide the new page in from the
// right), "pop" shrinks it (slide back out to the right), "none" is the
// initial state.
export type NavDirection = "push" | "pop" | "none";

interface NavValue {
  current: Route;
  // The primary route currently anchoring the stack — used by the sidebar
  // to highlight Library vs Search even when the user is deep on an
  // album/artist/playlist detail page.
  primary: PrimaryRouteKind;
  // Detail routes stacked above the primary (stack minus its root), in
  // depth order. The page-transition layer renders these as sliding cards
  // over the persisted Library/Search base.
  detailRoutes: Route[];
  // How the stack last changed, so the transition layer picks the slide
  // direction. Carried as state (not a ref) so it lands in the same render
  // as the stack change the transition reacts to.
  direction: NavDirection;
  // True for the duration of a page-transition slide (a change in detail-
  // stack depth). Sliding surfaces use it to drop their GPU-layer promotion
  // so they ride the card's animated transform in lockstep instead of
  // trailing it, and to suppress scrollbars mid-slide.
  transitioning: boolean;
  navigate: (r: Route) => void;
  back: () => void;
  // reset clears the stack to a single primary route. Sidebar entries use
  // this so clicking Library while already on Library → Album → Artist
  // returns to the bare Library page (matches Spotify behavior).
  reset: (kind: PrimaryRouteKind) => void;
  canBack: boolean;
}

const NavContext = createContext<NavValue | null>(null);

export function useNav(): NavValue {
  const v = useContext(NavContext);
  if (!v) throw new Error("useNav called outside NavProvider");
  return v;
}

export function NavProvider({
  scrollRoot,
  children,
}: {
  scrollRoot: React.RefObject<HTMLElement | null>;
  children: React.ReactNode;
}) {
  const [stack, setStack] = useState<Route[]>([{ kind: "library" }]);
  const [direction, setDirection] = useState<NavDirection>("none");
  const [transitioning, setTransitioning] = useState(false);
  const current = stack[stack.length - 1];
  const canBack = stack.length > 1;
  const detailRoutes = useMemo(() => stack.slice(1), [stack]);

  // Drive the transition window off detail-stack depth: a push/pop changes
  // it, a primary (Library/Search) swap doesn't (those don't slide). Flip
  // before paint in a layout effect to avoid a one-frame layer flash.
  const prevDepthRef = useRef(detailRoutes.length);
  useLayoutEffect(() => {
    if (detailRoutes.length === prevDepthRef.current) return;
    prevDepthRef.current = detailRoutes.length;
    setTransitioning(true);
    const t = setTimeout(() => setTransitioning(false), 240);
    return () => clearTimeout(t);
  }, [detailRoutes.length]);

  // Derive the primary from the bottom of the stack. When the user pushes
  // album/artist/playlist on top of Library, the sidebar still shows
  // Library as active.
  const primary: PrimaryRouteKind = isPrimaryRoute(stack[0])
    ? stack[0].kind
    : "library";

  // scrollPositions persists scrollTop per route across nav changes.
  // Primary routes also benefit (since both Library and Search render in
  // the same <main> with display:none toggling — see App.tsx).
  const scrollPositions = useRef<Map<string, number>>(new Map());
  const lastRestoredKey = useRef<string>(routeKey(current));

  // Continuously record the active route's scrollTop while the user
  // scrolls, so a subsequent nav-away snapshots the latest position.
  //
  // Deliberately dependency-free. During sign-in the stage renders without
  // <main>, so scrollRoot.current is null on mount; a deps array of
  // [current, scrollRoot] early-returns and never re-runs once <main>
  // finally mounts — leaving scroll positions unrecorded for the whole
  // session (aria.fm-xzbk.2). Re-running every render and comparing the
  // last-bound (element, key) pair means the listener lands the moment the
  // element mounts and re-binds exactly when one side of the pair changes.
  const recordedScroll = useRef<{
    el: HTMLElement;
    key: string;
    handler: () => void;
  } | null>(null);
  useLayoutEffect(() => {
    const el = scrollRoot.current;
    if (!el) return;
    const key = routeKey(current);
    const prev = recordedScroll.current;
    if (prev && prev.el === el && prev.key === key) return;
    if (prev) prev.el.removeEventListener("scroll", prev.handler);
    const handler = () => {
      scrollPositions.current.set(key, el.scrollTop);
    };
    el.addEventListener("scroll", handler, { passive: true });
    recordedScroll.current = { el, key, handler };
  });

  // Restore scroll on route change. useLayoutEffect runs after DOM mutation
  // but before paint, so the user never sees a flash at scrollTop=0. For
  // detail pages whose data loads async, the restored offset may clamp
  // until content height stabilises — acceptable for M2.1.
  useLayoutEffect(() => {
    const el = scrollRoot.current;
    if (!el) return;
    const key = routeKey(current);
    if (lastRestoredKey.current === key) return;
    // Only the persisted base (Library/Search) scrolls `main`; detail pages
    // are self-scrolling overlay cards. Leave the base at its offset while a
    // detail route is on top — it's covered, and must keep that offset so it
    // reads correctly during the slide-back reveal on pop.
    if (isPrimaryRoute(current)) {
      el.scrollTop = scrollPositions.current.get(key) ?? 0;
    }
    lastRestoredKey.current = key;
  });

  const navigate = useCallback((r: Route) => {
    setDirection("push");
    setStack((s) => [...s, r]);
  }, []);

  const back = useCallback(() => {
    setDirection("pop");
    setStack((s) => (s.length > 1 ? s.slice(0, -1) : s));
  }, []);

  const reset = useCallback((kind: PrimaryRouteKind) => {
    setDirection("pop");
    setStack((s) => {
      // Already on the bare primary — no-op so React doesn't churn the
      // scroll-restore effect for an identity change.
      if (s.length === 1 && s[0].kind === kind) return s;
      return [{ kind }];
    });
    // Clear detail-route scroll memory when switching primaries — those
    // pages are gone from the DOM, their saved positions are stale.
    for (const k of [...scrollPositions.current.keys()]) {
      if (k.includes(":")) scrollPositions.current.delete(k);
    }
  }, []);

  const value = useMemo<NavValue>(
    () => ({
      current,
      primary,
      detailRoutes,
      direction,
      transitioning,
      navigate,
      back,
      reset,
      canBack,
    }),
    [
      current,
      primary,
      detailRoutes,
      direction,
      transitioning,
      navigate,
      back,
      reset,
      canBack,
    ],
  );

  // Dev-only escape hatch so detail routes can be exercised manually from
  // DevTools before M2.2+ wires up real entry points (album cards, artist
  // links, etc). Drop once the surface is reachable from the UI.
  useEffect(() => {
    if (!import.meta.env.DEV) return;
    (window as unknown as { __nav: NavValue }).__nav = value;
  }, [value]);

  return <NavContext.Provider value={value}>{children}</NavContext.Provider>;
}
