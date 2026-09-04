import { useEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties } from "react";
import {
  Check,
  ChevronDown,
  HardDrive,
  Music,
  Settings as SettingsIcon,
  Sliders,
  User as UserIcon,
  Info,
  Trash2,
  X,
  Loader2,
  Check as CheckIcon,
} from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import { setHintMode } from "../lib/hintPrefs";
import { useTrackArt } from "../lib/imageCache";
import { peekAccountProfile } from "../lib/userContext";
import { isDarwinShell } from "../lib/platform";
import type { AccountProfile } from "../types/spotify";
import type { CacheStats, EQPreset, HotkeyHintMode, Settings, UpdateInfo, WhatsNewNotes } from "../types/ui";
import { EmptyState } from "./EmptyState";
import { Toggle } from "./Toggle";
import { useToast } from "./Toast";
import { WhatsNewContent } from "./WhatsNew";

const REPO_URL = "https://gitlab.com/cmdly/aria.fm";
const PRIVACY_URL = "https://aria.fm/privacy.html";

type Tab = "general" | "playback" | "account" | "cache" | "about";

interface Props {
  open: boolean;
  onClose: () => void;
}

// PreferencesModal is the in-app full-screen overlay that hosts the
// tabbed prefs UI. Opens on the first (General) tab.
//
// Loads settings + cache stats + settings.json path on open; remounting
// (re-opening) re-fetches so external changes (e.g. the user edited the
// file directly) show up.
export function PreferencesModal({ open, onClose }: Props) {
  const [tab, setTab] = useState<Tab>("general");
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
      className="fixed inset-0 z-30 flex items-center justify-center bg-black/75"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="Preferences"
        className="relative w-[720px] max-w-[90vw] h-[520px] max-h-[90vh] bg-card border border-border rounded-lg shadow-2xl flex flex-col sm:flex-row overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        {/* A 176px rail beside the content leaves ~230px for settings text on
            a phone, which wrapped body copy to one word per line. Below sm
            the rail lays down as a strip across the top: full width for the
            content, and the rail's empty tail below five tabs disappears
            with it (aria.fm-b0a4). */}
        <nav className="flex-shrink-0 bg-secondary/30 border-b sm:border-b-0 sm:border-r border-border flex flex-row items-center gap-1 sm:flex-col sm:w-44 sm:gap-0.5 py-2 sm:py-3 px-2 gap-0.5">
          {/* The rail's own caption. A horizontal strip is self-evident and
              the pane's name is already in the header beside it. */}
          <div className="hidden sm:flex px-3 py-2 mb-1 items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono">
            <SettingsIcon size={12} />
            <span>preferences</span>
          </div>
          <TabButton tab="general" current={tab} onClick={setTab} icon={<Sliders size={14} />} label="General" />
          <TabButton tab="playback" current={tab} onClick={setTab} icon={<Music size={14} />} label="Playback" />
          <TabButton tab="account" current={tab} onClick={setTab} icon={<UserIcon size={14} />} label="Account" />
          <TabButton tab="cache" current={tab} onClick={setTab} icon={<HardDrive size={14} />} label="Cache" />
          <TabButton tab="about" current={tab} onClick={setTab} icon={<Info size={14} />} label="About" />
          {/* Below sm the strip is the modal's top row, so close belongs
              here — top-right, where a dialog's close always is. The header
              below carries it at sm+, where the header is the top row. */}
          <button
            onClick={onClose}
            className="sm:hidden ml-auto self-center p-1 text-muted-foreground/80 hover:text-foreground transition"
            aria-label="Close preferences"
          >
            <X size={16} />
          </button>
        </nav>

        <div className="flex-1 min-w-0 flex flex-col">
          {/* Hidden below sm: the active tab names itself in the strip, so
              this row would repeat it and cost 44px of a phone's height. */}
          <header className="hidden sm:flex items-center justify-between px-5 py-3 border-b border-border">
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
            {tab === "general" && (
              <GeneralTab settings={settings} onChanged={setSettings} />
            )}
            {tab === "account" && <AccountTab />}
            {tab === "about" && <AboutTab />}
            {tab === "playback" && (
              <PlaybackTab settings={settings} onChanged={setSettings} />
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
      aria-label={label}
      title={label}
      aria-current={active ? "page" : undefined}
      className={`flex items-center gap-2.5 px-3 py-1.5 rounded text-sm transition ${
        active
          ? "bg-secondary text-foreground"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground"
      }`}
    >
      {icon}
      {/* Only the active tab is labelled below sm. Five labels can't fit
          across a phone, but an icon strip with nothing named makes you
          decode glyphs — naming just the current one costs one label's
          width and doubles as the pane title, which is why the header row
          above can go away entirely at that size. */}
      <span className={`${active ? "inline" : "hidden"} sm:inline`}>{label}</span>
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
        ...(settings ?? {
          cache: { audio_limit_bytes: 0 },
          update: { auto_check: true },
        }),
        cache: { audio_limit_bytes: draftBytes },
      });
      toast.push("Cache cap applied — restarting session", "info", "spinner");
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
      toast.push("Cache cleared", "info", "cache");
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
          Audio you've played is kept on disk, so hearing it again doesn't
          download it again. Past this size, whatever you played longest ago
          is deleted first. Changing the limit reconnects to Spotify, which
          stops playback for a moment.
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
  // Seed from the session cache (fetched + avatar-warmed at launch) so the
  // tab paints instantly. The direct fetch below only runs on the cold path
  // — the launch fetch failed — and doubles as its retry.
  const [profile, setProfile] = useState<AccountProfile | null>(
    () => peekAccountProfile() ?? null,
  );
  const [error, setError] = useState<string | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const toast = useToast();
  const avatar = useTrackArt(profile?.images?.[0]?.url);

  useEffect(() => {
    if (profile) return;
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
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

// GeneralTab hosts app-level preferences: the auto-check-for-updates
// toggle and the hotkey-hints mode.
function GeneralTab({
  settings,
  onChanged,
}: {
  settings: Settings | null;
  onChanged: (next: Settings) => void;
}) {
  const toast = useToast();
  const autoCheck = settings?.update?.auto_check ?? true;
  const whatsNewAuto = settings?.update?.whats_new_auto_show ?? true;
  const raw = settings?.ui?.hotkey_hints;
  const hintMode: HotkeyHintMode =
    raw === "always" || raw === "hold" || raw === "never" ? raw : "hold";

  const toggle = async () => {
    if (!settings) return;
    const next = !autoCheck;
    onChanged({ ...settings, update: { auto_check: next } });
    try {
      await backend.SetAutoCheckUpdates(next);
    } catch (e) {
      onChanged({ ...settings, update: { auto_check: autoCheck } });
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  const toggleWhatsNew = async () => {
    if (!settings) return;
    const next = !whatsNewAuto;
    onChanged({ ...settings, update: { ...settings.update, whats_new_auto_show: next } });
    try {
      await backend.SetWhatsNewAutoShow(next);
    } catch (e) {
      onChanged({ ...settings, update: { ...settings.update, whats_new_auto_show: whatsNewAuto } });
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  const applyHintMode = async (next: HotkeyHintMode) => {
    if (!settings || next === hintMode) return;
    onChanged({ ...settings, ui: { hotkey_hints: next } });
    setHintMode(next); // live — every KeyCaps reacts immediately
    try {
      await backend.SetHotkeyHints(next);
    } catch (e) {
      onChanged({ ...settings, ui: { hotkey_hints: hintMode } });
      setHintMode(hintMode);
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  const HINT_MODES: { mode: HotkeyHintMode; label: string }[] = [
    { mode: "always", label: "Always" },
    { mode: "hold", label: `While holding ${isDarwinShell() ? "⌘" : "Ctrl"}` },
    { mode: "never", label: "Never" },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">
            Check for updates on launch
          </span>
          <span className="text-xs text-muted-foreground/70">
            Quietly checks GitLab releases when aria.fm starts. Manual checks in
            About work either way.
          </span>
        </div>
        <div className="mt-0.5">
          <Toggle
            checked={autoCheck}
            onChange={() => toggle()}
            label="Check for updates on launch"
          />
        </div>
      </div>

      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">
            Show What's New after updates
          </span>
          <span className="text-xs text-muted-foreground/70">
            A short summary of what changed, once per version. Always
            reachable from About.
          </span>
        </div>
        <div className="mt-0.5">
          <Toggle
            checked={whatsNewAuto}
            onChange={() => toggleWhatsNew()}
            label="Show What's New after updates"
          />
        </div>
      </div>

      <StatsfmConnection />

      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">Hotkey hints</span>
          <span className="text-xs text-muted-foreground/70">
            The key caps next to Library, Search, Queue and in the command
            palette.
          </span>
        </div>
        {/* Segmented control: a recessed track holding all three options,
            selected segment raised — the same physical track-and-thumb
            grammar as the Toggle above it. Loose text options read as a tab
            strip, which is view chrome, not a value picker. */}
        <div
          className="mt-0.5 flex flex-shrink-0 rounded-lg border border-border bg-background/60 p-0.5"
          role="radiogroup"
          aria-label="Hotkey hints"
        >
          {HINT_MODES.map(({ mode, label }) => (
            <button
              key={mode}
              role="radio"
              aria-checked={hintMode === mode}
              onClick={() => applyHintMode(mode)}
              className={`px-2.5 py-1 text-xs rounded-md transition whitespace-nowrap ${
                hintMode === mode
                  ? "bg-secondary text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

// AboutTab shows version + project links + license + the manual
// self-update control.
function AboutTab() {
  const [version, setVersion] = useState("");
  const [checking, setChecking] = useState(false);
  const [info, setInfo] = useState<UpdateInfo | null>(null);
  const [applying, setApplying] = useState(false);
  const [applied, setApplied] = useState(false);
  const [managed, setManaged] = useState(false);
  // What's New on-demand entry (aria.fm-7lx1): notes for the running
  // version, shown inline regardless of the auto-show toggle or prior
  // dismissal. null = no notes authored (dev builds) = no entry point.
  const [notes, setNotes] = useState<WhatsNewNotes | null>(null);
  const [showNotes, setShowNotes] = useState(false);
  const toast = useToast();

  useEffect(() => {
    backend.GetVersion().then(setVersion).catch(() => {});
    backend.IsManagedInstall().then(setManaged).catch(() => {});
    backend.GetWhatsNew().then(setNotes).catch(() => {});
  }, []);

  const check = async () => {
    if (checking) return;
    setChecking(true);
    setInfo(null);
    try {
      setInfo(await backend.CheckForUpdate());
    } catch (e) {
      toast.push(formatError(e, "Update check failed"));
    } finally {
      setChecking(false);
    }
  };

  const apply = async () => {
    if (!info?.download_url || applying) return;
    setApplying(true);
    try {
      await backend.ApplyUpdate(info.download_url);
      setApplied(true);
    } catch (e) {
      toast.push(formatError(e, "Update failed"));
    } finally {
      setApplying(false);
    }
  };

  if (showNotes && notes) {
    return (
      <div className="flex flex-col gap-4">
        <button
          onClick={() => setShowNotes(false)}
          className="self-start text-xs text-muted-foreground/80 hover:text-foreground transition"
        >
          ← Back
        </button>
        <WhatsNewContent notes={notes} />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-5">
      <div>
        <div className="text-xl font-light text-foreground">aria.fm</div>
        <div className="text-xs text-muted-foreground/70 font-mono tabular-nums mt-0.5">
          {version || "—"}
        </div>
        {notes && (
          <button
            onClick={() => setShowNotes(true)}
            className="mt-1.5 text-xs text-primary hover:underline"
          >
            What's new in {notes.version}
          </button>
        )}
      </div>
      <p className="text-sm text-muted-foreground/85 leading-relaxed">
        A native Spotify desktop client, built on librespot. MIT licensed.
      </p>

      {managed ? (
        <p className="text-xs text-muted-foreground/80">
          Updates are managed by your package manager.
        </p>
      ) : (
        <div className="flex flex-col gap-2">
        <div className="flex items-center gap-3">
          <button
            onClick={check}
            disabled={checking || applying}
            className="px-4 py-1.5 text-xs border border-border hover:border-border/80 text-muted-foreground/90 hover:text-foreground rounded transition disabled:opacity-40"
          >
            {checking ? "Checking…" : "Check for updates"}
          </button>
          {info && !info.available && !applied && (
            <span className="text-xs text-muted-foreground/80">
              You're up to date.
            </span>
          )}
        </div>

        {info?.available && !applied && (
          <div className="flex items-center gap-3">
            <span className="text-xs text-foreground/90">
              {info.version} available
            </span>
            <button
              onClick={apply}
              disabled={applying}
              className="px-4 py-1.5 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition disabled:opacity-40"
            >
              {applying ? "Downloading…" : "Download & install"}
            </button>
          </div>
        )}
        {applied && (
          <span className="text-xs text-[#1db954]">
            {info?.method === "installer"
              ? "Installer launched — follow it to finish updating."
              : "Update installed — restart aria.fm to finish."}
          </span>
        )}
        </div>
      )}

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
        <div className="flex justify-between py-2 border-b border-border">
          <dt className="text-muted-foreground/80">Privacy</dt>
          <dd>
            <a
              href={PRIVACY_URL}
              target="_blank"
              rel="noreferrer"
              className="text-primary hover:underline"
            >
              aria.fm/privacy
            </a>
          </dd>
        </div>
      </dl>
    </div>
  );
}

// PlaybackTab hosts the local audio-pipeline knobs: the 10-band
// parametric EQ (aria.fm-q47y). Presets + band frequencies come from the
// Go backend (the canonical spec); this tab only renders them. Slider
// drags update local state immediately and persist on a trailing-edge
// debounce — SetEQ writes settings.json on every call, and a 60 Hz drag
// would hammer the disk (same lesson as the volume slider's
// scheduleVolumePersist).
function PlaybackTab({
  settings,
  onChanged,
}: {
  settings: Settings | null;
  onChanged: (next: Settings) => void;
}) {
  const toast = useToast();
  const [presets, setPresets] = useState<EQPreset[]>([]);
  const [bands, setBands] = useState<number[]>([]);
  const persistTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const eq = settings?.audio?.eq;
  const enabled = eq?.enabled ?? false;
  const preset = eq?.preset ?? "flat";
  const gains = eq?.gains ?? Array(10).fill(0);

  useEffect(() => {
    backend.GetEQPresets().then(setPresets).catch(() => {});
    backend.GetEQBands().then(setBands).catch(() => {});
  }, []);
  useEffect(() => () => {
    if (persistTimer.current) clearTimeout(persistTimer.current);
  }, []);

  const commit = (nextEnabled: boolean, nextPreset: string, nextGains: number[]) => {
    if (!settings) return;
    onChanged({
      ...settings,
      audio: {
        volume_percent: settings.audio?.volume_percent ?? 100,
        eq: { enabled: nextEnabled, preset: nextPreset, gains: nextGains },
      },
    });
    if (persistTimer.current) clearTimeout(persistTimer.current);
    persistTimer.current = setTimeout(() => {
      backend
        .SetEQ(nextEnabled, nextPreset, nextGains)
        .catch((e) => toast.push(formatError(e, "Couldn't save EQ")));
    }, 250);
  };

  const toggle = (next: boolean) => {
    commit(next, preset, gains);
  };

  const applyPreset = (name: string) => {
    const p = presets.find((x) => x.name === name);
    if (!p) return;
    commit(enabled, name, p.gains);
  };

  const setBand = (i: number, db: number) => {
    const next = gains.map((g, j) => (j === i ? db : g));
    commit(enabled, "custom", next);
  };

  const bandLabel = (f: number) =>
    f >= 1000 ? `${f / 1000}k` : `${Math.round(f)}`;

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">Equalizer</span>
          <span className="text-xs text-muted-foreground/70">
            10-band parametric EQ on local playback. Off leaves the audio
            untouched.
          </span>
        </div>
        <div className="mt-0.5">
          <Toggle checked={enabled} onChange={toggle} label="Equalizer" />
        </div>
      </div>

      {enabled ? (
        <>
          <div className="flex items-center justify-between gap-4">
            <span className="text-sm text-foreground/90">Preset</span>
            <PresetSelect
              value={preset}
              options={
                preset === "custom" || !presets.some((p) => p.name === preset)
                  ? ["custom", ...presets.map((p) => p.name)]
                  : presets.map((p) => p.name)
              }
              onChange={applyPreset}
            />
          </div>

          {/* Fader strip: dB scale on the left, then one vertical fader
              per band, classic graphic-EQ layout. The filled span runs
              from the 0 dB midpoint to the thumb (center-detent), via
              --fill-from/--fill-to. */}
          <div className="flex items-start gap-1.5">
            <div className="relative h-[120px] w-8 flex-shrink-0 text-[10px] font-mono text-muted-foreground/70">
              <span className="absolute -top-1.5 right-0">+12</span>
              <span className="absolute top-1/2 right-0 -translate-y-1/2">0</span>
              <span className="absolute -bottom-1.5 right-0">−12</span>
            </div>
            {gains.map((g, i) => {
              // Map dB (-12…+12) to a percent span from the 0 dB midpoint.
              // The tooltip hangs on this wrapper, not on the input. .eq-fader
              // sets direction:rtl — the recipe that puts max at the top of a
              // vertical range input — and a native title tooltip inherits the
              // element's base direction, so bidi reordering rendered
              // "500 Hz: -2.0 dB" as "Hz: -2.0 dB 500". The wrapper is plain
              // LTR; hovering the frequency label now shows it too.
              const off = (g / 24) * 100;
              const from = 50 + Math.min(0, off);
              const to = 50 + Math.max(0, off);
              return (
                <div
                  key={i}
                  className="flex flex-col items-center gap-1"
                  title={`${bandLabel(bands[i] ?? 0)} Hz: ${g > 0 ? `+${g.toFixed(1)}` : g.toFixed(1)} dB`}
                >
                  <input
                    type="range"
                    min={-12}
                    max={12}
                    step={0.5}
                    value={g}
                    onChange={(e) => setBand(i, Number(e.target.value))}
                    className="eq-fader"
                    style={{
                      "--fill-from": `${from}%`,
                      "--fill-to": `${to}%`,
                    } as CSSProperties}
                    aria-label={`${bandLabel(bands[i] ?? 0)} Hz gain`}
                  />
                  <span className="text-[10px] text-muted-foreground/70 font-mono">
                    {bandLabel(bands[i] ?? 0)}
                  </span>
                </div>
              );
            })}
          </div>
        </>
      ) : null}
    </div>
  );
}


// PresetSelect is a listbox styled like the app's context menus, replacing the
// native <select> the EQ preset used to be.
//
// The native control was the only one in the app, and it was the only surface
// that didn't look like aria: the popup is an OS-level menu, so it rendered
// square with a system-blue selection over an otherwise black, fully rounded
// UI. `color-scheme: dark` is the documented lever for that popup and it does
// not take on this Linux Chromium build, and even where it works it cannot
// give the list rounded corners or a brand-coloured selection. <option> is not
// styleable the way ordinary elements are, so matching the design system means
// not using the native picker at all.
//
// Chromium 135+ can style the real thing via `appearance: base-select`, which
// would keep native semantics for free. Deliberately not used: it is new
// enough that behaviour still varies, and this component is small.
//
// Styling tracks ContextMenu.tsx (bg-card, border-border, rounded-md,
// shadow-2xl, hover:bg-foreground/5) so the two read as the same control.
function PresetSelect({
  value,
  options,
  onChange,
}: {
  value: string;
  options: string[];
  onChange: (next: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);

  // Dismiss on Escape or on a click outside. Both listeners are only mounted
  // while open, so a closed select costs nothing. Escape is captured so it
  // closes the list rather than the whole Preferences modal.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setOpen(false);
      }
    };
    const onPointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("keydown", onKey, true);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey, true);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label="EQ preset"
        onClick={() => setOpen((o) => !o)}
        className="flex min-w-[8.5rem] cursor-pointer items-center justify-between gap-2 rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs text-foreground hover:border-muted-foreground/40"
      >
        <span className="truncate">{presetLabel(value)}</span>
        <ChevronDown
          size={12}
          className={`shrink-0 opacity-60 transition-transform ${open ? "rotate-180" : ""}`}
        />
      </button>

      {open ? (
        <div
          role="listbox"
          aria-label="EQ preset"
          // No max-height/overflow: the list is a bounded set — the nine
          // presets in eq.Presets() plus an optional "Custom" row — which at
          // ~28px a row is comfortably shorter than the modal. An arbitrary cap
          // here clipped it by about a row, so the only thing scrolling revealed
          // was the container's own padding. If the Go preset table ever grows
          // past what fits, that is the point to add real placement logic
          // rather than to reinstate a magic number.
          className="absolute right-0 z-10 mt-1 min-w-full rounded-md border border-border bg-card py-1 text-xs text-foreground shadow-2xl"
        >
          {options.map((name) => {
            const selected = name === value;
            return (
              <button
                key={name}
                type="button"
                role="option"
                aria-selected={selected}
                onClick={() => {
                  onChange(name);
                  setOpen(false);
                }}
                // Selected uses a tinted brand wash rather than a solid fill —
                // at full saturation a highlight bar this size shouts, and the
                // rest of the app tints (active library row) instead of filling.
                className={`flex w-full cursor-pointer items-center justify-between gap-3 px-2.5 py-1.5 text-left ${
                  selected
                    ? "bg-primary/15 text-primary"
                    : "text-foreground hover:bg-foreground/5"
                }`}
              >
                <span className="truncate">{presetLabel(name)}</span>
                {selected ? <Check size={12} className="shrink-0" /> : null}
              </button>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}

// "hip-hop" -> "Hip Hop". Preset names are lowercase kebab on the Go side.
function presetLabel(name: string): string {
  return name
    .split("-")
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(" ");
}


// StatsfmLogo is the stats.fm bar-chart mark, recreated as inline SVG in the
// brand green so the Connect button reads as a real service connection (like
// a "Sign in with…" button) rather than a generic glyph.
function StatsfmLogo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <rect x="3" y="9" width="4.5" height="12" rx="1.6" fill="#1ED760" />
      <rect x="9.75" y="4" width="4.5" height="17" rx="1.6" fill="#1ED760" />
      <rect x="16.5" y="13" width="4.5" height="8" rx="1.6" fill="#1ED760" />
    </svg>
  );
}

// StatsfmConnection is the stats.fm integration control (bead aria.fm-dakj).
// It's a small state machine: not connected → a "Connect stats.fm" button;
// while the login window is open → a waiting state; connected → a sync toggle
// plus a Disconnect action. The local play log is recorded regardless of any
// of this — this only governs the outbound push.
function StatsfmConnection() {
  const toast = useToast();
  const [status, setStatus] = useState<backend.StatsfmStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [connecting, setConnecting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const refresh = async () => {
    try {
      setStatus(await backend.GetStatsfmStatus());
    } catch {
      setStatus(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void refresh();
  }, []);

  const connect = async () => {
    setConnecting(true);
    try {
      const info = await backend.GetStatsfmAuthInfo();
      const token = await backend.connectStatsfm(info);
      const next = await backend.SetStatsfmToken(token);
      setStatus(next);
    } catch (e) {
      // A user-closed window is a cancel, not an error worth shouting about.
      const msg = e instanceof Error ? e.message : String(e);
      if (!/closed/i.test(msg)) toast.push(formatError(e, "Couldn't connect stats.fm"));
    } finally {
      setConnecting(false);
    }
  };

  const disconnect = async () => {
    setBusy(true);
    try {
      await backend.DisconnectStatsfm();
      setStatus({
        connected: false,
        display_name: "",
        is_plus: false,
        sync_enabled: false,
        token_stale: false,
      });
    } catch (e) {
      toast.push(formatError(e, "Couldn't disconnect"));
    } finally {
      setBusy(false);
    }
  };

  const toggleSync = async () => {
    if (!status) return;
    const next = !status.sync_enabled;
    setStatus({ ...status, sync_enabled: next });
    try {
      await backend.SetStatsfmEnabled(next);
    } catch (e) {
      setStatus({ ...status, sync_enabled: !next });
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  const syncNow = async () => {
    setSyncing(true);
    try {
      const n = await backend.SyncStatsfmNow();
      toast.push(n > 0 ? `Synced ${n} play${n === 1 ? "" : "s"} to stats.fm` : "Nothing new to sync");
    } catch (e) {
      toast.push(formatError(e, "Sync failed"));
    } finally {
      setSyncing(false);
    }
  };

  const connected = status?.connected ?? false;
  const stale = status?.token_stale ?? false;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">stats.fm</span>
          <span className="text-xs text-muted-foreground/70">
            aria.fm keeps a local play history. Connect stats.fm to sync it to
            your account.
          </span>
        </div>

        <div className="mt-0.5 flex shrink-0 items-center gap-3">
          {loading ? (
            <Loader2 size={15} className="animate-spin text-muted-foreground/60" />
          ) : connecting ? (
            <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground/80">
              <Loader2 size={13} className="animate-spin" />
              Waiting for stats.fm…
            </span>
          ) : connected ? (
            <Toggle
              checked={status?.sync_enabled ?? false}
              onChange={() => toggleSync()}
              label="Sync plays to stats.fm"
            />
          ) : (
            <button
              onClick={() => connect()}
              className="inline-flex items-center gap-2 whitespace-nowrap px-3 py-1.5 text-xs font-medium rounded-md border border-border bg-foreground/[0.04] text-foreground/90 hover:bg-foreground/[0.1] hover:border-foreground/25 active:bg-foreground/[0.13] transition-colors"
            >
              <StatsfmLogo className="h-3.5 w-3.5" />
              {stale ? "Reconnect stats.fm" : "Connect stats.fm"}
            </button>
          )}
        </div>
      </div>

      {connected && (
        <div className="flex items-center justify-between gap-4 pl-0">
          <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground/80">
            <CheckIcon size={13} className="text-green-400/80" />
            Connected as {status?.display_name || "your account"}
            {status && !status.is_plus && (
              <span className="text-amber-400/80"> · stats.fm Plus required to import</span>
            )}
          </span>
          <div className="flex items-center gap-3">
            <button
              onClick={() => syncNow()}
              disabled={syncing}
              className="text-xs text-muted-foreground/70 hover:text-foreground/90 transition disabled:opacity-40"
            >
              {syncing ? "Syncing…" : "Sync now"}
            </button>
            <button
              onClick={() => disconnect()}
              disabled={busy}
              className="text-xs text-muted-foreground/70 hover:text-foreground/90 transition disabled:opacity-40"
            >
              Disconnect
            </button>
          </div>
        </div>
      )}

      {stale && !connecting && (
        <span className="text-xs text-amber-400/80">
          Your stats.fm session expired — reconnect to keep syncing.
        </span>
      )}
      {status?.error && !connected && !connecting && (
        <span className="text-xs text-muted-foreground/60">
          Couldn't reach stats.fm just now.
        </span>
      )}

    </div>
  );
}
