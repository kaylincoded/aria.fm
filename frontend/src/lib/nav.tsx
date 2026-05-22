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

interface NavValue {
  current: Route;
  // The primary route currently anchoring the stack — used by the sidebar
  // to highlight Library vs Search even when the user is deep on an
  // album/artist/playlist detail page.
  primary: PrimaryRouteKind;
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
  scrollRoot: React.RefObject<HTMLElement>;
  children: React.ReactNode;
}) {
  const [stack, setStack] = useState<Route[]>([{ kind: "library" }]);
  const current = stack[stack.length - 1];
  const canBack = stack.length > 1;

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
  // Re-bound when current changes; the listener writes under the new key.
  useEffect(() => {
    const el = scrollRoot.current;
    if (!el) return;
    const key = routeKey(current);
    const onScroll = () => {
      scrollPositions.current.set(key, el.scrollTop);
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  }, [current, scrollRoot]);

  // Restore scroll on route change. useLayoutEffect runs after DOM mutation
  // but before paint, so the user never sees a flash at scrollTop=0. For
  // detail pages whose data loads async, the restored offset may clamp
  // until content height stabilises — acceptable for M2.1.
  useLayoutEffect(() => {
    const el = scrollRoot.current;
    if (!el) return;
    const key = routeKey(current);
    if (lastRestoredKey.current === key) return;
    el.scrollTop = scrollPositions.current.get(key) ?? 0;
    lastRestoredKey.current = key;
  });

  const navigate = useCallback((r: Route) => {
    setStack((s) => [...s, r]);
  }, []);

  const back = useCallback(() => {
    setStack((s) => (s.length > 1 ? s.slice(0, -1) : s));
  }, []);

  const reset = useCallback((kind: PrimaryRouteKind) => {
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
    () => ({ current, primary, navigate, back, reset, canBack }),
    [current, primary, navigate, back, reset, canBack],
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
