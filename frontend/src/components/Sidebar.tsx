import { Library, ListMusic, LogIn, LogOut, Radio, Search } from "lucide-react";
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
  onStartConnect: () => void;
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
  onStartConnect,
}: Props) {
  return (
    <aside className="w-56 flex-shrink-0 bg-neutral-900 border-r border-neutral-800 flex flex-col">
      <div className="px-4 py-4 border-b border-neutral-800">
        <h1 className="text-xl font-light tracking-tight">aria.fm</h1>
        <p className="text-[10px] uppercase tracking-widest text-neutral-600 mt-0.5">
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

        {signedIn && connectState === "idle" && (
          <button
            onClick={onStartConnect}
            disabled={busy}
            className="mt-3 mx-2 flex items-center justify-center gap-2 px-3 py-1.5 text-xs bg-blue-600 hover:bg-blue-500 disabled:opacity-40 rounded transition"
          >
            <Radio size={12} />
            Start Connect
          </button>
        )}
      </nav>

      <div className="px-4 py-3 border-t border-neutral-800 flex flex-col gap-2">
        <div className="flex items-center gap-2 text-[10px] uppercase tracking-widest text-neutral-500 font-mono">
          <span>auth:{signedIn ? "ok" : "—"}</span>
          <span>·</span>
          <span className="truncate">{connectLabel(connectState)}</span>
        </div>
        {signedIn ? (
          <button
            onClick={onSignOut}
            disabled={busy}
            className="flex items-center gap-1.5 text-xs text-neutral-500 hover:text-neutral-200 disabled:opacity-40 transition"
          >
            <LogOut size={12} />
            sign out
          </button>
        ) : (
          <button
            onClick={onSignIn}
            disabled={busy}
            className="flex items-center justify-center gap-2 px-3 py-2 text-sm bg-emerald-600 hover:bg-emerald-500 disabled:opacity-40 rounded transition"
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
    case "advertising":
      return "waiting";
    case "paired":
      return "paired";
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
          ? "bg-neutral-800 text-white"
          : "text-neutral-400 hover:bg-neutral-800/60 hover:text-neutral-100"
      }`}
    >
      {icon}
      <span>{label}</span>
    </button>
  );
}
