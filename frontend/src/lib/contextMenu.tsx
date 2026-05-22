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

interface ContextMenuCtx {
  open: (event: ContextMenuOpenSource, items: ContextMenuItem[]) => void;
  close: () => void;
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
  items: ContextMenuItem[];
}

// ContextMenuProvider owns the single open-menu state for the whole app.
// Mount once at the React root (sibling to ToastProvider). Opening a
// new menu while one is already open replaces it.
export function ContextMenuProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<OpenState | null>(null);

  const open = useCallback(
    (event: ContextMenuOpenSource, items: ContextMenuItem[]) => {
      event.preventDefault?.();
      event.stopPropagation?.();
      if (items.length === 0) return;
      setState({ x: event.clientX, y: event.clientY, items });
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
          items={state.items}
          onClose={close}
        />
      )}
    </Ctx.Provider>
  );
}
