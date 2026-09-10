import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Check, ChevronRight, ExternalLink } from "lucide-react";
import type {
  ContextMenuActionItem,
  ContextMenuItem,
} from "../lib/contextMenu";
import { subscribe as subscribeLibrary } from "../lib/librarySet";
import { subscribe as subscribeUser } from "../lib/userContext";

interface Props {
  x: number;
  y: number;
  // Items are produced by a factory so they can be re-evaluated when
  // librarySet emits a change — saved/followed state flips live in
  // the open menu without close+reopen.
  factory: () => ContextMenuItem[];
  onClose: () => void;
}

// Approximate root width used for the very first paint before
// useLayoutEffect measures the real DOM box. The width drives both
// edge-clamp positioning and the submenu's "flip left if I'd be cut
// off on the right" decision.
const FALLBACK_W = 240;

// Hover-open / hover-close delays mimic the Spotify desktop client.
// Short open delay so the submenu feels eager; longer close so a
// diagonal mouse trajectory toward the submenu doesn't immediately
// retract it.
const SUBMENU_OPEN_MS = 120;
const SUBMENU_CLOSE_MS = 220;

// Pointer sampling used to decide whether a hover on another row is a
// detour toward the open submenu or a move away from it. PTR_TOWARD_PX is
// deliberately above cursor jitter — a straight vertical drag down the
// menu must not read as "heading right".
const PTR_SAMPLE_MS = 60;
const PTR_TOWARD_PX = 4;

function isAction(i: ContextMenuItem): i is ContextMenuActionItem {
  return !("kind" in i) || i.kind !== "separator";
}

// Step through items in `dir` direction skipping separators and disabled
// rows, wrapping at the ends. Returns the new active index, or the
// current one if no actionable item exists.
function stepActionable(
  items: ContextMenuItem[],
  cur: number | null,
  dir: 1 | -1,
): number {
  const n = items.length;
  if (n === 0) return 0;
  let i = cur ?? (dir === 1 ? -1 : n);
  for (let k = 0; k < n; k++) {
    i = (i + dir + n) % n;
    const it = items[i];
    if (isAction(it) && !it.disabled) return i;
  }
  return cur ?? 0;
}

interface SubmenuState {
  // Index into the parent items[] of the submenu's owning row. The
  // actual submenu children are looked up live from items[parentIdx]
  // so a reactive update to the root menu also updates the open
  // submenu's contents.
  parentIdx: number;
  // True when the right edge would clip the viewport — submenu paints
  // to the LEFT of the parent menu instead of the default right.
  flipLeft: boolean;
  // Y offset (viewport coords) of the submenu's top edge — anchored to
  // the parent row, not the parent menu.
  top: number;
}

