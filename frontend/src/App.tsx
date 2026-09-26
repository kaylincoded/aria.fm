import {
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Events } from "./lib/events";
import { linkStatus, onLinkStatus } from "./lib/wsEvents";
import { AlertTriangle, LogOut } from "lucide-react";
import * as backend from "./lib/backend";
import { formatError } from "./lib/format";
import * as radioState from "./lib/radioState";
import { setHintMode } from "./lib/hintPrefs";
import { applyTheme, pageHost } from "./lib/theme/apply";
import { resolveTheme } from "./lib/theme/preference";
import * as zoom from "./lib/zoom";
import { useQueueCount } from "./lib/queueCount";
import { createPlayToggle } from "./lib/playToggle";
import { toggleSavedTrack } from "./lib/librarySet";
import {
  clearAccountProfile,
  ensureAccountProfile,
} from "./lib/userContext";
import { NavProvider, useNav } from "./lib/nav";
import { BackBar } from "./components/BackBar";
import {
  PageStack,
  PAGE_TRANSITION,
  usePrefersReducedMotion,
  useMediaQuery,
} from "./components/PageStack";
import { ConnectionBanner } from "./components/ConnectionBanner";
import { CommandPalette } from "./components/CommandPalette";
import { NowPlayingBar } from "./components/NowPlayingBar";
import type { TransportMode } from "./components/NowPlayingBar";
import { PreferencesModal } from "./components/PreferencesModal";
import { QueuePanel } from "./components/QueuePanel";
import { WhatsNewModal } from "./components/WhatsNew";
import { Sidebar } from "./components/Sidebar";
import { ZoomHud } from "./components/ZoomHud";
import { EmptyState } from "./components/EmptyState";
import { SignInStage } from "./components/SignInStage";
import { useToast } from "./components/Toast";
import type { ToastHandle } from "./components/Toast";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
import {
  PrimaryBackdrop,
  PrimaryHeaderGutter,
} from "./components/PrimaryBackdrop";
import { LibraryPage } from "./pages/LibraryPage";
import { LyricsPage } from "./pages/LyricsPage";
import { PlaylistPage } from "./pages/PlaylistPage";
import { StationPage } from "./pages/StationPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, PlayRequest, RepeatState } from "./types/spotify";
import type { CacheStats, Route, SessionStatePayload, WhatsNewNotes } from "./types/ui";
import { transportMode, type ReachStatePayload } from "./lib/reachability";
import { routeKey } from "./types/ui";
import { HeroBackdropProvider } from "./components/HeroBackdrop";
import { SignOutConfirm } from "./components/SignOutConfirm";

// What counts as "the user is typing", for the global shortcut guard below.
// Listed by what CAN take text rather than by what cannot, so an input type
// added to the app later has to opt IN to swallowing every bare shortcut.
const TYPING_INPUT_TYPES = new Set([
  "text",
  "search",
  "email",
  "url",
  "tel",
  "password",
  "number",
  "date",
  "datetime-local",
  "month",
  "week",
  "time",
]);

export default function App() {
  // mainRef is created at the top-level shell so NavProvider can wire its
  // scroll-restore listeners to the same <main> that AppContent renders
  // into. AppContent owns every other piece of state.
  const mainRef = useRef<HTMLElement>(null);
  return (
    <NavProvider scrollRoot={mainRef}>
      <HeroBackdropProvider>
        <AppContent mainRef={mainRef} />
      </HeroBackdropProvider>
    </NavProvider>
  );
}

