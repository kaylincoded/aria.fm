import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ContextMenu } from "../components/ContextMenu";

// A single entry in a context menu: an actionable item or a separator. Items
// can carry a one-level submenu; deeper nesting is intentionally unsupported.
export type ContextMenuItem = ContextMenuActionItem | ContextMenuSeparator;

export interface ContextMenuActionItem {
  kind?: "item";
  label: string;
  // Optional leading icon. Distinct from `leading: 'check'`, which paints a
  // ✓ for a toggle that is currently on.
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

// Minimal subset of a MouseEvent that open() needs, so callers can also pass
// a synthetic { clientX, clientY } (e.g. from a keyboard shortcut).
export interface ContextMenuOpenSource {
  clientX: number;
  clientY: number;
  preventDefault?: () => void;
  stopPropagation?: () => void;
}

// Items source: a static array or a factory re-evaluated whenever librarySet
// changes, so an open menu updates live as saved-state fetches resolve.
export type ContextMenuItemsSource =
  | ContextMenuItem[]
  | (() => ContextMenuItem[]);

interface ContextMenuCtx {
  open: (event: ContextMenuOpenSource, source: ContextMenuItemsSource) => void;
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
