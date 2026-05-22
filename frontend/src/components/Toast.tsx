import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
} from "react";
import { X } from "lucide-react";

export type ToastKind = "error" | "info";

interface Toast {
  id: number;
  msg: string;
  kind: ToastKind;
}

interface ToastCtx {
  push: (msg: string, kind?: ToastKind) => void;
}

const Ctx = createContext<ToastCtx | null>(null);

export function useToast(): ToastCtx {
  const c = useContext(Ctx);
  if (!c) throw new Error("useToast() outside <ToastProvider>");
  return c;
}

const TTL_MS = 5000;

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const nextId = useRef(0);

  const remove = useCallback((id: number) => {
    setToasts((t) => t.filter((x) => x.id !== id));
  }, []);

  const push = useCallback(
    (msg: string, kind: ToastKind = "error") => {
      if (!msg) return;
      setToasts((t) => {
        // dedupe identical toast still on screen — common when emitLoop
        // re-fires the same transient backend error every 2s
        if (t.some((x) => x.msg === msg && x.kind === kind)) return t;
        const id = ++nextId.current;
        window.setTimeout(() => remove(id), TTL_MS);
        return [...t, { id, msg, kind }];
      });
    },
    [remove],
  );

  const value = useMemo(() => ({ push }), [push]);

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
            className={`pointer-events-auto px-3 py-2 rounded-md shadow-2xl text-xs border backdrop-blur ${
              t.kind === "error"
                ? "bg-destructive/15 border-destructive/40 text-destructive"
                : "bg-card/90 border-border text-foreground"
            }`}
          >
            <div className="flex items-start gap-2">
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
