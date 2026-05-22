import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ContextMenu } from "../components/ContextMenu";

// A single entry in a context menu — either an actionable item or a
// horizontal separator. Items can carry a one-level submenu (the
// component intentionally doesn't recurse beyond that; Spotify's menus
// never nest deeper than ▸ → leaf list).
export type ContextMenuItem = ContextMenuActionItem | ContextMenuSeparator;

export interface ContextMenuActionItem {
  kind?: "item";
  label: string;
  // Optional leading icon column (e.g. ContextMenu's own icon library or
  // a lucide-react glyph). Distinct from the `leading: 'check'` slot,
  // which paints a green ✓ when the item represents a currently-on
  // toggle state.
  icon?: ReactNode;
  leading?: "check";
  trailing?: "submenu" | "external";
  disabled?: boolean;
  danger?: boolean;
  onSelect?: () => void | Promise<void>;
  submenu?: ContextMenuItem[];
}

export interface ContextMenuSeparator {
  kind: "separator";
}

// Minimal subset of a contextmenu/MouseEvent that open() actually needs.
// Lets callers pass either a React.MouseEvent or a synthetic { clientX,
// clientY } pair (handy when opening from a non-event flow, e.g. a
// keyboard shortcut on a focused row).
export interface ContextMenuOpenSource {
  clientX: number;
  clientY: number;
  preventDefault?: () => void;
  stopPropagation?: () => void;
}

// Items source: either a static array (snapshot) or a factory function
// (re-evaluated whenever librarySet emits a change). Factory form is
// what lets a right-click menu show "Save to Liked Songs" the moment
// it opens and then flip to "Remove from Liked Songs ✓" live as the
// background contains-fetch resolves — no close-and-reopen required.
export type ContextMenuItemsSource =
  | ContextMenuItem[]
  | (() => ContextMenuItem[]);

interface ContextMenuCtx {
  open: (event: ContextMenuOpenSource, source: ContextMenuItemsSource) => void;
  close: () => void;
}

// Module-level timestamp of the most recent open(). Read by App.tsx's
// side-button-back handler to suppress the back-nav when a right-click
// just opened a context menu — WebKitGTK's native contextmenu event
// doesn't bubble to a window-level listener reliably in this Wails3
// alpha, so we use this side channel instead.
let lastOpenedAt = 0;

export function recentContextMenuActivity(withinMs = 250): boolean {
  return Date.now() - lastOpenedAt < withinMs;
}

const Ctx = createContext<ContextMenuCtx | null>(null);

export function useContextMenu(): ContextMenuCtx {
  const c = useContext(Ctx);
  if (!c) {
    throw new Error("useContextMenu() called outside <ContextMenuProvider>");
  }
  return c;
}

interface OpenState {
  x: number;
  y: number;
  factory: () => ContextMenuItem[];
}

// ContextMenuProvider owns the single open-menu state for the whole app.
// Mount once at the React root (sibling to ToastProvider). Opening a
// new menu while one is already open replaces it.
export function ContextMenuProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<OpenState | null>(null);

  const open = useCallback(
    (event: ContextMenuOpenSource, source: ContextMenuItemsSource) => {
      event.preventDefault?.();
      event.stopPropagation?.();
      const factory =
        typeof source === "function" ? source : () => source;
      const initial = factory();
      if (initial.length === 0) return;
      lastOpenedAt = Date.now();
      setState({ x: event.clientX, y: event.clientY, factory });
    },
    [],
  );

  const close = useCallback(() => setState(null), []);

  const value = useMemo<ContextMenuCtx>(
    () => ({ open, close }),
    [open, close],
  );

  return (
    <Ctx.Provider value={value}>
      {children}
      {state && (
        <ContextMenu
          x={state.x}
          y={state.y}
          factory={state.factory}
          onClose={close}
        />
      )}
    </Ctx.Provider>
  );
}
