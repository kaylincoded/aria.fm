import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  AlertTriangle,
  Check,
  Database,
  Link2,
  ListPlus,
  Loader2,
  Trash2,
  XCircle,
  Download,
  X,
} from "lucide-react";

// "warn" is recoverable trouble being worked on (the backend is away, a
// retry is running) (aria.fm-ry1t).
export type ToastKind = "error" | "info" | "warn";

// Icons are named, not passed as nodes, because callers in plain .ts modules
// (lib/menus/*) cannot hold JSX (aria.fm-ry1t). Errors share one icon
// deliberately; confirmations get distinct ones because the icon tells you
// WHICH thing succeeded.
export type ToastIcon =
  | "check"
  | "queue"
  | "link"
  | "trash"
  | "cache"
  | "download"
  | "spinner"
  | "error"
  | "warn";

const ICONS: Record<ToastIcon, { Glyph: typeof Check; className: string }> = {
  check: { Glyph: Check, className: "text-[#1db954]" },
  queue: { Glyph: ListPlus, className: "text-foreground/70" },
  link: { Glyph: Link2, className: "text-foreground/70" },
  trash: { Glyph: Trash2, className: "text-foreground/70" },
  cache: { Glyph: Database, className: "text-foreground/70" },
  download: { Glyph: Download, className: "text-foreground/70" },
  spinner: { Glyph: Loader2, className: "text-foreground/70 animate-spin" },
  error: { Glyph: XCircle, className: "text-destructive" },
  warn: { Glyph: AlertTriangle, className: "text-warning" },
};

// What a toast shows when the caller names no icon: the kind's own glyph.
const DEFAULT_ICON: Record<ToastKind, ToastIcon> = {
  error: "error",
  warn: "warn",
  info: "check",
};

// ToastHandle lets whoever raised a toast change or retract it afterwards
// (aria.fm-vaqs), e.g. withdrawing an error once the failure recovers
// (aria.fm-bjpa). Both are no-ops once the toast is gone.
export interface ToastHandle {
  // Replace the text (and optionally the kind) in place. A running
  // countdown restarts; a sticky one that has not seen the user stays sticky.
  update: (msg: string, kind?: ToastKind, icon?: ToastIcon) => void;
  dismiss: () => void;
}

interface Toast {
  id: number;
  msg: string;
  kind: ToastKind;
  icon: ToastIcon;
  // Sticky toasts have no countdown until the user is demonstrably present
  // — see the presence listener in the provider.
  sticky: boolean;
  // Sticky, and presence has been seen: now on a normal countdown.
  armed: boolean;
}

interface ToastCtx {
  push: (msg: string, kind?: ToastKind, icon?: ToastIcon) => ToastHandle;
  // pushSticky is for a message someone away from the machine must still
  // find when they come back. Presence (pointer move, key press, window
  // focus) only starts the usual countdown rather than dismissing, so a
  // stray twitch can't erase an unread message (aria.fm-vaqs).
  pushSticky: (msg: string, kind?: ToastKind, icon?: ToastIcon) => ToastHandle;
}

// The shape every module that only needs to RAISE a toast depends on,
// declared once so widening the signature touches one place (aria.fm-ry1t).
export type ToastFn = (
  msg: string,
  kind?: ToastKind,
  icon?: ToastIcon,
) => void;

const Ctx = createContext<ToastCtx | null>(null);

export function useToast(): ToastCtx {
  const c = useContext(Ctx);
  if (!c) throw new Error("useToast() outside <ToastProvider>");
  return c;
}

