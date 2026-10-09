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
import { CredentialStage } from "./components/CredentialStage";
import { SignInStage } from "./components/SignInStage";
import { useToast } from "./components/Toast";
import type { ToastHandle } from "./components/Toast";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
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
import { useGlobalShortcuts } from "./lib/useGlobalShortcuts";
import { logRejection } from "./lib/logRejection";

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
  // Seeded from the last run so a signed-in user doesn't see a SignInStage
  // flash before IsSignedIn answers. A stale true just lands LibraryPage in
  // its inline retry UI.
  const [signedIn, setSignedIn] = useState(
    () => localStorage.getItem("aria.wasSignedIn") === "1",
  );
  useEffect(() => {
    localStorage.setItem("aria.wasSignedIn", signedIn ? "1" : "0");
  }, [signedIn]);
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  // Whether the backend can reach Spotify, distinct from whether its
  // librespot session is up (aria.fm-o8dt): `session` can stay `connected`
  // for minutes through an outage.
  const [reach, setReach] = useState<ReachStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
  const queueCount = useQueueCount();
  // Whether the panel has had anything to show since it opened, so it closes
  // when a queue drains but not when it was empty on open (aria.fm-bq4w).
  const queueHadContent = useRef(false);
  // Sidebar width (aria.fm-b0a4): `auto` (rail below md, expanded above, the
  // default) until the user picks `rail` or `expanded`, which then holds at
  // every width. In localStorage so the first paint has the right width.
  const [sidebarMode, setSidebarMode] = useState<"auto" | "rail" | "expanded">(
    () => {
      const stored = localStorage.getItem("aria.sidebarMode");
      if (stored === "rail" || stored === "expanded" || stored === "auto") {
        return stored;
      }
      // Legacy boolean key: only its "collapsed" was an explicit choice.
      return localStorage.getItem("aria.sidebarRail") === "1" ? "rail" : "auto";
    },
  );
  useEffect(() => {
    localStorage.setItem("aria.sidebarMode", sidebarMode);
  }, [sidebarMode]);

  // Derived, so a resize moves an `auto` sidebar without touching the
  // preference.
  const wideViewport = useMediaQuery("(min-width: 48rem)");
  const sidebarCollapsed =
    sidebarMode === "rail" || (sidebarMode === "auto" && !wideViewport);

  // Off-canvas nav, below xs only (aria.fm-b0a4). Drop the open state at the
  // CSS breakpoint, or the drawer springs back on the next narrowing.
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
  // Walltime of the last player:paused / player:playing FFI event. The Web
  // API state lags local librespot state after a transport click, so while an
  // FFI event is recent, playback:state keeps the local is_playing
  // (aria.fm-4y6).
  const lastPlayerEventRef = useRef<number>(0);
  // ms — sized to cover one emitLoop tick (2s) plus Web API propagation.
  const PLAYER_EVENT_AUTH_WINDOW_MS = 5000;

  // Live playback for handlers that must not re-bind on every progress tick:
  // the play commands, the keymap and the outage handling read it here.
  const playbackRef = useRef(playback);
  playbackRef.current = playback;
  const {
    link,
    setCarried,
    carriedRef,
    transport,
    transportRef,
    clearOutageToast,
  } = useConnectionHealth({
    reach,
    toast,
    playbackRef,
    setPlayback,
    onBackendReturned: () => {
      // A fresh process: re-fetch what was fetched once on mount. Not
      // playback: the new process has none, and whatever it gains arrives
      // as playback:state and replaces the carried snapshot.
      backend.IsSignedIn().then(setSignedIn).catch(logRejection("IsSignedIn"));
      backend.GetSessionState().then(setSession).catch(logRejection("GetSessionState"));
      backend.GetReachState().then(setReach).catch(logRejection("GetReachState"));
      backend.GetCacheStats().then(setCacheStats).catch(logRejection("GetCacheStats"));
      backend
        .ActiveRadioSeed()
        .then((seed) => {
          if (seed) radioState.setStarted(seed);
          else radioState.setStopped();
        })
        .catch(logRejection("ActiveRadioSeed"));
    },
  });

  // A terminal account state blocks the pane, but must never unmount the
  // library underneath it (aria.fm-qdud). Carries the narrowed state rather
  // than a boolean so the prompt keeps its literal-union prop type.
  const blockedState =
    session?.state === "premium-required" || session?.state === "not-registered"
      ? session.state
      : null;

  useEffect(() => {
    // playback:state is emitted only on change, so seed the bar or a client
    // that loads between changes shows nothing for up to a track
    // (aria.fm-31dr).
    backend
      .CurrentPlaybackSnapshot()
      .then((ps) => {
        // Never clobber a live event that arrived first: the socket can beat
        // this request, and the event is the fresher of the two.
        if (ps) setPlayback((prev) => prev ?? ps);
      })
      .catch(logRejection("CurrentPlaybackSnapshot"));
    backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
    backend.IsSignedIn().then(setSignedIn).catch(logRejection("IsSignedIn"));
    backend.GetSessionState().then(setSession).catch(logRejection("GetSessionState"));
    backend.GetReachState().then(setReach).catch(logRejection("GetReachState"));
    backend.GetCacheStats().then(setCacheStats).catch(logRejection("GetCacheStats"));
    // Seed the hotkey-hint mode so KeyCaps honor the preference from first
    // paint; Preferences applies later changes live via setHintMode.
    backend
      .GetSettings()
      .then((s) => {
        setHintMode(s.ui?.hotkey_hints);
        // No crossfade on launch, or the native palette flashes first
        // (aria.fm-dxxs).
        const r = resolveTheme(s.ui?.theme);
        void applyTheme(pageHost(), r.application, { animate: false });
      })
      .catch(logRejection("GetSettings"));
    // The backend owns the What's New gate; null means stay silent.
    backend
      .PendingWhatsNew()
      .then((n) => {
        if (n) setWhatsNew(n);
      })
      .catch(logRejection("PendingWhatsNew"));

    const refreshCache = () => {
      backend.GetCacheStats().then(setCacheStats).catch(logRejection("GetCacheStats"));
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
        // Inside the auth window, keep local is_playing, and when paused
        // also local progress_ms: Spotify keeps advancing it for ~1-2s
        // after a pause, which steps the lyrics highlight off the paused
        // line.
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
        // ConnectionBanner covers the transient states; toast only when
        // idle or connected, where the error is genuinely unexpected.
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

    // Periodic rather than per-tick so cache growth shows without flooding
    // the event bus.
    const cacheTimer = window.setInterval(refreshCache, 30_000);

    return () => {
      handlers.forEach((off) => off());
      window.clearInterval(cacheTimer);
    };
  }, [toast, clearOutageToast]);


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

  // Stable across renders so the handlers passed to memoized TrackRows don't
  // re-render every row on each playback tick.
  const runQuiet = useCallback(
    async (fn: () => Promise<void>) => {
      try {
        await fn();
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        // 403 "Restriction violated" means a transport command raced state
        // (e.g. Pause while paused); the next tick reconciles.
        if (msg.includes("403") && msg.includes("Restriction violated")) return;
        // The banner already covers an unhealthy session...
        const sess = sessionRef.current?.state;
        if (sess === "reconnecting" || sess === "disconnected") return;
        // ...or a dead backend (aria.fm-ry1t).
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

  // Sign out costs a full OAuth round trip to undo, so every entry point
  // opens this confirmation instead (aria.fm-so1).
  const [confirmSignOut, setConfirmSignOut] = useState(false);

  const handleSignOut = () =>
    run(async () => {
      await backend.SignOut();
      clearAccountProfile();
      setSignedIn(false);
      setPlayback(null);
    });

  // Warm the account profile and avatar so Preferences ▸ Account paints
  // instantly.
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
      .catch(logRejection("ActiveRadioSeed"));
  }, [signedIn]);

  const handleRetryConnect = () =>
    run(async () => {
      await backend.RetryConnect();
    });

  const {
    handlePrev,
    handleNext,
    handleSeek,
    handleVolume,
    handleSetShuffle,
    handleSetRepeat,
    pendingPlayUri,
    handleTogglePlayback,
    handlePlayTrack,
    handlePlayFromLibrary,
    handleShuffleLibrary,
    handlePlayInContext,
    handlePlayTrackList,
    handleAddToQueue,
    handlePlayUris,
  } = usePlaybackCommands({
    playback,
    setPlayback,
    playbackRef,
    runQuiet,
    carriedRef,
    transportRef,
    setCarried,
    clearOutageToast,
  });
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

  // Refs, so the keymap (useGlobalShortcuts) reads the latest nav and
  // overlay state without re-binding on every nav push.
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

  // Display scale (aria.fm-js84): mod +/-/0. Outside the signed-in keymap so
  // it works on the sign-in stage. Bound only where the shell owns zoom; in a
  // browser these keys stay the browser's.
  useEffect(() => {
    zoom.init();
    if (!zoom.supported()) return;
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey) return;
      // Accept every spelling so the chord works on any layout and numpad.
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

  useGlobalShortcuts({
    signedIn,
    overlayRef,
    navRef,
    playbackRef,
    transportRef,
    setCommandOpen,
    setQueueOpen,
    setPreferencesOpen,
    setLyricsOpen,
    runQuiet,
    handleTogglePlayback,
    handleSeek,
    handleNext,
    handlePrev,
  });

  // renderDetail maps a detail route to its page. No key here: PageStack
  // keys each card by route.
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

  // While a page transition slides, cards hide their scrollbar so the thumb
  // doesn't ride along. Cosmetic only; scrollbar-gutter:stable holds width.
  const reducedMotion = usePrefersReducedMotion();
  const animating = nav.transitioning;

  // No credential for the backend (aria.fm-hl3n.6): every call is refused,
  // so say that, rather than offer a sign-in that can't work.
  if (link === "unauthorized") {
    return (
      <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
        <CredentialStage />
        <ZoomHud />
      </div>
    );
  }

  // Signed out, the stage takes the whole window with no chrome
  // (aria.fm-h9f9). Toasts live above App, so they survive.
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

        {/* Below xs the docked sidebar is gone (aria.fm-b0a4) and nav opens
            as this overlay from the BackBar's hamburger. Every action closes
            it, or it eats the next tap. */}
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
          {/* The base (Library/Search) stays mounted and scrolls in <main> so
              switching or popping back preserves scroll and loaded data.
              Detail routes slide over it as PageStack cards while the base
              fades out. */}
          <div
            // overflow-clip, not hidden: hidden makes a scroll container
            // that scrollIntoView can shift and the wheel can't shift back
            // (aria.fm-fb7u).
            className="relative flex-1 min-h-0 overflow-clip"
            style={lyricsOpen && signedIn ? { display: "none" } : undefined}
          >
            <main
              ref={mainRef}
              className="absolute inset-0"
              style={{
                // Fade only; only the card moves.
                opacity: hasDetails ? 0 : 1,
                transition: reducedMotion ? "none" : PAGE_TRANSITION,
                // Drop the scrollbar while covered or mid-transition.
                overflowY: hasDetails || animating ? "hidden" : "auto",
                // Keeps the auto<->hidden toggle above from changing content
                // width; it reserves the gutter for hidden too.
                scrollbarGutter: "stable",
              }}
            >
              {/* A blocked account (aria.fm-i31 / aria.fm-089) is covered,
                  not unmounted, so the library keeps its pages and scroll
                  (aria.fm-qdud). */}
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
                // Covers rather than hides: display:none would collapse the
                // scroller and zero scrollTop (aria.fm-qdud). A sibling of
                // <main>, because a child would scroll with its content.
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
          // Apply and Clear cache both change the sidebar readout.
          backend.GetCacheStats().then(setCacheStats).catch(logRejection("GetCacheStats"));
        }}
      />

      {whatsNew && (
        <WhatsNewModal
          notes={whatsNew}
          onClose={() => {
            setWhatsNew(null);
            // Every dismiss path (escape, click-outside, X) records the
            // version as seen so the modal fires once per version.
            backend.DismissWhatsNew().catch(logRejection("DismissWhatsNew"));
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

// Whether the backend process is there, and what the UI does when it goes
// and comes back (aria.fm-ry1t, aria.fm-vaqs, aria.fm-3j7i). AppContent owns
// the state re-fetched on return, via onBackendReturned.
function useConnectionHealth({
  reach,
  toast,
  playbackRef,
  setPlayback,
  onBackendReturned,
}: {
  reach: ReachStatePayload | null;
  toast: ReturnType<typeof useToast>;
  playbackRef: React.RefObject<PlaybackState | null>;
  setPlayback: React.Dispatch<React.SetStateAction<PlaybackState | null>>;
  onBackendReturned: () => void;
}) {
  // Read through a ref so the transition effect keeps its [link, toast]
  // deps.
  const onBackendReturnedRef = useRef(onBackendReturned);
  onBackendReturnedRef.current = onBackendReturned;

  // Reachability of the backend process itself, from the event socket
  // (aria.fm-ry1t). "closed" means a link existed and dropped, i.e. the
  // backend process died.
  const link = useSyncExternalStore(onLinkStatus, linkStatus);
  // Whether the outage actually took playback down — decides whether the
  // recovery wording mentions pressing play (aria.fm-ry1t).
  const outageStoppedPlaybackRef = useRef(false);
  const backendDown = link === "closed";
  // True while `playback` is a snapshot carried over from a backend process
  // that has since died. Play restarts it through the new process (see
  // handleTogglePlayback); the rest of the transport waits for real state.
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
  // The sticky outage toast, reworded when the backend returns and retracted
  // once playback resumes (aria.fm-vaqs). null when none is showing.
  const outageToastRef = useRef<ToastHandle | null>(null);
  const clearOutageToast = useCallback(() => {
    outageToastRef.current?.dismiss();
    outageToastRef.current = null;
  }, []);

  // Backend process lost / back (aria.fm-ry1t). Deliberately leaves the view
  // alone so scroll position, loaded pages and filter text survive.
  const prevLinkRef = useRef(link);
  useEffect(() => {
    const prev = prevLinkRef.current;
    prevLinkRef.current = link;
    if (link === prev) return;

    if (link === "closed") {
      // The audio died with the process. Freeze the bar as paused rather
      // than blanking it, so play can restart the snapshot later; the
      // frontend twin of app.freezePlayback (aria.fm-2ve).
      const pb = playbackRef.current;
      const wasPlaying = !!pb?.item && pb.is_playing;
      if (pb?.item) {
        setPlayback({ ...pb, is_playing: false });
        setCarried(true);
      }
      // Sticky so the explanation is still there when the user comes back
      // (aria.fm-vaqs). It is the only report of a dead backend, so it shows
      // even when nothing was playing. A second death rewords, not stacks.
      outageStoppedPlaybackRef.current = wasPlaying;
      const msg = wasPlaying
        ? "Playback stopped: the aria.fm background service stopped. Waiting for it to come back…"
        : "The aria.fm background service stopped. Waiting for it to come back…";
      // "warn", not "error": the backend comes back on its own (aria.fm-ry1t).
      if (outageToastRef.current) outageToastRef.current.update(msg, "warn");
      else outageToastRef.current = toast.pushSticky(msg, "warn");
      return;
    }

    if (link === "open" && prev === "closed") {
      onBackendReturnedRef.current();
      // No auto-resume (aria.fm-ry1t): the toast hands the next move to the
      // user.
      outageToastRef.current?.update(
        outageStoppedPlaybackRef.current
          ? "The aria.fm background service restarted. Playback stopped — press play to pick up where you left off."
          : "The aria.fm background service is back.",
        "info",
      );
    }
  }, [link, toast]);

  return {
    link,
    setCarried,
    carriedRef,
    transport,
    transportRef,
    clearOutageToast,
  };
}

// Transport and play commands (aria.fm-3j7i). In this module, not its own
// file, because it is typed on the provider's PlaybackState and
// restartRequest below; it can move once playback state uses the SDK types.
function usePlaybackCommands({
  playback,
  setPlayback,
  playbackRef,
  runQuiet,
  carriedRef,
  transportRef,
  setCarried,
  clearOutageToast,
}: {
  playback: PlaybackState | null;
  setPlayback: React.Dispatch<React.SetStateAction<PlaybackState | null>>;
  playbackRef: React.RefObject<PlaybackState | null>;
  runQuiet: (fn: () => Promise<void>) => Promise<void>;
  carriedRef: React.RefObject<boolean>;
  transportRef: React.RefObject<TransportMode>;
  setCarried: React.Dispatch<React.SetStateAction<boolean>>;
  clearOutageToast: () => void;
}) {
  // Transport actions update local state optimistically; the next
  // playback:state emit reconciles. (Play/pause is below markPending, which
  // it needs.)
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

  // pendingPlayUri drives the spinner between a play click and the first
  // playback transition. A 3s timer evicts it if the play never lands.
  const [pendingPlayUri, setPendingPlayUri] = useState<string | null>(null);
  // playback.item.uri when pendingPlayUri was set, so a transition is
  // detectable even when is_playing was already true.
  const pendingSnapshotRef = useRef<string | null>(null);
  useEffect(() => {
    if (!pendingPlayUri) return;
    const cur = playback?.item?.uri ?? null;
    // Context plays report the first track's URI, never the context URI,
    // so any item change also counts.
    const transitioned = cur !== null && cur !== pendingSnapshotRef.current;
    const matched = cur === pendingPlayUri && playback?.is_playing;
    if (matched || transitioned) {
      setPendingPlayUri(null);
      return;
    }
    const t = window.setTimeout(() => setPendingPlayUri(null), 3000);
    return () => window.clearTimeout(t);
  }, [pendingPlayUri, playback?.item?.uri, playback?.is_playing]);

  // Reads playbackRef so it is correct even from a stale closure.
  const markPending = useCallback((uri: string) => {
    pendingSnapshotRef.current = playbackRef.current?.item?.uri ?? null;
    setPendingPlayUri(uri);
  }, []);

  // One transport call at a time, latest intent wins (aria.fm-e5ok). In a
  // ref so the in-flight flag survives re-renders.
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
      // Play, not Resume: the new process has nothing loaded to un-pause.
      // This also retracts the outage toast (aria.fm-vaqs).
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
    // Deliberately the optimistic value: the user toggles from what the bar
    // shows.
    const wasPlaying = pb?.is_playing ?? false;
    const want = !wasPlaying;
    setPlayback((p) => (p ? { ...p, is_playing: want } : p));
    // request() collapses clicks during an outstanding call into one intent
    // (aria.fm-e5ok).
    runQuiet(() => playToggleRef.current.request(want));
  }, [runQuiet, markPending, clearOutageToast]);

  // Each play helper marks the clicked surface pending: the context URI for
  // a header Play button, the track URI for a row.
  const handlePlayTrack = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.Play({ uris: [uri] }));
    },
    [markPending, runQuiet],
  );
  // Library plays use the Liked Songs context so Next advances through the
  // library.
  const handlePlayFromLibrary = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.PlayFromLibrary(uri));
    },
    [markPending, runQuiet],
  );
  // No URI to mark pending; the Library button spins on the promise.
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
  // For track lists with no context URI (an artist's top tracks). A single
  // URI would end with no successor and leave Spotify stuck.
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
  return {
    handlePrev,
    handleNext,
    handleSeek,
    handleVolume,
    handleSetShuffle,
    handleSetRepeat,
    pendingPlayUri,
    handleTogglePlayback,
    handlePlayTrack,
    handlePlayFromLibrary,
    handleShuffleLibrary,
    handlePlayInContext,
    handlePlayTrackList,
    handleAddToQueue,
    handlePlayUris,
  };
}

// restartRequest is the frontend twin of app.resumeOptions (aria.fm-2ve) for
// a snapshot the backend no longer has (aria.fm-ry1t). Album, playlist and
// collection contexts restart inside the context so Next keeps advancing;
// anything else restarts the track alone.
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

// AccountBlockedPrompt is the full-pane terminal state from the pre-flight
// gate: a Free account (librespot needs Premium) or one missing from the
// Spotify app allowlist. Sign out is the only way forward.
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

// Stub for the show and episode routes, which have no real page yet.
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