function AppContent({
  mainRef,
}: {
  mainRef: React.RefObject<HTMLElement | null>;
}) {
  const nav = useNav();
  const [version, setVersion] = useState<string>("…");
  // Seed from the last run's answer so a signed-in user gets LibraryPage
  // on the very first commit instead of a SignInStage flash + an extra
  // commit behind the IsSignedIn round trip. The RPC below reconciles the
  // real answer, and connect:revoked still drops to sign-in. A stale true
  // just means LibraryPage's first fetch fails into its inline retry UI.
  const [signedIn, setSignedIn] = useState(
    () => localStorage.getItem("aria.wasSignedIn") === "1",
  );
  useEffect(() => {
    localStorage.setItem("aria.wasSignedIn", signedIn ? "1" : "0");
  }, [signedIn]);
  // Keyed to signedIn because <main> does not exist until then: AppContent
  // returns the signed-out view before it, so a one-shot measurement finds
  // no element and, with nothing to re-trigger it, never finds one.
  useScrollbarGutterVar(mainRef, signedIn);
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  // The SECOND connectivity axis: whether the backend can reach Spotify, as
  // distinct from whether its librespot session is up (aria.fm-o8dt). These
  // come apart by minutes — five live outages left `session` at `connected`
  // for the whole of each one — which is why the top strip was blank through
  // every measured cable pull.
  const [reach, setReach] = useState<ReachStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
  const queueCount = useQueueCount();
  // Whether the panel has had anything to show since it opened. Closing on a
  // queue that drains is right; slamming shut on a queue that was already
  // empty when the user opened it to look is not (aria.fm-bq4w).
  const queueHadContent = useRef(false);
  // Sidebar width is a three-state preference, not a boolean (aria.fm-b0a4):
  //
  //   auto     — rail below md, expanded above it. The default, and what
  //              every window that has never been toggled uses.
  //   rail     — collapsed at every width, because the user said so.
  //   expanded — labelled at every width, same.
  //
  // A boolean could not express "the viewport decides until you decide",
  // which is why collapsing was silently unavailable below md: the width was
  // hard-locked by breakpoint, so the control would have been dead. Once the
  // user touches it the choice is explicit and follows them across widths.
  //
  // localStorage, not backend settings: a per-screen layout preference that
  // has to be right on the first paint — a round-trip would flash the wrong
  // width — and `aria.wasSignedIn` already lives here.
  const [sidebarMode, setSidebarMode] = useState<"auto" | "rail" | "expanded">(
    () => {
      const stored = localStorage.getItem("aria.sidebarMode");
      if (stored === "rail" || stored === "expanded" || stored === "auto") {
        return stored;
      }
      // Migrate the earlier boolean key; its "collapsed" was explicit, its
      // "expanded" was only ever the default.
      return localStorage.getItem("aria.sidebarRail") === "1" ? "rail" : "auto";
    },
  );
  useEffect(() => {
    localStorage.setItem("aria.sidebarMode", sidebarMode);
  }, [sidebarMode]);

  // Which presentation that resolves to right now. Derived rather than
  // stored, so a resize moves an `auto` sidebar without touching the
  // preference.
  const wideViewport = useMediaQuery("(min-width: 48rem)");
  const sidebarCollapsed =
    sidebarMode === "rail" || (sidebarMode === "auto" && !wideViewport);

  // Off-canvas nav, below xs only (aria.fm-b0a4). The overlay is xs:hidden,
  // so widening the window already hides it — but the state would survive and
  // the drawer would spring back on the next narrowing, which reads as a
  // ghost. Drop the state at the same breakpoint the CSS uses.
  const [navOpen, setNavOpen] = useState(false);
  useEffect(() => {
    if (!navOpen) return;
    const mq = window.matchMedia("(min-width: 32.5rem)");
    const sync = () => {
      if (mq.matches) setNavOpen(false);
    };
    sync();
    mq.addEventListener("change", sync);
    return () => mq.removeEventListener("change", sync);
  }, [navOpen]);
  const [commandOpen, setCommandOpen] = useState(false);
  const [lyricsOpen, setLyricsOpen] = useState(false);
  const [preferencesOpen, setPreferencesOpen] = useState(false);
  // What's New notes to auto-show this launch (null = stay silent).
  const [whatsNew, setWhatsNew] = useState<WhatsNewNotes | null>(null);
  const [cacheStats, setCacheStats] = useState<CacheStats | null>(null);
  const toast = useToast();
  const sessionRef = useRef<SessionStatePayload | null>(null);
  sessionRef.current = session;
  // Walltime of the most recent player:paused / player:playing event from
  // librespot's PlayerEventChannel. emitLoop's Web API state can lag local
  // librespot state by ~500ms after a transport click; while an FFI event
  // is recent, the playback:state handler keeps is_playing from local
  // state so the UI doesn't ricochet (aria.fm-4y6).
  const lastPlayerEventRef = useRef<number>(0);
  // ms — sized to cover one emitLoop tick (2s) plus Web API propagation.
  const PLAYER_EVENT_AUTH_WINDOW_MS = 5000;

  // Reachability of the backend process itself, read straight off the event
  // socket (aria.fm-ry1t). A different axis from `session`, which is the
  // librespot<->Spotify link as reported BY that process. "closed" means a
  // link existed and dropped — with the socket served by the backend, that
  // is the process dying (or being killed), and the renderer learns it from
  // the socket alone, without any word from the shell.
  const link = useSyncExternalStore(onLinkStatus, linkStatus);
  // Whether the outage actually took playback down — decides whether the
  // recovery wording mentions pressing play (aria.fm-ry1t).
  const outageStoppedPlaybackRef = useRef(false);
  const backendDown = link === "closed";
  // True while `playback` is a snapshot carried over from a backend process
  // that has since died: the track, position and context are what was
  // playing, but no player holds them any more. Play restarts the snapshot
  // through the new process (see handleTogglePlayback); everything else on
  // the transport is parked until real state arrives.
  const [carried, setCarried] = useState(false);
  const carriedRef = useRef(false);
  carriedRef.current = carried;
  const transport: TransportMode = transportMode(
    backendDown,
    carried,
    reach?.state === "lost",
  );
  const transportRef = useRef(transport);
  transportRef.current = transport;
  // The sticky "playback stopped" toast for the current outage, kept so it
  // can be reworded when the backend returns and retracted once playback is
  // going again (aria.fm-vaqs). null when nothing was playing at the time —
  // the banner alone covers a silent app.
  const outageToastRef = useRef<ToastHandle | null>(null);
  const clearOutageToast = useCallback(() => {
    outageToastRef.current?.dismiss();
    outageToastRef.current = null;
  }, []);

  // A terminal account state blocks the pane, but must never unmount the
  // library underneath it (aria.fm-qdud). Carries the narrowed state rather
  // than a boolean so the prompt keeps its literal-union prop type.
  const blockedState =
    session?.state === "premium-required" || session?.state === "not-registered"
      ? session.state
      : null;

  useEffect(() => {
    // Seed the now-playing bar from the state the backend already holds.
    // playback:state is emitted only when the state CHANGES, so a client that
    // loads between changes would otherwise render no bar until the next one
    // — and "the next one" can be a whole track away (aria.fm-31dr).
    backend
      .CurrentPlaybackSnapshot()
      .then((ps) => {
        // Never clobber a live event that arrived first: the socket can beat
        // this request, and the event is the fresher of the two.
        if (ps) setPlayback((prev) => prev ?? ps);
      })
      .catch(() => {});
    backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
    backend.IsSignedIn().then(setSignedIn).catch(() => {});
    backend.GetSessionState().then(setSession).catch(() => {});
    backend.GetReachState().then(setReach).catch(() => {});
    backend.GetCacheStats().then(setCacheStats).catch(() => {});
    // Seed the hotkey-hint mode so KeyCaps honor the preference from first
    // paint; Preferences applies later changes live via setHintMode.
    backend
      .GetSettings()
      .then((s) => {
        setHintMode(s.ui?.hotkey_hints);
        // Put the saved palette on before the first meaningful paint, and
        // without a crossfade: fading in from an unthemed page would show
        // aria.fm's own colours for a beat on every launch (aria.fm-dxxs).
        const r = resolveTheme(s.ui?.theme);
        void applyTheme(pageHost(), r.application, { animate: false });
      })
      .catch(() => {});
    // First launch after an update: surface the authored notes once per
    // version. The backend owns the gate (toggle, seen-version, fresh
    // install); null means stay silent.
    backend
      .PendingWhatsNew()
      .then((n) => {
        if (n) setWhatsNew(n);
      })
      .catch(() => {});

    const refreshCache = () => {
      backend.GetCacheStats().then(setCacheStats).catch(() => {});
    };

    const handlers: Array<() => void> = [
      Events.On("playback:state", (ev) => {
        const ps = ev.data as PlaybackState | null;
        // Any report from a live process supersedes a carried-over snapshot
        // (aria.fm-ry1t), and playing again is one of the two things that
        // retract the outage toast (aria.fm-vaqs).
        setCarried(false);
        if (ps?.is_playing) clearOutageToast();
        if (!ps) {
          setPlayback(null);
          return;
        }
        // If a librespot FFI player event arrived inside the auth window,
        // its is_playing is the local truth; the Web API value may still
        // be propagating. Preserve local is_playing AND, when locally
        // paused, freeze progress_ms too — Spotify keeps reporting an
        // advancing progress_ms for ~1-2s after a local pause, which the
        // lyrics view interprets as time moving forward and steps the
        // highlight off the actual paused line. Other fields (track,
        // device) come through unchanged.
        const recentFFI =
          Date.now() - lastPlayerEventRef.current < PLAYER_EVENT_AUTH_WINDOW_MS;
        setPlayback((prev) => {
          if (!recentFFI || !prev) return ps;
          return {
            ...ps,
            is_playing: prev.is_playing,
            progress_ms: prev.is_playing ? ps.progress_ms : prev.progress_ms,
          };
        });
      }),
      Events.On("player:paused", () => {
        lastPlayerEventRef.current = Date.now();
        setPlayback((p) => (p ? { ...p, is_playing: false } : p));
      }),
      Events.On("player:playing", () => {
        lastPlayerEventRef.current = Date.now();
        clearOutageToast();
        setPlayback((p) => (p ? { ...p, is_playing: true } : p));
      }),
      Events.On("session:state", (ev) => {
        setSession(ev.data as SessionStatePayload);
      }),
      Events.On("reach:state", (ev) => {
        setReach(ev.data as ReachStatePayload);
      }),
      Events.On("connect:connected", () => {
        // Refresh on session bring-up so the readout shows the warm-cache
        // size from the previous run.
        refreshCache();
      }),
      Events.On("connect:error", (ev) => {
        // ConnectionBanner already conveys every transient state in the
        // lifecycle (connecting / reconnecting / disconnected) — toasting
        // those would double-report what the banner shows. Only surface a
        // connect:error toast when the session is otherwise idle or
        // connected, i.e. a genuinely unexpected emission rather than a
        // first-attempt auth blip that the backoff loop is about to fix.
        const cur = sessionRef.current?.state;
        if (cur !== "idle" && cur !== "connected") return;
        toast.push(String(ev.data ?? "connect error"));
      }),
      Events.On("connect:revoked", (ev) => {
        // Refresh token is dead (revoked / password change). Drop to the
        // sign-in screen and tell the user — retrying can't recover it.
        setSignedIn(false);
        toast.push(
          String(ev.data ?? "Session expired — please sign in again."),
          "error",
        );
      }),
      Events.On("update:available", (ev) => {
        // Auto-check-on-launch found a newer release. Unobtrusive nudge;
        // the actual install lives in Preferences ▸ About.
        const info = ev.data as { version?: string } | undefined;
        const v = info?.version ? `${info.version} ` : "";
        toast.push(`Update ${v}available — Preferences ▸ About`, "info");
      }),
      Events.On("radio:started", (ev) => {
        radioState.setStarted(String(ev.data ?? ""));
      }),
      Events.On("radio:stopped", () => {
        radioState.setStopped();
      }),
    ];

    // Background refresh while playing so the readout reflects ongoing
    // cache growth without spamming the Wails bus on every emitLoop tick.
    const cacheTimer = window.setInterval(refreshCache, 30_000);

    return () => {
      handlers.forEach((off) => off());
      window.clearInterval(cacheTimer);
    };
  }, [toast, clearOutageToast]);

  // Backend process lost / back (aria.fm-ry1t). Nothing here touches the
  // view: scroll position, the active tab, loaded library pages and filter
  // text all live in this document and are exactly what the old
  // navigate-to-an-interstitial recovery threw away.
  const prevLinkRef = useRef(link);
  useEffect(() => {
    const prev = prevLinkRef.current;
    prevLinkRef.current = link;
    if (link === prev) return;

    if (link === "closed") {
      // The process that owned playback is gone and the audio with it
      // (librespot and the sink lived there). Freeze the bar as paused —
      // that stops the progress ticker — rather than blanking it: the
      // snapshot is still what the user was listening to, and play can
      // restart it once a backend is back. The same shape as the backend's
      // own silent-stop handling (app.freezePlayback, aria.fm-2ve), done
      // here because there is no backend left to do it.
      const pb = playbackRef.current;
      const wasPlaying = !!pb?.item && pb.is_playing;
      if (pb?.item) {
        setPlayback({ ...pb, is_playing: false });
        setCarried(true);
      }
      // Music that stops with nobody at the keyboard needs an explanation
      // that is still there when they come back (aria.fm-vaqs). This toast
      // is the ONLY report of a dead backend — the banner used to say the
      // same thing at the same moment, and one event deserves one voice —
      // so it speaks whether or not anything was playing; only the wording
      // changes. Reword an existing one (a second death during the same
      // outage) instead of stacking another.
      outageStoppedPlaybackRef.current = wasPlaying;
      const msg = wasPlaying
        ? "Playback stopped: the aria.fm background service stopped. Waiting for it to come back…"
        : "The aria.fm background service stopped. Waiting for it to come back…";
      // "warn", not "error": the backend is coming back on its own, and the
      // toast's job is to explain the silence, not to alarm (aria.fm-ry1t).
      if (outageToastRef.current) outageToastRef.current.update(msg, "warn");
      else outageToastRef.current = toast.pushSticky(msg, "warn");
      return;
    }

    if (link === "open" && prev === "closed") {
      // A backend answers again — in practice a fresh process, which knows
      // none of what we cached. Re-ask for everything that was fetched
      // once on mount. Playback is deliberately NOT re-fetched: a fresh
      // process has none (GET /v1/me/player answers 204 once Spotify has
      // noticed the device go), and whatever it does come to hold arrives
      // as playback:state and replaces the carried snapshot then.
      backend.IsSignedIn().then(setSignedIn).catch(() => {});
      backend.GetSessionState().then(setSession).catch(() => {});
      backend.GetReachState().then(setReach).catch(() => {});
      backend.GetCacheStats().then(setCacheStats).catch(() => {});
      backend
        .ActiveRadioSeed()
        .then((seed) => {
          if (seed) radioState.setStarted(seed);
          else radioState.setStopped();
        })
        .catch(() => {});
      // Auto-resume is deliberately not attempted (aria.fm-ry1t): the toast
      // says what happened and hands the next move to the user. "info", not
      // the outage's error red — recovery is good news, and a red banner
      // saying everything is fine reads as a contradiction.
      outageToastRef.current?.update(
        outageStoppedPlaybackRef.current
          ? "The aria.fm background service restarted. Playback stopped — press play to pick up where you left off."
          : "The aria.fm background service is back.",
        "info",
      );
    }
  }, [link, toast]);

  // run() gates the UI with `busy` for slow flows (sign-in, sign-out).
  // runQuiet() reports errors via toast without disabling buttons — used
  // for transport actions where a brief Web API roundtrip would otherwise
  // flash every control on each click.
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      toast.push(formatError(e));
    } finally {
      setBusy(false);
    }
  };

  // Stable across renders (toast is a memoized context value, sessionRef is
  // a ref) so the transport/play handlers below — passed down to memoized
  // TrackRows — keep stable identities and don't re-render every row on
  // each playback tick.
  const runQuiet = useCallback(
    async (fn: () => Promise<void>) => {
      try {
        await fn();
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        // Spotify returns 403 "Restriction violated" when transport commands
        // race with state (e.g., Pause while already paused, or rapid
        // toggle clicks). The next emitLoop tick reconciles the UI —
        // suppress the toast.
        if (msg.includes("403") && msg.includes("Restriction violated")) return;
        // Session unhealthy: the banner already tells the user the device
        // isn't reachable. Transport errors during that window are noise.
        const sess = sessionRef.current?.state;
        if (sess === "reconnecting" || sess === "disconnected") return;
        // Likewise while the backend process itself is gone (aria.fm-ry1t):
        // the banner says so, and nothing can succeed until it is back.
        if (transportRef.current === "down") return;
        toast.push(formatError(e));
      }
    },
    [toast],
  );

  const handleSignIn = () =>
    run(async () => {
      await backend.SignIn();
      setSignedIn(true);
    });

  // Sign out is one click from the settings gear in the sidebar footer and
  // costs a full OAuth round trip to undo, so every entry point (sidebar,
  // palette, blocked-account prompt) opens this instead of signing out
  // (aria.fm-so1).
  const [confirmSignOut, setConfirmSignOut] = useState(false);

  const handleSignOut = () =>
    run(async () => {
      await backend.SignOut();
      clearAccountProfile();
      setSignedIn(false);
      setPlayback(null);
    });

  // Fetch the account profile once per session as soon as we're signed in,
  // warming the avatar through the image proxy — Preferences ▸ Account then
  // paints instantly instead of lazy-loading on first open.
  useEffect(() => {
    if (signedIn) ensureAccountProfile();
  }, [signedIn]);

  // Restore the RADIO indicator on load: radio:started only fires when a
  // station is started, so a page reload mid-radio would otherwise drop it.
  useEffect(() => {
    if (!signedIn) return;
    backend
      .ActiveRadioSeed()
      .then((seed) => {
        if (seed) radioState.setStarted(seed);
        else radioState.setStopped();
      })
      .catch(() => {});
  }, [signedIn]);

  const handleRetryConnect = () =>
    run(async () => {
      await backend.RetryConnect();
    });

  // Transport actions optimistically mutate local playback state so the UI
  // flips instantly. The next playback:state emit (≤2s) reconciles, and
  // runQuiet surfaces any backend error. (Play/pause is below, after
  // markPending, which its carried-snapshot path needs.)
  const handlePrev = () => runQuiet(() => backend.Previous());
  const handleNext = () => runQuiet(() => backend.Next());
  const handleSeek = (ms: number) => runQuiet(() => backend.Seek(ms));
  const handleVolume = (percent: number) =>
    runQuiet(() => backend.SetVolume(percent));

  const handleSetShuffle = (on: boolean) => {
    setPlayback((p) => (p ? { ...p, shuffle_state: on } : p));
    runQuiet(() => backend.SetShuffle(on));
  };

  const handleSetRepeat = (state: RepeatState) => {
    setPlayback((p) => (p ? { ...p, repeat_state: state } : p));
    runQuiet(() => backend.SetRepeat(state));
  };

  // pendingPlayUri marks the URI the user just initiated playback on so
  // visible row / Play-button surfaces can render a spinner during the
  // gap between click and the first playback-transition event
  // (~150-400ms, longer on cold network). Cleared by the effect below;
  // a 3s safety timer evicts a stuck value if the play never lands.
  const [pendingPlayUri, setPendingPlayUri] = useState<string | null>(null);
  // Snapshot of playback.item.uri at the moment pendingPlayUri was set.
  // The clear effect compares against this so it can detect a real
  // transition — necessary because is_playing may already be true if
  // a different track was playing when the user clicked, which would
  // otherwise clear the spinner immediately.
  const pendingSnapshotRef = useRef<string | null>(null);
  useEffect(() => {
    if (!pendingPlayUri) return;
    const cur = playback?.item?.uri ?? null;
    // Clear when EITHER the expected track is now playing (direct
    // track click) OR the playing item changed since pending was set
    // (context plays — Spotify reports the album's first track URI on
    // transition, never the album URI itself).
    const transitioned = cur !== null && cur !== pendingSnapshotRef.current;
    const matched = cur === pendingPlayUri && playback?.is_playing;
    if (matched || transitioned) {
      setPendingPlayUri(null);
      return;
    }
    const t = window.setTimeout(() => setPendingPlayUri(null), 3000);
    return () => window.clearTimeout(t);
  }, [pendingPlayUri, playback?.item?.uri, playback?.is_playing]);

  // markPending captures the current playback item before flipping the
  // pending state so the clear effect has the right reference point.
  // Reading from playbackRef (kept in sync above) so we get the latest
  // value even when this helper is called inside a closure with stale
  // playback prop bindings.
  const markPending = useCallback((uri: string) => {
    pendingSnapshotRef.current = playbackRef.current?.item?.uri ?? null;
    setPendingPlayUri(uri);
  }, []);

  // One transport call at a time, latest intent wins (aria.fm-e5ok). Held
  // in a ref so the controller — and the in-flight flag inside it —
  // survives re-renders; a fresh one per render would guard nothing.
  const playToggleRef = useRef(
    createPlayToggle((want: boolean) => (want ? backend.Resume() : backend.Pause())),
  );

  const handleTogglePlayback = useCallback(() => {
    // Read latest playback via ref so this stays stable across ticks.
    const pb = playbackRef.current;
    // Parked: no backend to send it to (aria.fm-ry1t). The bar's button is
    // disabled too; this catches the keyboard path.
    if (transportRef.current === "down") return;
    if (carriedRef.current && pb?.item) {
      // Restart the carried snapshot through the new backend: same track,
      // same position, inside its album/playlist where it had one. Resume
      // would be wrong here — the new process has nothing loaded to
      // un-pause. Resuming by hand is the other retraction of the outage
      // toast (aria.fm-vaqs).
      clearOutageToast();
      setCarried(false);
      setPlayback({ ...pb, is_playing: true });
      markPending(pb.item.uri);
      runQuiet(async () => {
        try {
          await backend.Play(restartRequest(pb));
        } catch (e) {
          // Nothing started: put the snapshot back so the bar doesn't tick
          // over silence, and leave play as the way to try again.
          setPlayback((p) => (p ? { ...p, is_playing: false } : p));
          setCarried(true);
          throw e;
        }
      });
      return;
    }
    // wasPlaying reads the optimistic value a previous click may have
    // just written, which is what we want: the user is toggling from what
    // the bar shows them, not from the state the backend has caught up to.
    const wasPlaying = pb?.is_playing ?? false;
    const want = !wasPlaying;
    setPlayback((p) => (p ? { ...p, is_playing: want } : p));
    // The bar follows every click; the wire does not. request() collapses
    // clicks arriving during an outstanding call into one remembered
    // intent and reconciles once it settles (aria.fm-e5ok).
    runQuiet(() => playToggleRef.current.request(want));
  }, [runQuiet, markPending, clearOutageToast]);

  // Each play helper sets pendingPlayUri to the surface the user just
  // clicked. For context plays without a track offset (e.g. album/
  // playlist Play button) we use the context URI as the key so that
  // header-level button can render its own spinner; track-row clicks
  // use the specific track URI.
  const handlePlayTrack = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.Play({ uris: [uri] }));
    },
    [markPending, runQuiet],
  );
  // Library plays use the Liked Songs context so Next/Previous auto-advance
  // through the user's library after the clicked track finishes. Search
  // results stay on the single-URI path — no context to advance through.
  const handlePlayFromLibrary = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.PlayFromLibrary(uri));
    },
    [markPending, runQuiet],
  );
  // Shuffle the whole Liked Songs collection. No single URI to mark
  // pending; the Library button owns its own spinner via the awaited
  // promise.
  const handleShuffleLibrary = useCallback(
    () => runQuiet(() => backend.ShuffleLibrary()),
    [runQuiet],
  );
  // Used by detail pages where row click should start at THIS track but
  // keep the album/playlist context so Next advances through it.
  const handlePlayInContext = useCallback(
    (contextUri: string, trackUri?: string) => {
      markPending(trackUri ?? contextUri);
      return runQuiet(() =>
        backend.Play({ context_uri: contextUri, offset_uri: trackUri }),
      );
    },
    [markPending, runQuiet],
  );
  // For finite track lists with no natural context URI — e.g. an artist's
  // top tracks, which span multiple albums. Spotify treats the URI list
  // as the playback context so Next advances through the rest. Without
  // this, clicking a single top-track sends only that one URI; the track
  // ends with no successor and Spotify enters a stuck state.
  const handlePlayTrackList = useCallback(
    (uris: string[], offsetUri?: string) => {
      markPending(offsetUri ?? uris[0]);
      return runQuiet(() => backend.Play({ uris, offset_uri: offsetUri }));
    },
    [markPending, runQuiet],
  );
  const handleAddToQueue = useCallback(
    (uri: string) => runQuiet(() => backend.AddToQueue(uri)),
    [runQuiet],
  );
  // "Shuffle matches" on the Library filter: play an already-shuffled URI
  // list as its own context (no offset — the first shuffled track opens).
  const handlePlayUris = useCallback(
    (uris: string[]) => {
      markPending(uris[0]);
      return runQuiet(() => backend.Play({ uris }));
    },
    [markPending, runQuiet],
  );
  // Library filter escape hatch: carry the query to the Search page. The
  // nonce lets the same text be handed over twice in a row.
  const [searchSeed, setSearchSeed] = useState<{ q: string; n: number } | null>(
    null,
  );
  const handleSearchCatalog = useCallback(
    (q: string) => {
      setSearchSeed((s) => ({ q, n: (s?.n ?? 0) + 1 }));
      nav.reset("search");
    },
    [nav],
  );

  // Keyboard shortcuts. Reads latest playback / nav state via ref so the
  // listener doesn't need to re-bind on every progress tick or nav push.
  // Skips when focus is in an editable element so search input typing
  // isn't hijacked.
  const playbackRef = useRef(playback);
  playbackRef.current = playback;
  const navRef = useRef(nav);
  navRef.current = nav;
  const overlayRef = useRef({ preferencesOpen, lyricsOpen, queueOpen, commandOpen, whatsNewOpen: false });
  overlayRef.current = { preferencesOpen, lyricsOpen, queueOpen, commandOpen, whatsNewOpen: whatsNew !== null };

  // The last track ended and nothing is queued behind it: the session is
  // over, so the panel has nothing left to show and closes itself.
  useEffect(() => {
    if (queueCount > 0 || playback?.item) {
      queueHadContent.current = true;
      return;
    }
    if (queueHadContent.current && queueOpen) setQueueOpen(false);
    queueHadContent.current = false;
  }, [queueCount, playback?.item, queueOpen]);

  // Display scale (aria.fm-js84): mod +/-/0, the chords every app on every
  // platform already uses. Deliberately outside the signed-in keymap below —
  // the sign-in stage is text on a screen too, and someone who needs 125%
  // needs it before they have an account. Bound only where the shell owns
  // zoom; in a browser these keys belong to the browser and stay there.
  useEffect(() => {
    zoom.init();
    if (!zoom.supported()) return;
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey) return;
      // "+" and "=" are one key unshifted; the numpad reports "+"/"-"
      // directly. Accept every spelling so the chord works on any layout.
      if (e.key === "+" || e.key === "=") {
        e.preventDefault();
        zoom.step(1);
      } else if (e.key === "-" || e.key === "_") {
        e.preventDefault();
        zoom.step(-1);
      } else if (e.key === "0") {
        e.preventDefault();
        zoom.reset();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    if (!signedIn) return;
    const onKey = (e: KeyboardEvent) => {
      // Ctrl/⌘+K toggles the global command palette. Handled before the
      // editable-element guard so it works while typing in the Search box too
      // (⌘ on macOS, Ctrl on Linux/Windows).
      if ((e.metaKey || e.ctrlKey) && (e.key === "k" || e.key === "K")) {
        e.preventDefault();
        if (!overlayRef.current.preferencesOpen && !overlayRef.current.whatsNewOpen)
          setCommandOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+L → Library and Ctrl/⌘+. → Queue live up here with Ctrl+K so
      // they also fire while the palette is open — its command rows advertise
      // exactly these chords, and a hint that only works when the palette is
      // closed would be a lie.
      if ((e.metaKey || e.ctrlKey) && (e.key === "l" || e.key === "L")) {
        e.preventDefault();
        setCommandOpen(false);
        navRef.current.reset("library");
        return;
      }
      if ((e.metaKey || e.ctrlKey) && e.key === ".") {
        e.preventDefault();
        setCommandOpen(false);
        setQueueOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+S toggles Liked Songs membership for the PLAYING track.
      // preventDefault matters: Chromium otherwise offers to save the page.
      if ((e.metaKey || e.ctrlKey) && (e.key === "s" || e.key === "S")) {
        e.preventDefault();
        const item = playbackRef.current?.item;
        if (item?.id) runQuiet(() => toggleSavedTrack(item.id).then(() => {}));
        return;
      }
      // While the palette is open it owns the keyboard (Esc/arrows/Enter).
      if (overlayRef.current.commandOpen) return;

      // Typing swallows every bare shortcut; a control you cannot type into
      // must not. Every <input> used to count, which meant a focused slider
      // silently disabled space, n and p — so a click on the seek bar left
      // play/pause dead until you clicked somewhere else (aria.fm-yvdb).
      const t = e.target as HTMLElement | null;
      const inputType = t?.tagName === "INPUT" ? (t as HTMLInputElement).type : "";
      if (
        t &&
        (t.isContentEditable ||
          t.tagName === "TEXTAREA" ||
          (t.tagName === "INPUT" && TYPING_INPUT_TYPES.has(inputType)))
      )
        return;
      // A focused slider does own its arrow keys — stepping the value is what
      // they are for there, and the seek bar commits that step on keyup — so
      // the global seek/skip bindings stand aside for those and only those.
      if (inputType === "range" && e.key.startsWith("Arrow")) return;
      // Cmd/Ctrl+, opens Preferences — Spotify/macOS standard.
      if ((e.metaKey || e.ctrlKey) && e.key === ",") {
        e.preventDefault();
        setPreferencesOpen((v) => !v);
        return;
      }
      // Alt+Left goes back in the nav stack (browser-style). Gated on
      // canBack and on any visible overlay so a back-nav can't happen
      // out of the user's view while lyrics / queue / prefs are open.
      {
        const ov = overlayRef.current;
        if (
          e.altKey &&
          e.key === "ArrowLeft" &&
          navRef.current.canBack &&
          !ov.preferencesOpen &&
          !ov.whatsNewOpen &&
          !ov.lyricsOpen &&
          !ov.queueOpen
        ) {
          e.preventDefault();
          navRef.current.back();
          return;
        }
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const ov = overlayRef.current;
      // Lyrics answers Escape before the nav stack gets it: it covers the
      // page and hides the BackBar, so there is nothing else Escape can
      // usefully mean while it is open. Guarded on the overlays that own
      // Escape themselves — Preferences, What's New and the palette — so one
      // press never closes two things; the queue panel has no Escape handler
      // of its own, so nothing there to collide with (aria.fm-df1h).
      if (
        e.key === "Escape" &&
        ov.lyricsOpen &&
        !ov.preferencesOpen &&
        !ov.whatsNewOpen &&
        !ov.commandOpen
      ) {
        e.preventDefault();
        setLyricsOpen(false);
        return;
      }

      // ESC pops the nav stack when no modal/overlay is consuming it.
      // PreferencesModal has its own close path; the queue panel is a toggle,
      // not a stack entry, and lyrics is handled just above.
      if (
        e.key === "Escape" &&
        navRef.current.canBack &&
        !ov.preferencesOpen &&
        !ov.whatsNewOpen &&
        !ov.lyricsOpen &&
        !ov.queueOpen
      ) {
        e.preventDefault();
        navRef.current.back();
        return;
      }

      const pb = playbackRef.current;
      switch (e.key) {
        case " ": {
          e.preventDefault();
          // Ignore OS auto-repeat while space is held — one play/pause per
          // press. preventDefault still runs on repeats so a held space
          // doesn't scroll the page.
          if (e.repeat) break;
          handleTogglePlayback();
          break;
        }
        // Seek and skip act on the player holding this track; with the
        // transport parked (aria.fm-ry1t) there is none, and the bar's own
        // buttons are disabled for the same reason.
        case "ArrowLeft": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.max(0, (pb.progress_ms ?? 0) - 5000);
          handleSeek(next);
          break;
        }
        case "ArrowRight": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.min(
            pb.item.duration_ms,
            (pb.progress_ms ?? 0) + 5000,
          );
          handleSeek(next);
          break;
        }
        case "n":
        case "N":
          if (transportRef.current === "live") handleNext();
          break;
        case "p":
        case "P":
          if (transportRef.current === "live") handlePrev();
          break;
      }
    };
    // Mouse-side-button → nav.back is intentionally NOT wired in this
    // build. WebKitGTK + Wails3 alpha strips real button codes on
    // non-primary mouse presses, so right-click and side-button both
    // report button=0,buttons=0 on mousedown and there's no reliable
    // way to distinguish them. The previous heuristic caught right-
    // clicks too and navigated away whenever a context menu opened.
    // BackBar's UI button + keyboard back stay; physical side-button
    // can land again if a future WebKitGTK ships real button codes.
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);

  // renderDetail maps a detail route to its page. PageStack invokes this
  // for each card in the detail stack; card identity (and thus remount on
  // id change) comes from the route key in PageStack, so no key here.
  const renderDetail = (route: Route) => {
    const common = {
      currentTrackUri: playback?.item?.uri,
      isCurrentTrackPlaying: playback?.is_playing ?? false,
      pendingPlayUri,
      onTogglePlayback: handleTogglePlayback,
      onAddToQueue: handleAddToQueue,
    };
    switch (route.kind) {
      case "album":
        return (
          <AlbumPage
            id={route.id}
            heroKey={routeKey(route)}
            {...common}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "artist":
        return (
          <ArtistPage
            id={route.id}
            heroKey={routeKey(route)}
            {...common}
            onPlayTrackList={handlePlayTrackList}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "playlist":
        return (
          <PlaylistPage
            id={route.id}
            {...common}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "station":
        return (
          <StationPage
            seed={route.seed}
            currentTrackUri={common.currentTrackUri}
            isCurrentTrackPlaying={common.isCurrentTrackPlaying}
            pendingPlayUri={common.pendingPlayUri}
            onTogglePlayback={common.onTogglePlayback}
            onAddToQueue={common.onAddToQueue}
          />
        );
      case "show":
      case "episode":
        return <DetailPlaceholder kind={route.kind} id={route.id} />;
      default:
        return null;
    }
  };

  const hasDetails = nav.detailRoutes.length > 0;

  // animating is true for the duration of a page-transition slide (nav owns
  // the timing). While set, translating cards drop their visible scrollbar so
  // the native thumb doesn't ride along with the translate. Width is held
  // constant separately by scrollbar-gutter:stable (see below), so this gate
  // is purely cosmetic now — it never causes a reflow.
  const reducedMotion = usePrefersReducedMotion();
  const animating = nav.transitioning;

  // Signed out, the stage takes the whole window (aria.fm-h9f9). Rendering
  // the shell with its sidebar disabled around a placeholder read as a broken
  // app; before sign-in there is no chrome, because there is no app yet. The
  // sidebar, transport and dialogs below all need an account to do anything,
  // and toasts live above App in main.tsx's ToastProvider, so they survive.
  if (!signedIn) {
    return (
      <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
        <SignInStage version={version} busy={busy} onSignIn={handleSignIn} />
        {/* Zoom works before sign-in, so its readout does too. */}
        <ZoomHud />
      </div>
    );
  }

  return (
    <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
      <ZoomHud />
      <div className="relative flex-1 flex min-h-0">
        <Sidebar
          collapsed={sidebarCollapsed}
          onToggleCollapsed={() =>
            setSidebarMode(sidebarCollapsed ? "expanded" : "rail")
          }
          version={version}
          primary={nav.primary}
          deep={hasDetails}
          onNavigate={nav.reset}
          onOpenPalette={() => setCommandOpen(true)}
          signedIn={signedIn}
          sessionState={session?.state ?? "idle"}
          cacheStats={cacheStats}
          busy={busy}
          onSignIn={handleSignIn}
          onSignOut={() => setConfirmSignOut(true)}
          onOpenPreferences={() => setPreferencesOpen(true)}
        />

        {/* Below xs the docked sidebar is gone entirely (aria.fm-b0a4) — at
            that width 56px of rail is 12% of the window. Nav moves behind
            the BackBar's hamburger and opens as this overlay, which floats
            over the page instead of taking width from it. Every action
            closes it: a drawer you have to dismiss by hand is a drawer that
            eats the next tap. */}
        {navOpen && (
          <div
            className="absolute inset-0 z-50 flex xs:hidden"
            role="dialog"
            aria-modal="true"
            aria-label="Navigation"
          >
            <div
              className="absolute inset-0 bg-scrim/60"
              onClick={() => setNavOpen(false)}
            />
            <div className="relative h-full shadow-2xl">
              <Sidebar
                full
                onClose={() => setNavOpen(false)}
                version={version}
                primary={nav.primary}
                deep={hasDetails}
                onNavigate={(p) => {
                  nav.reset(p);
                  setNavOpen(false);
                }}
                onOpenPalette={() => {
                  setCommandOpen(true);
                  setNavOpen(false);
                }}
                signedIn={signedIn}
                sessionState={session?.state ?? "idle"}
                cacheStats={cacheStats}
                busy={busy}
                onSignIn={handleSignIn}
                onSignOut={() => setConfirmSignOut(true)}
                onOpenPreferences={() => {
                  setPreferencesOpen(true);
                  setNavOpen(false);
                }}
              />
            </div>
          </div>
        )}

        <div className="flex-1 min-w-0 flex flex-col">
          {signedIn && (
            <ConnectionBanner
              session={session}
              reach={reach}
              onRetry={handleRetryConnect}
              busy={busy}
            />
          )}
          {signedIn && !lyricsOpen && (
            <BackBar
              onOpenNav={() => setNavOpen(true)}
              onSearch={() => setCommandOpen(true)}
            />
          )}
          {/* Page content region. The base (Library/Search) stays mounted
              and scrolls in <main> so toggling between them — or popping
              back from a detail route — preserves scroll position, loaded
              data, and observers. Detail routes render as sliding cards over
              the base via PageStack; the base fades out + parallaxes left
              while a card covers it. The whole region hides for the lyrics
              overlay. */}
          <div
            // overflow-clip, not hidden: hidden makes this a scroll container
            // that scrollIntoView (from any page inside) can shift and the
            // wheel can't shift back — it held the whole stage, Library
            // included, cut off at the top until reload (aria.fm-fb7u).
            className="relative flex-1 min-h-0 overflow-clip"
            style={lyricsOpen && signedIn ? { display: "none" } : undefined}
          >
            {/* The user's backdrop, behind Library and Search (aria.fm-vq11).
                A sibling of <main> rather than a child: main is the scroll
                container, so an image inside it would scroll away with the
                rows. Out here it is viewport-stable, and it takes the same
                hasDetails fade so it leaves when a detail card — which has
                its own hero — covers the base. */}
            {signedIn && <PrimaryBackdrop hidden={hasDetails} />}
            {/* BEFORE <main>, not after. After, it painted over main's
                scrollbar and the thumb disappeared behind the frost
                (aria.fm-reop). Before, main — and so the scrollbar it
                draws — paints on top, while the strip still covers the
                backdrop beneath it, which is all it was ever for. */}
            {signedIn && (
              <PrimaryHeaderGutter hidden={hasDetails} route={nav.primary} />
            )}
            <main
              ref={mainRef}
              className="absolute inset-0"
              style={{
                // Cross-fade the base out while a detail card covers it (and
                // back in on pop-to-root). No transform — only the card moves.
                opacity: hasDetails ? 0 : 1,
                transition: reducedMotion ? "none" : PAGE_TRANSITION,
                // Drop the scrollbar while covered or mid-transition.
                overflowY: hasDetails || animating ? "hidden" : "auto",
                // Reserve the scrollbar gutter in every state. scrollbar-gutter
                // reserves the gutter whenever the element is a scroll container
                // (overflow auto/scroll/hidden alike — verified in this engine:
                // clientWidth is identical with the bar shown or hidden), so the
                // overflow auto<->hidden toggle above no longer changes content
                // width. Without it the page reflowed by the scrollbar's width
                // (~10px) at slide end — durations slid right, art looked zoomed.
                scrollbarGutter: "stable",
              }}
            >
              {/* OAuth succeeded but the account can't drive aria.fm — a
                  terminal state (aria.fm-i31 / aria.fm-089). Block the pane
                  with an explanation instead of letting every library fetch
                  403 into a broken-looking empty UI.

                  Shown ALONGSIDE the library rather than instead of it. A
                  ternary here unmounted the whole subtree, and React takes
                  every child's state with it — the loaded pages and the
                  scroll position included. That is aria.fm-qdud: a transient
                  session state emptied the library and sent the user back to
                  the top. Five lines below, library-vs-search already swaps
                  by display for exactly this reason; this was the one place
                  that swapped by unmount. */}
              <div
                // aria-hidden + inert so the covered library is not reachable
                // by screen reader or keyboard while the prompt is up.
                aria-hidden={blockedState ? true : undefined}
                inert={blockedState ? true : undefined}
                style={{ display: "contents" }}
              >
                <>
                  <div
                    style={{
                      display: nav.primary === "library" ? "block" : "none",
                    }}
                  >
                    <LibraryPage
                      scrollRoot={mainRef}
                      visible={nav.current.kind === "library"}
                      sessionState={session?.state ?? "idle"}
                      currentTrackUri={playback?.item?.uri}
                      isCurrentTrackPlaying={playback?.is_playing ?? false}
                      pendingPlayUri={pendingPlayUri}
                      onPlay={handlePlayFromLibrary}
                      onTogglePlayback={handleTogglePlayback}
                      onAddToQueue={handleAddToQueue}
                      onShuffle={handleShuffleLibrary}
                      onPlayUris={handlePlayUris}
                      onSearchCatalog={handleSearchCatalog}
                    />
                  </div>
                  <div
                    style={{
                      display: nav.primary === "search" ? "block" : "none",
                    }}
                  >
                    <SearchPage
                      visible={nav.current.kind === "search"}
                      seed={searchSeed}
                      currentTrackUri={playback?.item?.uri}
                      isCurrentTrackPlaying={playback?.is_playing ?? false}
                      pendingPlayUri={pendingPlayUri}
                      onPlayTrack={handlePlayTrack}
                      onTogglePlayback={handleTogglePlayback}
                      onAddToQueue={handleAddToQueue}
                    />
                  </div>
                </>
              </div>
            </main>
            {blockedState && (
              <div
                // Covers the pane rather than replacing it. Swapping the
                // subtree out through a ternary unmounted LibraryPage and took
                // its loaded pages with it (aria.fm-qdud); hiding it with
                // display:none keeps the component but collapses the scroll
                // container, and a browser zeroes scrollTop on a zero-height
                // scroller — so that loses the position anyway. Covering
                // leaves the library in flow, which is what preserves both.
                //
                // Sibling of <main>, not a child: <main> is the scroller, and
                // an absolutely positioned child of a scroller scrolls with
                // its content.
                className="absolute inset-0 z-30 bg-background"
              >
                <AccountBlockedPrompt
                  state={blockedState}
                  onSignOut={() => setConfirmSignOut(true)}
                  busy={busy}
                />
              </div>
            )}
            {signedIn && (
              <PageStack
                routes={nav.detailRoutes}
                animating={animating}
                renderRoute={renderDetail}
              />
            )}
          </div>
          {lyricsOpen && signedIn && (
            <div className="flex-1 min-h-0 flex flex-col">
              <LyricsPage
                track={playback?.item ?? undefined}
                progressMs={playback?.progress_ms ?? 0}
                isPlaying={playback?.is_playing ?? false}
                onClose={() => setLyricsOpen(false)}
              />
            </div>
          )}
        </div>

        <QueuePanel
          open={queueOpen}
          onClose={() => setQueueOpen(false)}
          playback={playback}
          onTogglePlayback={handleTogglePlayback}
        />
      </div>

      <NowPlayingBar
        playback={playback}
        transport={transport}
        onTogglePlayback={handleTogglePlayback}
        onPrev={handlePrev}
        onNext={handleNext}
        onSeek={handleSeek}
        onVolume={handleVolume}
        onSetShuffle={handleSetShuffle}
        onSetRepeat={handleSetRepeat}
        onToggleQueue={() => setQueueOpen((v) => !v)}
        onToggleLyrics={() => setLyricsOpen((v) => !v)}
        lyricsOpen={lyricsOpen}
      />

      {confirmSignOut && (
        <SignOutConfirm
          busy={busy}
          onCancel={() => setConfirmSignOut(false)}
          onConfirm={() => {
            setConfirmSignOut(false);
            void handleSignOut();
          }}
        />
      )}

      <PreferencesModal
        open={preferencesOpen}
        onClose={() => {
          setPreferencesOpen(false);
          // Re-fetch the sidebar denominator after the modal closes —
          // covers both Apply and Clear Cache exits.
          backend.GetCacheStats().then(setCacheStats).catch(() => {});
        }}
      />

      {whatsNew && (
        <WhatsNewModal
          notes={whatsNew}
          onClose={() => {
            setWhatsNew(null);
            // Every dismiss path (escape, click-outside, X) records the
            // version as seen so the modal fires once per version.
            backend.DismissWhatsNew().catch(() => {});
          }}
        />
      )}

      <CommandPalette
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
        onPlayTrack={handlePlayTrack}
        onPlayLibraryTrack={handlePlayFromLibrary}
        onQueueTrack={handleAddToQueue}
        onNavigate={nav.navigate}
        onSeeAllResults={handleSearchCatalog}
        onGoPrimary={nav.reset}
        onShuffle={handleShuffleLibrary}
        onOpenQueue={() => setQueueOpen(true)}
        onOpenPreferences={() => setPreferencesOpen(true)}
        onSignOut={() => setConfirmSignOut(true)}
      />

    </div>
  );
}

// restartRequest is the frontend half of app.resumeOptions (aria.fm-2ve) for
// a snapshot the backend no longer has (aria.fm-ry1t): album, playlist and
// collection contexts restart at the track inside the context so Next keeps
// advancing through it; anything else (an artist, a bare URI list, no
// context) restarts the track on its own. Position is the last one the dead
// process reported, at most one emitLoop tick (2s) behind the audio.
function restartRequest(pb: PlaybackState): PlayRequest {
  const uri = pb.item?.uri ?? "";
  const position_ms = Math.max(0, pb.progress_ms ?? 0);
  const ctx = pb.context;
  if (
    ctx?.uri &&
    (ctx.type === "album" || ctx.type === "playlist" || ctx.type === "collection")
  ) {
    return { context_uri: ctx.uri, offset_uri: uri, position_ms };
  }
  return { uris: [uri], position_ms };
}

// AccountBlockedPrompt is the full-pane terminal state when the signed-in
// account cannot use aria. Two cases, both from the pre-flight gate:
//   premium-required — the account is Spotify Free (librespot needs Premium)
//   not-registered   — the account isn't on aria's Spotify app allowlist
// Sign out is the only forward action (switch to a usable account).
function AccountBlockedPrompt({
  state,
  onSignOut,
  busy,
}: {
  state: "premium-required" | "not-registered";
  onSignOut: () => void;
  busy: boolean;
}) {
  const copy =
    state === "premium-required"
      ? {
          title: "aria.fm needs Spotify Premium",
          hint: "This Spotify account is on the Free plan. Playback runs through Spotify's device protocol, which is Premium-only — so aria can't stream on a Free account. Sign in with a Premium account to continue.",
        }
      : {
          title: "This account isn't set up for aria.fm yet",
          hint: "aria.fm is in Spotify's limited-access mode, so each account has to be added to its allowlist first. Ask the maintainer to add your Spotify account, then sign in again.",
        };
  return (
    <div className="h-full flex items-center justify-center">
      <EmptyState
        icon={<AlertTriangle size={48} strokeWidth={1.25} />}
        title={copy.title}
        hint={copy.hint}
        action={
          <button
            onClick={onSignOut}
            disabled={busy}
            className="flex items-center gap-2 px-4 py-2 text-sm bg-secondary hover:bg-secondary/80 text-foreground disabled:opacity-40 rounded-md transition"
          >
            <LogOut size={14} />
            Sign out
          </button>
        }
      />
    </div>
  );
}

// Stub for detail routes (album, artist, playlist, show, episode) until
// M2.2+ ships the real pages. Renders the route's kind+id so manual
// testing of the nav stack (push, back, scroll restore) has something
// visible to confirm against.
function DetailPlaceholder({ kind, id }: { kind: string; id: string }) {
  return (
    <div className="px-6 py-6">
      <header className="mb-6">
        <p className="text-[10px] uppercase tracking-widest text-muted-foreground/60">
          {kind}
        </p>
        <h1 className="text-2xl font-light mt-1">Coming soon</h1>
        <p className="text-xs text-muted-foreground/80 mt-1 font-mono">
          id: {id}
        </p>
      </header>
      <p className="text-sm text-muted-foreground">
        This {kind} page lands in a follow-up. Press Esc or Alt+← to go back.
      </p>
    </div>
  );
}

/**
 * Publish <main>'s reserved scrollbar gutter as --scrollbar-gutter.
 *
 * main is the scroller and carries scrollbar-gutter: stable, so its content
 * box stops ~10px short of the window. Anything inside it that is meant to
 * read as spanning the app — the pinned bar over the backdrop — stopped
 * there too, leaving a strip of un-frosted photo beside the scrollbar
 * (aria.fm-vq11). The bar bleeds back over the gutter by this much.
 *
 * Measured, not assumed: the width is the platform's, and it is 0 on an
 * overlay-scrollbar system where the bleed must therefore be nothing.
 */
function useScrollbarGutterVar(
  ref: React.RefObject<HTMLElement | null>,
  mounted: boolean,
) {
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => {
      const gutter = Math.max(0, el.offsetWidth - el.clientWidth);
      document.documentElement.style.setProperty("--scrollbar-gutter", `${gutter}px`);
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref, mounted]);
}