const TTL_MS = 5000;
// A sticky toast starts its countdown at the moment the user is first seen,
// i.e. before they have read it, so it gets longer than a routine error.
const STICKY_TTL_MS = 8000;

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  // Mirror for code that runs outside render (handles, presence listener).
  const toastsRef = useRef<Toast[]>([]);
  toastsRef.current = toasts;
  const nextId = useRef(0);
  // Live countdowns by toast id. The ttl rides along so update() can
  // re-arm a countdown with the same length it was given.
  const timers = useRef(new Map<number, { handle: number; ttl: number }>());

  const clearTimer = useCallback((id: number) => {
    const t = timers.current.get(id);
    if (!t) return;
    window.clearTimeout(t.handle);
    timers.current.delete(id);
  }, []);

  const remove = useCallback(
    (id: number) => {
      clearTimer(id);
      setToasts((t) => t.filter((x) => x.id !== id));
    },
    [clearTimer],
  );

  const startTimer = useCallback(
    (id: number, ttl: number) => {
      clearTimer(id);
      timers.current.set(id, {
        handle: window.setTimeout(() => remove(id), ttl),
        ttl,
      });
    },
    [clearTimer, remove],
  );

  // Nothing should fire into an unmounted provider.
  useEffect(() => {
    const map = timers.current;
    return () => {
      for (const t of map.values()) window.clearTimeout(t.handle);
      map.clear();
    };
  }, []);

  const handleFor = useCallback(
    (id: number): ToastHandle => ({
      update: (msg, kind, icon) => {
        if (!msg) return;
        setToasts((t) =>
          t.map((x) => {
            if (x.id !== id) return x;
            const nextKind = kind ?? x.kind;
            // An explicit icon wins; otherwise a kind change carries the new
            // kind's default glyph.
            const nextIcon =
              icon ?? (kind && kind !== x.kind ? DEFAULT_ICON[kind] : x.icon);
            return { ...x, msg, kind: nextKind, icon: nextIcon };
          }),
        );
        // Re-arm a running countdown so the new copy gets a full read. A
        // sticky toast still waiting on presence keeps waiting.
        const timer = timers.current.get(id);
        if (timer) startTimer(id, timer.ttl);
      },
      dismiss: () => remove(id),
    }),
    [remove, startTimer],
  );

  const add = useCallback(
    (
      msg: string,
      kind: ToastKind,
      sticky: boolean,
      icon?: ToastIcon,
    ): ToastHandle => {
      // Dedupe an identical toast still on screen (emitLoop re-fires the same
      // transient backend error every 2s). The handle refers to that one.
      const dup = toastsRef.current.find(
        (x) => x.msg === msg && x.kind === kind,
      );
      if (dup) return handleFor(dup.id);
      const id = ++nextId.current;
      setToasts((t) => [
        ...t,
        { id, msg, kind, icon: icon ?? DEFAULT_ICON[kind], sticky, armed: false },
      ]);
      if (!sticky) startTimer(id, TTL_MS);
      return handleFor(id);
    },
    [handleFor, startTimer],
  );

  const push = useCallback(
    (msg: string, kind: ToastKind = "error", icon?: ToastIcon): ToastHandle => {
      if (!msg) return NOOP_HANDLE;
      return add(msg, kind, false, icon);
    },
    [add],
  );

  const pushSticky = useCallback(
    (msg: string, kind: ToastKind = "error", icon?: ToastIcon): ToastHandle => {
      if (!msg) return NOOP_HANDLE;
      return add(msg, kind, true, icon);
    },
    [add],
  );

  // Presence: while any sticky toast is still waiting, the first sign of
  // the user starts its countdown (aria.fm-vaqs). Listeners are attached only
  // for that window.
  const awaitingPresence = toasts.some((t) => t.sticky && !t.armed);
  useEffect(() => {
    if (!awaitingPresence) return;
    const arm = () => {
      for (const t of toastsRef.current) {
        if (t.sticky && !t.armed) startTimer(t.id, STICKY_TTL_MS);
      }
      setToasts((list) =>
        list.map((x) => (x.sticky && !x.armed ? { ...x, armed: true } : x)),
      );
    };
    window.addEventListener("pointermove", arm, { passive: true });
    window.addEventListener("keydown", arm);
    window.addEventListener("focus", arm);
    return () => {
      window.removeEventListener("pointermove", arm);
      window.removeEventListener("keydown", arm);
      window.removeEventListener("focus", arm);
    };
  }, [awaitingPresence, startTimer]);

  const value = useMemo(() => ({ push, pushSticky }), [push, pushSticky]);

  return (
    <Ctx.Provider value={value}>
      {children}
      <div
        className="fixed top-4 right-4 z-50 flex flex-col gap-2 max-w-sm pointer-events-none"
        role="status"
        aria-live="polite"
      >
        {toasts.map((t) => (
          <div
            key={t.id}
            className={`pointer-events-auto px-3 py-2 rounded-md shadow-2xl text-xs border ${
              t.kind === "error"
                ? "bg-card border-destructive/60 text-destructive"
                : t.kind === "warn"
                  ? "bg-card border-warning/50 text-foreground"
                  : "bg-card border-border text-foreground"
            }`}
          >
            <div className="flex items-start gap-2">
              {/* Only the glyph carries the state color: colored body text on
                  a lingering toast reads as alarm. */}
              {(() => {
                const { Glyph, className } = ICONS[t.icon];
                return (
                  <Glyph
                    size={13}
                    className={`mt-0.5 flex-shrink-0 ${className}`}
                    aria-hidden
                  />
                );
              })()}
              <span className="flex-1 break-words">{t.msg}</span>
              <button
                onClick={() => remove(t.id)}
                className="p-0.5 -m-0.5 opacity-70 hover:opacity-100"
                aria-label="Dismiss"
              >
                <X size={12} />
              </button>
            </div>
          </div>
        ))}
      </div>
    </Ctx.Provider>
  );
}

// Returned for an empty message, which push drops silently, so callers never
// null-check a handle.
const NOOP_HANDLE: ToastHandle = { update: () => {}, dismiss: () => {} };
