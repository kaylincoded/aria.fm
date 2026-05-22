import { Library, ListMusic, LogIn, LogOut, Search } from "lucide-react";
import type { ConnectState, Page } from "../types/ui";

interface Props {
  version: string;
  currentPage: Page;
  onNavigate: (page: Page) => void;
  onToggleQueue: () => void;
  queueOpen: boolean;
  signedIn: boolean;
  connectState: ConnectState;
  busy: boolean;
  onSignIn: () => void;
  onSignOut: () => void;
}

export function Sidebar({
  version,
  currentPage,
  onNavigate,
  onToggleQueue,
  queueOpen,
  signedIn,
  connectState,
  busy,
  onSignIn,
  onSignOut,
}: Props) {
  return (
    <aside className="w-56 flex-shrink-0 bg-card border-r border-border flex flex-col">
      <div className="px-4 py-4 border-b border-border">
        <h1 className="text-xl font-light tracking-tight">aria.fm</h1>
        <p className="text-[10px] uppercase tracking-widest text-muted-foreground/60 mt-0.5">
          v{version}
        </p>
      </div>

      <nav className="flex-1 px-2 py-3 flex flex-col gap-0.5">
        <NavButton
          icon={<Library size={16} />}
          label="Library"
          active={currentPage === "library"}
          disabled={!signedIn}
          onClick={() => onNavigate("library")}
        />
        <NavButton
          icon={<Search size={16} />}
          label="Search"
          active={currentPage === "search"}
          disabled={!signedIn}
          onClick={() => onNavigate("search")}
        />
        <NavButton
          icon={<ListMusic size={16} />}
          label="Queue"
          active={queueOpen}
          disabled={!signedIn}
          onClick={onToggleQueue}
        />
      </nav>

      <div className="px-4 py-3 border-t border-border flex flex-col gap-2">
        <div className="flex items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/80 font-mono">
          <span>auth:{signedIn ? "ok" : "—"}</span>
          <span>·</span>
          <span className="truncate">{connectLabel(connectState)}</span>
        </div>
        {signedIn ? (
          <button
            onClick={onSignOut}
            disabled={busy}
            className="flex items-center gap-1.5 text-xs text-muted-foreground/80 hover:text-foreground/90 disabled:opacity-40 transition"
          >
            <LogOut size={12} />
            sign out
          </button>
        ) : (
          <button
            onClick={onSignIn}
            disabled={busy}
            className="flex items-center justify-center gap-2 px-3 py-2 text-sm bg-primary hover:bg-primary/90 disabled:opacity-40 rounded transition"
          >
            <LogIn size={14} />
            Sign in
          </button>
        )}
      </div>
    </aside>
  );
}

function connectLabel(state: ConnectState): string {
  switch (state) {
    case "idle":
      return "off";
    case "credentials":
      return "starting";
    case "connected":
      return "ready";
    case "playing":
      return "active";
    case "ended":
      return "stopped";
    case "error":
      return "error";
  }
}

function NavButton({
  icon,
  label,
  active,
  disabled,
  onClick,
}: {
  icon: React.ReactNode;
  label: string;
  active: boolean;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={`flex items-center gap-2.5 px-3 py-1.5 rounded text-sm transition disabled:opacity-30 disabled:cursor-not-allowed ${
        active
          ? "bg-secondary text-foreground"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
      }`}
    >
      {icon}
      <span>{label}</span>
    </button>
  );
}