export function ContextMenu({ x, y, factory, onClose }: Props) {
  const rootRef = useRef<HTMLDivElement | null>(null);
  const subRef = useRef<HTMLDivElement | null>(null);

  // Items re-derive whenever the librarySet cache emits a change.
  // factory is stable for the lifetime of the open menu (held in the
  // Provider's state), so the effect only re-subscribes if the menu
  // open() call swaps it out.
  const [items, setItems] = useState<ContextMenuItem[]>(() => factory());
  useEffect(() => {
    const refresh = () => setItems(factory());
    refresh();
    // Re-derive on librarySet (save/follow state) and userContext
    // (current user id + playlists) changes, so labels, checkmarks,
    // owner-gated rows, and the add-to-playlist list fill in live.
    const offLib = subscribeLibrary(refresh);
    const offUser = subscribeUser(refresh);
    return () => {
      offLib();
      offUser();
    };
  }, [factory]);

  const [pos, setPos] = useState({ x, y });
  const [rootW, setRootW] = useState(FALLBACK_W);
  const [activeIdx, setActiveIdx] = useState<number | null>(null);
  const [submenu, setSubmenu] = useState<SubmenuState | null>(null);

  const timerRef = useRef<number | null>(null);
  const clearTimer = useCallback(() => {
    if (timerRef.current != null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);
  useEffect(() => clearTimer, [clearTimer]);

  // Edge-clamp the root menu after first render. Two-pass: paint at
  // the requested coords, measure, nudge into the viewport. The menu
  // is rendered with visibility:hidden on the first pass so the user
  // doesn't see the jump — flipped on in the same effect once pos is
  // committed.
  useLayoutEffect(() => {
    const el = rootRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    let nx = x;
    let ny = y;
    if (nx + r.width > vw - 4) nx = Math.max(4, vw - r.width - 4);
    if (ny + r.height > vh - 4) ny = Math.max(4, vh - r.height - 4);
    setPos({ x: nx, y: ny });
    setRootW(r.width);
  }, [x, y, items]);

  // Submenu: open/close on hover (delayed), Esc/ArrowLeft close, click
  // selects. Right-arrow keyboard nav also opens — handled in the
  // global keydown handler below.
  const openSubmenuAt = useCallback(
    (idx: number) => {
      const root = rootRef.current;
      const row = root?.querySelector<HTMLElement>(`[data-row-idx="${idx}"]`);
      if (!root || !row) return;
      const it = items[idx];
      if (!isAction(it) || !it.submenu || it.disabled) return;
      // An empty submenu paints no panel, so opening one would leave the
      // parent row highlighted with nothing to point at.
      if (it.submenu.length === 0) return;
      const rowRect = row.getBoundingClientRect();
      const vw = window.innerWidth;
      // If the submenu (approx same width as root) would spill off the
      // right edge of the viewport, flip it to paint left of the root.
      const wouldClipRight = rowRect.right + FALLBACK_W + 8 > vw - 4;
      setSubmenu({
        parentIdx: idx,
        flipLeft: wouldClipRight,
        top: rowRect.top,
      });
    },
    [items],
  );

  const scheduleOpen = useCallback(
    (idx: number) => {
      clearTimer();
      timerRef.current = window.setTimeout(
        () => openSubmenuAt(idx),
        SUBMENU_OPEN_MS,
      );
    },
    [clearTimer, openSubmenuAt],
  );

  // Horizontal travel of the cursor, sampled over ~60ms windows. Hovering
  // a different row is ambiguous: the cursor may be cutting across the menu
  // on its way to the open submenu (keep it alive) or simply moving to
  // another row (drop it now, so two rows never read as hovered at once).
  // A raw per-event delta is too noisy to tell those apart; a windowed one
  // is not.
  const ptrRef = useRef({ x: 0, t: 0, dx: 0 });
  const trackPointer = useCallback((e: React.MouseEvent) => {
    const now = e.timeStamp;
    const prev = ptrRef.current;
    if (now - prev.t < PTR_SAMPLE_MS) return;
    ptrRef.current = { x: e.clientX, t: now, dx: e.clientX - prev.x };
  }, []);
  const headingForSubmenu = useCallback(
    (flipLeft: boolean) =>
      flipLeft
        ? ptrRef.current.dx <= -PTR_TOWARD_PX
        : ptrRef.current.dx >= PTR_TOWARD_PX,
    [],
  );

  const scheduleClose = useCallback(() => {
    clearTimer();
    timerRef.current = window.setTimeout(
      () => setSubmenu(null),
      SUBMENU_CLOSE_MS,
    );
  }, [clearTimer]);

  const activate = useCallback(
    (it: ContextMenuActionItem) => {
      if (it.disabled) return;
      // Submenu triggers don't fire a leaf action — the submenu handles
      // its own children.
      if (it.submenu) return;
      onClose();
      void it.onSelect?.();
    },
    [onClose],
  );

  // Click-outside (anywhere not inside the root or submenu) closes.
  // Captured at the document level so it fires before any in-tree
  // handlers eat the event.
  useEffect(() => {
    const handleDown = (e: MouseEvent) => {
      const t = e.target as Node | null;
      const root = rootRef.current;
      const sub = subRef.current;
      if (root?.contains(t)) return;
      if (sub?.contains(t)) return;
      onClose();
    };
    document.addEventListener("mousedown", handleDown, true);
    return () => document.removeEventListener("mousedown", handleDown, true);
  }, [onClose]);

  // Keyboard navigation. Esc closes submenu first, then root.
  // Arrow up/down step through actionable items. Right opens a
  // submenu, Left closes it. Enter activates.
  useEffect(() => {
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        if (submenu) {
          setSubmenu(null);
        } else {
          onClose();
        }
        return;
      }
      if (e.key === "ArrowDown") {
        e.preventDefault();
        setActiveIdx((cur) => stepActionable(items, cur, 1));
        return;
      }
      if (e.key === "ArrowUp") {
        e.preventDefault();
        setActiveIdx((cur) => stepActionable(items, cur, -1));
        return;
      }
      if (e.key === "ArrowRight" && activeIdx != null) {
        const it = items[activeIdx];
        if (isAction(it) && it.submenu && !it.disabled) {
          e.preventDefault();
          clearTimer();
          openSubmenuAt(activeIdx);
        }
        return;
      }
      if (e.key === "ArrowLeft" && submenu) {
        e.preventDefault();
        setSubmenu(null);
        return;
      }
      if (e.key === "Enter" && activeIdx != null) {
        const it = items[activeIdx];
        if (isAction(it) && !it.disabled) {
          e.preventDefault();
          if (it.submenu) {
            openSubmenuAt(activeIdx);
          } else {
            activate(it);
          }
        }
      }
    };
    document.addEventListener("keydown", handleKey, true);
    return () => document.removeEventListener("keydown", handleKey, true);
  }, [activate, activeIdx, clearTimer, items, openSubmenuAt, onClose, submenu]);

  // Visibility gate: paint hidden for the very first frame so the
  // edge-clamp pass can land before the user sees the menu jump.
  const ready = pos.x !== x || pos.y !== y || rootW !== FALLBACK_W;
  const visibility = ready ? "visible" : "hidden";

  // Submenu positioning. Opening right: left edge sits just past the
  // measured root width. Flipping left: anchor the submenu's RIGHT edge
  // 4px left of the root's left edge via CSS `right` — the submenu's
  // own width isn't known here, so positioning by `left` (with a guessed
  // width) left an uneven gap. The scrim spans the viewport, so `right`
  // is measured from the viewport's right edge.
  const submenuStyle: React.CSSProperties = submenu
    ? submenu.flipLeft
      ? { right: window.innerWidth - (pos.x - 4), top: submenu.top }
      : { left: pos.x + rootW + 4, top: submenu.top }
    : {};

  // Children of the open submenu, looked up live from the (possibly
  // re-derived) root items. If the parent disappears or the submenu
  // is empty, hide the submenu altogether.
  let submenuChildren: ContextMenuItem[] | null = null;
  if (submenu) {
    const parent = items[submenu.parentIdx];
    if (parent && isAction(parent) && parent.submenu) {
      submenuChildren = parent.submenu;
    }
  }

  return (
    // Full-viewport pointer-events:none scrim so an outer contextmenu
    // event (right-click on the menu's empty area) doesn't bubble to
    // the page and trigger a second open. The menu and submenu inside
    // re-enable pointer-events on themselves.
    <div
      className="fixed inset-0 z-[60] pointer-events-none"
      onContextMenu={(e) => {
        e.preventDefault();
        onClose();
      }}
    >
      <div
        ref={rootRef}
        role="menu"
        aria-orientation="vertical"
        className="pointer-events-auto absolute bg-card border border-border rounded-md shadow-2xl p-1.5 text-xs text-foreground min-w-[220px] max-w-[280px] select-none"
        style={{ left: pos.x, top: pos.y, visibility }}
        onMouseMove={trackPointer}
      >
        {items.map((it, i) => {
          if (!isAction(it)) {
            return (
              <div
                key={`sep-${i}`}
                role="separator"
                className="-mx-1.5 my-1 border-t border-border/60"
              />
            );
          }
          return (
            <MenuRow
              key={i}
              idx={i}
              item={it}
              isActive={activeIdx === i}
              isSubmenuOpen={submenu?.parentIdx === i}
              onHover={() => {
                setActiveIdx(i);
                if (it.submenu) {
                  scheduleOpen(i);
                  return;
                }
                if (!submenu) return;
                if (headingForSubmenu(submenu.flipLeft)) {
                  scheduleClose();
                } else {
                  clearTimer();
                  setSubmenu(null);
                }
              }}
              onLeave={() => {
                if (it.submenu) scheduleClose();
              }}
              onClick={() => activate(it)}
            />
          );
        })}
      </div>

      {submenu && submenuChildren && (
        <div
          ref={subRef}
          role="menu"
          aria-orientation="vertical"
          className="pointer-events-auto absolute bg-card border border-border rounded-md shadow-2xl p-1.5 text-xs text-foreground min-w-[200px] max-w-[260px] select-none"
          style={submenuStyle}
          onMouseEnter={clearTimer}
          onMouseLeave={scheduleClose}
        >
          {submenuChildren.map((sub, j) => {
            if (!isAction(sub)) {
              return (
                <div
                  key={`sub-sep-${j}`}
                  role="separator"
                  className="-mx-1.5 my-1 border-t border-border/60"
                />
              );
            }
            return (
              <MenuRow
                key={j}
                idx={j}
                item={sub}
                isActive={false}
                isSubmenuOpen={false}
                onHover={() => {}}
                onLeave={() => {}}
                onClick={() => {
                  if (sub.disabled) return;
                  onClose();
                  void sub.onSelect?.();
                }}
                // Submenu rows can't themselves open a deeper submenu —
                // single-level only by design.
                forbidNestedSubmenu
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

interface MenuRowProps {
  idx: number;
  item: ContextMenuActionItem;
  isActive: boolean;
  isSubmenuOpen: boolean;
  onHover: () => void;
  onLeave: () => void;
  onClick: () => void;
  forbidNestedSubmenu?: boolean;
}

function MenuRow({
  idx,
  item,
  isActive,
  isSubmenuOpen,
  onHover,
  onLeave,
  onClick,
  forbidNestedSubmenu,
}: MenuRowProps) {
  const trailing = forbidNestedSubmenu && item.trailing === "submenu"
    ? undefined
    : item.trailing;
  const showSubChevron = trailing === "submenu";
  const showExternal = trailing === "external";

  return (
    <button
      type="button"
      data-row-idx={idx}
      role="menuitem"
      disabled={item.disabled}
      onMouseEnter={item.disabled ? undefined : onHover}
      onMouseLeave={onLeave}
      onClick={onClick}
      // Explicit 6px radius, not a `rounded-*` token: the theme's radius
      // scale starts at 1rem, which on a row this short reads as a pill.
      // 6px is exactly concentric with the container — its 12px corner less
      // the 6px padding — so the hover fill traces the menu's own curve.
      className={[
        "flex w-full items-center gap-2 rounded-[6px] px-2 py-1.5 text-left transition-colors",
        item.disabled
          ? "opacity-40 cursor-default"
          : isActive || isSubmenuOpen
            ? "bg-foreground/10"
            : "hover:bg-foreground/5",
        item.danger ? "text-destructive" : "",
      ].join(" ")}
    >
      <span className="w-3.5 flex items-center justify-center">
        {item.leading === "check" && (
          <Check size={12} className="text-[#1db954]" />
        )}
      </span>
      {item.icon && (
        <span className="w-3.5 flex items-center justify-center opacity-80">
          {item.icon}
        </span>
      )}
      <span className="flex-1 truncate">{item.label}</span>
      {showSubChevron && (
        <ChevronRight size={12} className="opacity-60 -mr-0.5" />
      )}
      {showExternal && (
        <ExternalLink size={10} className="opacity-60 -mr-0.5" />
      )}
    </button>
  );
}
