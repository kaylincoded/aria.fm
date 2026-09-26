import { useEffect, useMemo, useRef, useState } from "react";
import { canRestart, restartShell } from "../lib/shellRestart";
import type { CSSProperties } from "react";
import {
  Check,
  ChevronDown,
  HardDrive,
  Minus,
  Plus,
  Image as ImageIcon,
  Music,
  Palette,
  Settings as SettingsIcon,
  Sliders,
  User as UserIcon,
  Info,
  Trash2,
  X,
} from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import { setHintMode } from "../lib/hintPrefs";
import { applyTheme, pageHost } from "../lib/theme/apply";
import { setBackdropVersion, useBackdropURL } from "../lib/backdropSource";
import {
  ACCEPTED_TYPES,
  MAX_UPLOAD_BYTES,
  removeBackdrop,
  uploadBackdrop,
} from "../lib/theme/backdropUpload";
import { NATIVE_THEME, resolveTheme, themeChoices } from "../lib/theme/preference";
import { useTrackArt } from "../lib/imageCache";
import { peekAccountProfile } from "../lib/userContext";
import { isDarwinShell } from "../lib/platform";
import * as zoom from "../lib/zoom";
import type { AccountProfile } from "../types/spotify";
import type { CacheStats, EQPreset, HotkeyHintMode, Settings, UpdateInfo, WhatsNewNotes } from "../types/ui";
import { EmptyState } from "./EmptyState";
import { Toggle } from "./Toggle";
import { useToast } from "./Toast";
import { WhatsNewContent } from "./WhatsNew";
import { FadeImg } from "./FadeImg";

const REPO_URL = "https://gitlab.com/cmdly/aria.fm";
const PRIVACY_URL = "https://aria.fm/privacy.html";

