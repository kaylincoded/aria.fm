import { useEffect, useMemo, useState } from "react";
import {
  HardDrive,
  Music,
  Settings as SettingsIcon,
  Sliders,
  User as UserIcon,
  Info,
  Trash2,
  X,
} from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import { useTrackArt } from "../lib/imageCache";
import type { AccountProfile } from "../types/spotify";
import type { CacheStats, Settings } from "../types/ui";
import { EmptyState } from "./EmptyState";
import { useToast } from "./Toast";

const REPO_URL = "https://gitlab.com/cmdly/aria.fm";

type Tab = "general" | "playback" | "account" | "cache" | "about";

interface Props {
  open: boolean;
  onClose: () => void;
}

// PreferencesModal is the in-app full-screen overlay that hosts the
// tabbed prefs UI. M3.3 ships only the Cache tab populated; the other
// four render an EmptyState pointing at M6.
//
// Loads settings + cache stats + settings.json path on open; remounting
// (re-opening) re-fetches so external changes (e.g. the user edited the
// file directly) show up.
export function PreferencesModal({ open, onClose }: Props) {
  const [tab, setTab] = useState<Tab>("cache");
  const [settings, setSettings] = useState<Settings | null>(null);
  const [stats, setStats] = useState<CacheStats | null>(null);
  const [settingsPath, setSettingsPath] = useState<string>("");
  const toast = useToast();

  useEffect(() => {
    if (!open) return;
    backend
      .GetSettings()
      .then(setSettings)
      .catch((e: unknown) =>
        toast.push(formatError(e)),
      );
    backend
      .GetCacheStats()
      .then(setStats)
      .catch(() => {});
    backend
      .SettingsPath()
      .then(setSettingsPath)
      .catch(() => setSettingsPath(""));
  }, [open, toast]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-30 flex items-center justify-center bg-black/60 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="Preferences"
        className="relative w-[720px] max-w-[90vw] h-[520px] max-h-[90vh] bg-card border border-border rounded-lg shadow-2xl flex overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <nav className="w-44 flex-shrink-0 bg-secondary/30 border-r border-border flex flex-col py-3 px-2 gap-0.5">
          <div className="px-3 py-2 mb-1 flex items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono">
            <SettingsIcon size={12} />
            <span>preferences</span>
          </div>
          <TabButton tab="general" current={tab} onClick={setTab} icon={<Sliders size={14} />} label="General" />
          <TabButton tab="playback" current={tab} onClick={setTab} icon={<Music size={14} />} label="Playback" />
          <TabButton tab="account" current={tab} onClick={setTab} icon={<UserIcon size={14} />} label="Account" />
          <TabButton tab="cache" current={tab} onClick={setTab} icon={<HardDrive size={14} />} label="Cache" />
          <TabButton tab="about" current={tab} onClick={setTab} icon={<Info size={14} />} label="About" />
        </nav>

        <div className="flex-1 min-w-0 flex flex-col">
          <header className="flex items-center justify-between px-5 py-3 border-b border-border">
            <h2 className="text-sm font-medium text-foreground/90 capitalize">
              {tabTitle(tab)}
            </h2>
            <button
              onClick={onClose}
              className="p-1 text-muted-foreground/80 hover:text-foreground transition"
              aria-label="Close preferences"
            >
              <X size={16} />
            </button>
          </header>

          <div className="flex-1 min-h-0 overflow-y-auto px-5 py-4">
            {tab === "cache" && (
              <CacheTab
                settings={settings}
                stats={stats}
                onChanged={(next) => {
                  setSettings(next);
                  backend.GetCacheStats().then(setStats).catch(() => {});
                }}
                onCleared={() => {
                  backend.GetCacheStats().then(setStats).catch(() => {});
                }}
              />
            )}
            {tab === "account" && <AccountTab />}
            {tab === "about" && <AboutTab />}
            {(tab === "general" || tab === "playback") && (
              <EmptyState
                icon={<SettingsIcon size={32} strokeWidth={1.25} />}
                title="Nothing to configure yet"
                hint={
                  tab === "general"
                    ? "Auto-update settings land here with the self-updater."
                    : "Playback options land here as audio knobs are exposed."
                }
              />
            )}
          </div>

          {settingsPath ? (
            <footer className="px-5 py-2 border-t border-border text-[10px] uppercase tracking-widest text-muted-foreground/50 font-mono truncate">
              {settingsPath}
            </footer>
          ) : null}
        </div>
      </div>
    </div>
  );
}

function tabTitle(tab: Tab): string {
  switch (tab) {
    case "general":
      return "General";
    case "playback":
      return "Playback";
    case "account":
      return "Account";
    case "cache":
      return "Cache";
    case "about":
      return "About";
  }
}