type Tab = "general" | "appearance" | "playback" | "account" | "cache" | "about";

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
      className="fixed inset-0 z-30 flex items-center justify-center bg-scrim/75"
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
            with it (aria.fm-b0a4).

            items-center is the strip's, and has to be released for the
            column: stretched, the tabs fill the rail and their icons share
            one axis, and the active fill spans the row it selects instead of
            floating as a chip sized to its own label (aria.fm-p5no). */}
        <nav className="flex-shrink-0 bg-secondary/30 border-b sm:border-b-0 sm:border-r border-border flex flex-row items-center gap-1 sm:flex-col sm:items-stretch sm:w-44 sm:gap-0.5 py-2 sm:py-3 px-2">
          {/* The rail's own caption. A horizontal strip is self-evident and
              the pane's name is already in the header beside it. */}
          <div className="hidden sm:flex px-3 py-2 mb-1 items-center gap-2 text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono">
            <SettingsIcon size={12} />
            <span>preferences</span>
          </div>
          <TabButton tab="general" current={tab} onClick={setTab} icon={<Sliders size={14} />} label="General" />
          <TabButton tab="appearance" current={tab} onClick={setTab} icon={<Palette size={14} />} label="Appearance" />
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

        {/* min-h-0 as well as min-w-0: at sm+ the dialog is a ROW and the width
            guard is the one that matters, but below sm it is a COLUMN, and
            without min-h-0 this child refuses to shrink below its content's
            min-content height. The Playback tab is the one with enough content
            to hit it — narrow enough and the EQ block wraps taller than the
            520px dialog — so the column overflowed and the dialog's
            overflow-hidden cut the settings-path footer in half
            (aria.fm-34hv). */}
        <div className="flex-1 min-w-0 min-h-0 flex flex-col">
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
            {tab === "appearance" && (
              <AppearanceTab settings={settings} onChanged={setSettings} />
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
    case "appearance":
      return "Appearance";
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
            {/* The breakdown, because a single total is a number the user
                cannot act on: 600 MB of cover art and 600 MB of audio call
                for different responses, and until now neither was visible
                at all (aria.fm-5eld). */}
            {stats.parts?.length ? (
              <ul className="mt-1 text-muted-foreground/60">
                {stats.parts.map((p) => (
                  <li key={p.name}>
                    {p.name} {formatBytes(p.used_bytes)}
                    {p.limit_bytes > 0 ? ` / ${formatBytes(p.limit_bytes)}` : ""}
                  </li>
                ))}
              </ul>
            ) : null}
            <div className="mt-1 text-muted-foreground/50 truncate">{stats.path}</div>
          </div>
        ) : (
          <div className="text-xs text-muted-foreground/60">
            cache unavailable on this system
          </div>
        )}
        {confirmingClear ? (
          <div className="flex items-center gap-2 mt-1">
            <span className="text-xs text-foreground/80">
              Remove all cached audio, cover art and metadata? Active playback
              will restart.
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
          <FadeImg
            src={avatar}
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
// Display scale (aria.fm-js84). The keyboard already does this — mod +/-/0 —
// but a chord nobody is told about is a feature only its author has. The row
// is the discoverable half: it names the setting, shows the current value,
// and carries the way back to 100%.
//
// Reset lives in a fixed-width slot rather than appearing beside the stepper,
// so the stepper doesn't jump sideways the moment you leave the default. It
// shows only off-default: at 100% there is nothing to reset, and a permanent
// dead control teaches people to ignore that spot.
function DisplayScaleRow() {
  const [factor, setFactor] = useState(zoom.get());
  useEffect(() => zoom.subscribe(setFactor), []);
  const supported = zoom.supported();
  const atMin = factor <= zoom.ZOOM_STEPS[0];
  const atMax = factor >= zoom.ZOOM_STEPS[zoom.ZOOM_STEPS.length - 1];
  const mod = isDarwinShell() ? "⌘" : "Ctrl";

  return (
    <div className="flex items-start justify-between gap-4">
      <div className="flex flex-col">
        <span className="text-sm text-foreground/90">Display scale</span>
        <span className="text-xs text-muted-foreground/70">
          {supported
            ? `Everything grows together — text, art and controls. ${mod} + and ${mod} − anywhere in the app.`
            : "Your browser's own zoom controls this when aria.fm runs in a tab."}
        </span>
      </div>
      <div className="mt-0.5 flex flex-shrink-0 items-center gap-2">
        <div className="flex w-14 justify-end">
          {supported && factor !== zoom.DEFAULT_ZOOM ? (
            <button
              onClick={() => zoom.reset()}
              className="icon-press text-xs text-muted-foreground hover:text-foreground"
            >
              {/* A bare text node cannot carry the press scale, and it must
                  not sit on the button — see .icon-press in globals.css. */}
              <span className="press">Reset</span>
            </button>
          ) : null}
        </div>
        {/* Same recessed track as the hotkey-hint segmented control, holding
            a stepper instead of options: minus, the live value, plus. */}
        <div className="flex items-center rounded-lg border border-border bg-background/60 p-0.5">
          <button
            onClick={() => zoom.step(-1)}
            disabled={!supported || atMin}
            aria-label="Decrease display scale"
            className="icon-press rounded-md px-2 py-1 text-muted-foreground hover:text-foreground disabled:opacity-30 disabled:cursor-not-allowed"
          >
            <span className="press">
              <Minus size={13} />
            </span>
          </button>
          {/* Tabular width: the readout is 80%–150%, and a value that
              re-centres the buttons on every step reads as a wobble. */}
          <span className="w-11 text-center text-xs tabular-nums text-foreground/90">
            {zoom.label(factor)}
          </span>
          <button
            onClick={() => zoom.step(1)}
            disabled={!supported || atMax}
            aria-label="Increase display scale"
            className="icon-press rounded-md px-2 py-1 text-muted-foreground hover:text-foreground disabled:opacity-30 disabled:cursor-not-allowed"
          >
            <span className="press">
              <Plus size={13} />
            </span>
          </button>
        </div>
      </div>
    </div>
  );
}

// Preferences ▸ Appearance (aria.fm-dxxs).
//
// The list is the whole interface: aria.fm first, then the built-ins, then
// anything the user authored, then Omarchy — and Omarchy only when a desktop
// theme was actually detected. Opting out of it is free because it is opting
// in (docs/theming.md).
//
// Selecting applies immediately rather than on a Save button. A palette is
// something you judge by looking at it, and the whole app is behind this
// modal.
function AppearanceTab({
  settings,
  onChanged,
}: {
  settings: Settings | null;
  onChanged: (next: Settings) => void;
}) {
  const toast = useToast();
  const current = settings?.ui?.theme ?? NATIVE_THEME;
  // aria.fm-q6ub has not landed, so there is no omarchy document to offer and
  // no custom store to read; both arrive through this same context.
  const choices = useMemo(() => themeChoices(), []);

  // A stored theme this build cannot resolve already fell back at startup.
  // Say so here rather than leaving the list looking like nothing is selected.
  const resolution = useMemo(() => resolveTheme(current), [current]);

  const choose = async (ref: string) => {
    if (!settings || ref === current) return;
    const previous = current;
    onChanged({ ...settings, ui: { ...settings.ui, theme: ref } });
    await applyTheme(pageHost(), resolveTheme(ref).application);
    try {
      await backend.SetTheme(ref);
    } catch (e) {
      onChanged({ ...settings, ui: { ...settings.ui, theme: previous } });
      await applyTheme(pageHost(), resolveTheme(previous).application);
      toast.push(formatError(e, "Couldn't save theme"));
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col">
        <span className="text-sm text-foreground/90">Theme</span>
        <span className="text-xs text-muted-foreground/70">
          Pick the vibe that matches your personality (or desktop theme).
        </span>
      </div>

      {resolution.fallbackReason ? (
        <p className="rounded-md border border-warning/50 bg-warning/10 px-3 py-2 text-xs text-foreground/80">
          {resolution.fallbackReason}
        </p>
      ) : null}

      {/* A grid of tiles, each a miniature aria.fm (aria.fm-gqjo). The old
          row showed the surface ramp as a strip of cells — and that ramp is
          engineered to be nearly invisible, so four of its five cells were
          the same colour on every theme and the palettes were
          indistinguishable. A tile shows the ground carrying text and the
          rose, which is the palette doing its actual job. */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        {choices.map((c) => {
          const active = c.ref === current;
          const p = c.preview;
          return (
            <button
              key={c.ref}
              type="button"
              onClick={() => choose(c.ref)}
              aria-pressed={active}
              aria-label={c.name}
              className="group text-left"
            >
              <span
                className={`block overflow-hidden rounded-lg border transition ${
                  active
                    ? "border-primary ring-1 ring-primary"
                    : "border-border group-hover:border-border-hover"
                }`}
                style={{ background: p.background }}
              >
                <span className="flex h-[74px]">
                  {/* the sidebar */}
                  <span
                    className="flex w-[30%] flex-col gap-1.5 p-2"
                    style={{ background: p.card, borderRight: `1px solid ${p.border}` }}
                  >
                    <span className="h-1 w-8 rounded-full" style={{ background: p.foreground, opacity: 0.85 }} />
                    <span className="h-1 w-6 rounded-full" style={{ background: p.mutedForeground, opacity: 0.6 }} />
                    <span className="h-1 w-7 rounded-full" style={{ background: p.mutedForeground, opacity: 0.35 }} />
                  </span>
                  {/* the page */}
                  <span className="flex flex-1 flex-col gap-1.5 p-2">
                    <span className="flex items-center justify-between">
                      <span className="h-1.5 w-10 rounded-full" style={{ background: p.foreground, opacity: 0.9 }} />
                      {/* the rose is in every tile, because it is in every theme */}
                      <span className="h-2.5 w-7 rounded-full" style={{ background: p.primary }} />
                    </span>
                    <span className="mt-0.5 flex flex-col gap-1">
                      {[0.8, 0.55, 0.4].map((o, i) => (
                        <span key={i} className="flex items-center gap-1">
                          <span className="h-2 w-2 rounded-[2px]" style={{ background: p.secondary }} />
                          <span
                            className="h-1 rounded-full"
                            style={{ background: p.mutedForeground, opacity: o, width: `${72 - i * 14}%` }}
                          />
                        </span>
                      ))}
                    </span>
                  </span>
                </span>
              </span>
              <span className="mt-1.5 flex items-center gap-1.5">
                <span className="truncate text-xs text-foreground/90">{c.name}</span>
                {c.mode === "light" && (
                  <span className="text-[9px] uppercase tracking-widest text-muted-foreground/60">light</span>
                )}
                {active && <Check size={12} className="ml-auto flex-shrink-0 text-primary" />}
              </span>
            </button>
          );
        })}
      </div>

      <BackdropRow />
    </div>
  );
}

// Preferences ▸ Appearance ▸ Backdrop (aria.fm-tdjj).
//
// Presence is the thumbnail loading or not. There is no stored "a backdrop is
// set" flag, deliberately — the file is the only truth and a second copy can
// disagree (aria.fm-6bn0). Until the image resolves the controls stay in
// their neutral state rather than guessing.
function BackdropRow() {
  const toast = useToast();
  const src = useBackdropURL();
  const pick = useRef<HTMLInputElement | null>(null);
  const [present, setPresent] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);

  useEffect(() => setPresent(null), [src]);

  const choose = async (file: File | undefined) => {
    if (!file) return;
    setBusy(true);
    setError(null);
    setNote(null);
    try {
      const out = await uploadBackdrop(file);
      setBackdropVersion(out.version);
      // Say so rather than silently shrinking someone's photo.
      if (out.sourceWidth > out.width) {
        setNote(`Scaled from ${out.sourceWidth}×${out.sourceHeight} to ${out.width}×${out.height}.`);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "that did not work");
    } finally {
      setBusy(false);
      if (pick.current) pick.current.value = "";
    }
  };

  const remove = async () => {
    setBusy(true);
    setError(null);
    setNote(null);
    try {
      await removeBackdrop();
      setBackdropVersion(String(Date.now()));
      setPresent(false);
    } catch (e) {
      toast.push(e instanceof Error ? e.message : "could not remove the backdrop");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 border-t border-border pt-4">
      <div className="flex flex-col">
        <span className="text-sm text-foreground/90">Backdrop</span>
        <span className="text-xs text-muted-foreground/70">
          Your own image behind Library and Search.
        </span>
      </div>

      <div className="flex items-center gap-3">
        <span
          className="flex h-[52px] w-[92px] flex-shrink-0 items-center justify-center overflow-hidden rounded-md border border-border bg-secondary"
          aria-hidden
        >
          {/* Hidden rather than unmounted while absent: the load attempt is
              what tells us whether there is a backdrop at all. */}
          <img
            src={src}
            alt=""
            onLoad={() => setPresent(true)}
            onError={() => setPresent(false)}
            className="h-full w-full object-cover"
            style={{ display: present ? "block" : "none" }}
          />
          {present === false && (
            <ImageIcon size={16} className="text-muted-foreground/40" />
          )}
        </span>

        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => pick.current?.click()}
              className="rounded-md border border-border px-3 py-1.5 text-xs text-foreground/90 hover:bg-secondary disabled:opacity-40 transition"
            >
              {busy ? "Saving…" : present ? "Replace" : "Choose image"}
            </button>
            {present && (
              <button
                type="button"
                disabled={busy}
                onClick={remove}
                className="rounded-md px-3 py-1.5 text-xs text-muted-foreground hover:bg-secondary hover:text-foreground disabled:opacity-40 transition"
              >
                Remove
              </button>
            )}
          </div>
          <span className="text-[11px] text-muted-foreground/60">
            JPEG, PNG or GIF, up to {MAX_UPLOAD_BYTES >> 20} MB.
          </span>
        </div>
      </div>

      {error && (
        <p className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-foreground/90">
          {error}
        </p>
      )}
      {note && <p className="text-[11px] text-muted-foreground/60">{note}</p>}

      <input
        ref={pick}
        type="file"
        accept={ACCEPTED_TYPES}
        className="hidden"
        onChange={(e) => void choose(e.target.files?.[0])}
      />
    </div>
  );
}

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
    onChanged({ ...settings, ui: { ...settings.ui, hotkey_hints: next } });
    setHintMode(next); // live — every KeyCaps reacts immediately
    try {
      await backend.SetHotkeyHints(next);
    } catch (e) {
      onChanged({ ...settings, ui: { ...settings.ui, hotkey_hints: hintMode } });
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
      <DisplayScaleRow />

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

      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">Hotkey hints</span>
          <span className="text-xs text-muted-foreground/70">
            The key caps next to Library and Search, and in the command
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
          {info && !info.available && !applied && info.status !== "no_asset" && (
            <span className="text-xs text-muted-foreground/80">
              You're up to date.
            </span>
          )}
        </div>

        {info && !info.available && !applied && info.status === "no_asset" && (
          <div className="flex flex-col gap-1">
            <span className="text-xs text-foreground/90">
              {info.version} is available, but this install can't update itself.
            </span>
            <a
              href="https://gitlab.com/cmdly/aria.fm/-/releases"
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs text-muted-foreground/80 hover:text-foreground underline underline-offset-2 w-fit"
            >
              Download it from the releases page
            </a>
          </div>
        )}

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
          <div className="flex items-center gap-3">
            <span className="text-xs text-[#1db954]">
              {info?.method === "installer"
                ? "Installer launched — follow it to finish updating."
                : canRestart()
                  ? "Update installed."
                  : "Update installed — restart aria.fm to finish."}
            </span>
            {/* On macOS the bundle was replaced underneath the running
                process, so a restart is the only way the new version takes
                effect (aria.fm-qcdr). Offer it rather than leaving the user
                to do it by hand and wonder whether it worked. */}
            {info?.method !== "installer" && canRestart() && (
              <button
                onClick={() => void restartShell()}
                className="px-3 py-1 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded transition"
              >
                Restart now
              </button>
            )}
          </div>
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
              rel="noopener noreferrer"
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
              rel="noopener noreferrer"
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

  // "" (follow the account) reads as on, because that is what the account
  // does for all but a handful of people — and the toggle has to say what
  // will happen, not what is stored.
  const autoplay = (settings?.playback?.autoplay ?? "") !== "off";

  // Absent reads as off: that is what every build through librespot-ffi 0.1.6
  // did, and the toggle has to say what will happen rather than what is
  // stored. On maps to "auto" — album gain in an album, track gain otherwise
  // — which is what the Spotify clients do. The album/track split is not
  // exposed; it is a preference almost nobody holds, and a two-way switch
  // that answers "should this sound even?" is the honest shape of the
  // question.
  const normalisation = (settings?.playback?.normalisation ?? "off") !== "off";

  const toggleNormalisation = async () => {
    if (!settings) return;
    const next = normalisation ? "off" : "auto";
    onChanged({
      ...settings,
      playback: { ...settings.playback, normalisation: next },
    });
    try {
      await backend.SetNormalisation(next);
    } catch (e) {
      onChanged({ ...settings, playback: settings.playback });
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  const toggleAutoplay = async () => {
    if (!settings) return;
    const next = autoplay ? "off" : "on";
    onChanged({
      ...settings,
      playback: { ...settings.playback, autoplay: next },
    });
    try {
      await backend.SetAutoplay(next);
    } catch (e) {
      onChanged({ ...settings, playback: settings.playback });
      toast.push(formatError(e, "Couldn't save setting"));
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">
            Autoplay similar songs
          </span>
          <span className="text-xs text-muted-foreground/70">
            When an album, playlist or queue runs out, Spotify keeps going
            with tracks it picks. Off stops at the end.
          </span>
        </div>
        <div className="mt-0.5">
          <Toggle
            checked={autoplay}
            onChange={toggleAutoplay}
            label="Autoplay similar songs"
          />
        </div>
      </div>

      <hr className="border-border" />

      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col">
          <span className="text-sm text-foreground/90">
            Volume normalisation
          </span>
          <span className="text-xs text-muted-foreground/70">
            Evens out loudness differences between tracks, the way the Spotify
            app does. Also buys back headroom, so loud masters stop clipping
            before the volume control can touch them.
          </span>
        </div>
        <div className="mt-0.5">
          <Toggle
            checked={normalisation}
            onChange={toggleNormalisation}
            label="Volume normalisation"
          />
        </div>
      </div>

      <hr className="border-border" />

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
// Styling tracks ContextMenu.tsx (bg-card, border-border, rounded-md with
// inset 6px-radius rows, shadow-2xl, hover:bg-foreground/5) so the two read
// as the same control.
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
          className="absolute right-0 z-10 mt-1 min-w-full rounded-md border border-border bg-card p-1.5 text-xs text-foreground shadow-2xl"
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
                className={`flex w-full cursor-pointer items-center justify-between gap-3 rounded-[6px] px-2.5 py-1.5 text-left ${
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