function TabButton({
  tab,
  current,
  onClick,
  icon,
  label,
}: {
  tab: Tab;
  current: Tab;
  onClick: (t: Tab) => void;
  icon: React.ReactNode;
  label: string;
}) {
  const active = current === tab;
  return (
    <button
      onClick={() => onClick(tab)}
      className={`flex items-center gap-2.5 px-3 py-1.5 rounded text-sm transition ${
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

const GIB = 1024 * 1024 * 1024;

// CacheTab owns the Audio Cache Limit slider + Apply + Clear Cache. The
// slider is in GiB integers (range 0–50, where 0 = Unlimited) for
// Spotix-parity; values are persisted in bytes.
function CacheTab({
  settings,
  stats,
  onChanged,
  onCleared,
}: {
  settings: Settings | null;
  stats: CacheStats | null;
  onChanged: (next: Settings) => void;
  onCleared: () => void;
}) {
  const persistedGiB = useMemo(
    () => bytesToGiB(settings?.cache.audio_limit_bytes ?? 0),
    [settings],
  );
  const [draftGiB, setDraftGiB] = useState<number>(persistedGiB);
  const [confirmingClear, setConfirmingClear] = useState(false);
  const [busy, setBusy] = useState(false);
  const toast = useToast();

  // Resync draft whenever settings re-load (modal re-open, or after Apply).
  useEffect(() => {
    setDraftGiB(persistedGiB);
  }, [persistedGiB]);

  const dirty = draftGiB !== persistedGiB;
  const draftBytes = draftGiB * GIB;

  const handleApply = async () => {
    setBusy(true);
    try {
      await backend.UpdateCacheLimit(draftBytes);
      onChanged({
        ...(settings ?? { cache: { audio_limit_bytes: 0 } }),
        cache: { audio_limit_bytes: draftBytes },
      });
      toast.push("Cache cap applied — restarting session", "info");
    } catch (e) {
      toast.push(formatError(e));
    } finally {
      setBusy(false);
    }
  };

  const handleClear = async () => {
    setBusy(true);
    try {
      await backend.ClearCache();
      onCleared();
      setConfirmingClear(false);
      toast.push("Cache cleared", "info");
    } catch (e) {
      toast.push(formatError(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-6">
      <section className="flex flex-col gap-2">
        <div className="flex items-baseline justify-between">
          <h3 className="text-sm font-medium text-foreground/90">Audio cache limit</h3>
          <span className="text-xs text-muted-foreground/80 font-mono">
            {formatGiBLabel(draftGiB)}
          </span>
        </div>
        <input
          type="range"
          min={0}
          max={50}
          step={1}
          value={draftGiB}
          onChange={(e) => setDraftGiB(Number(e.target.value))}
          disabled={busy}
          className="w-full accent-primary"
        />
        <div className="flex justify-between text-[10px] text-muted-foreground/50 font-mono uppercase tracking-widest">
          <span>0 — unlimited</span>
          <span>50 GiB</span>
        </div>
        <p className="text-xs text-muted-foreground/60 leading-relaxed mt-1">
          librespot LRU-evicts the oldest encrypted audio chunks once usage
          exceeds the cap. Applying restarts the playback session.
        </p>
        <div className="mt-2 flex gap-2">
          <button
            onClick={handleApply}
            disabled={!dirty || busy}
            className="px-4 py-1.5 text-sm bg-primary hover:bg-primary/90 text-primary-foreground disabled:opacity-30 disabled:cursor-not-allowed rounded transition"
          >
            Apply
          </button>
          {dirty ? (
            <button
              onClick={() => setDraftGiB(persistedGiB)}
              disabled={busy}
              className="px-3 py-1.5 text-sm text-muted-foreground/80 hover:text-foreground transition"
            >
              Reset
            </button>
          ) : null}
        </div>
      </section>

      <hr className="border-border" />

      <section className="flex flex-col gap-2">
        <h3 className="text-sm font-medium text-foreground/90">Storage</h3>
        {stats?.enabled ? (
          <div className="text-xs text-muted-foreground/80 font-mono">
            <div>
              used {formatBytes(stats.used_bytes)} · {stats.file_count} files
            </div>
            <div className="text-muted-foreground/50 truncate">{stats.path}</div>
          </div>
        ) : (
          <div className="text-xs text-muted-foreground/60">
            cache unavailable on this system
          </div>
        )}
        {confirmingClear ? (
          <div className="flex items-center gap-2 mt-1">
            <span className="text-xs text-foreground/80">
              Remove all cached audio? Active playback will restart.
            </span>
            <button
              onClick={handleClear}
              disabled={busy}
              className="px-3 py-1 text-xs bg-destructive hover:bg-destructive/90 text-destructive-foreground disabled:opacity-30 rounded transition"
            >
              Confirm
            </button>
            <button
              onClick={() => setConfirmingClear(false)}
              disabled={busy}
              className="px-3 py-1 text-xs text-muted-foreground/80 hover:text-foreground transition"
            >
              Cancel
            </button>
          </div>
        ) : (
          <button
            onClick={() => setConfirmingClear(true)}
            disabled={busy || !stats?.enabled}
            className="self-start flex items-center gap-1.5 px-3 py-1.5 text-xs text-muted-foreground/90 hover:text-foreground border border-border hover:border-border/80 disabled:opacity-30 rounded transition"
          >
            <Trash2 size={12} />
            Clear cache
          </button>
        )}
      </section>
    </div>
  );
}

function bytesToGiB(n: number): number {
  if (n <= 0) return 0;
  return Math.max(0, Math.round(n / GIB));
}

function formatGiBLabel(gib: number): string {
  if (gib <= 0) return "Unlimited";
  return `${gib} GiB`;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KiB`;
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MiB`;
  return `${(n / (1024 * 1024 * 1024)).toFixed(1)} GiB`;
}

// AccountTab shows the signed-in user's profile + a sign-out shortcut.
// Loads /v1/me on mount; the rest of the app already holds the session,
// so this is a read-only view plus the logout action.
function AccountTab() {
  const [profile, setProfile] = useState<AccountProfile | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const toast = useToast();
  const avatar = useTrackArt(profile?.images?.[0]?.url);

  useEffect(() => {
    let cancelled = false;
    backend
      .GetAccountProfile()
      .then((p) => {
        if (!cancelled) setProfile(p);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(formatError(e));
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (error) {
    return (
      <EmptyState
        icon={<UserIcon size={32} strokeWidth={1.25} />}
        title="Couldn't load account"
        hint={error}
      />
    );
  }
  if (!profile) {
    return (
      <div className="flex items-center gap-4">
        <div className="w-16 h-16 rounded-full bg-secondary animate-pulse" />
        <div className="flex flex-col gap-2">
          <div className="h-4 w-40 bg-secondary rounded animate-pulse" />
          <div className="h-3 w-28 bg-secondary/60 rounded animate-pulse" />
        </div>
      </div>
    );
  }

  const plan =
    profile.product === "premium"
      ? "Premium"
      : profile.product === "free"
        ? "Free"
        : profile.product || "—";

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center gap-4">
        {avatar ? (
          <img
            src={avatar}
            alt=""
            className="w-16 h-16 rounded-full object-cover shadow-lg"
          />
        ) : (
          <div className="w-16 h-16 rounded-full bg-secondary flex items-center justify-center">
            <UserIcon size={26} className="text-muted-foreground/60" />
          </div>
        )}
        <div className="min-w-0">
          <div className="text-lg text-foreground truncate">
            {profile.display_name || profile.id}
          </div>
          {profile.email && (
            <div className="text-xs text-muted-foreground/80 truncate">
              {profile.email}
            </div>
          )}
        </div>
      </div>

      <dl className="text-sm">
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">Plan</dt>
          <dd className="text-foreground/90">{plan}</dd>
        </div>
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">Country</dt>
          <dd className="text-foreground/90 tabular-nums">
            {profile.country || "—"}
          </dd>
        </div>
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">User ID</dt>
          <dd className="text-foreground/90 font-mono text-xs truncate max-w-[55%]">
            {profile.id}
          </dd>
        </div>
      </dl>

      <button
        onClick={async () => {
          if (signingOut) return;
          setSigningOut(true);
          try {
            await backend.SignOut();
          } catch (e) {
            toast.push(formatError(e, "Sign out failed"));
            setSigningOut(false);
          }
        }}
        disabled={signingOut}
        className="self-start px-4 py-1.5 text-xs border border-border hover:border-border/80 text-muted-foreground/90 hover:text-foreground rounded transition disabled:opacity-40"
      >
        {signingOut ? "Signing out…" : "Sign out"}
      </button>
    </div>
  );
}

// AboutTab shows version + project links + license. The self-update
// control (Check for updates) lands here with M6.2.
function AboutTab() {
  const [version, setVersion] = useState("");
  useEffect(() => {
    backend.GetVersion().then(setVersion).catch(() => {});
  }, []);

  return (
    <div className="flex flex-col gap-5">
      <div>
        <div className="text-xl font-light text-foreground">aria.fm</div>
        <div className="text-xs text-muted-foreground/70 font-mono tabular-nums mt-0.5">
          {version || "—"}
        </div>
      </div>
      <p className="text-sm text-muted-foreground/85 leading-relaxed">
        A native Spotify desktop client — Go + Wails3 + librespot, with
        FFI-first transport. MIT licensed.
      </p>
      <dl className="text-sm">
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">Repository</dt>
          <dd>
            <a
              href={REPO_URL}
              target="_blank"
              rel="noreferrer"
              className="text-primary hover:underline"
            >
              gitlab.com/cmdly/aria.fm
            </a>
          </dd>
        </div>
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">License</dt>
          <dd className="text-foreground/90">MIT</dd>
        </div>
      </dl>
    </div>
  );
}
