import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "./lib/events";
import { AlertTriangle, LogIn, LogOut, Music } from "lucide-react";
import * as backend from "./lib/backend";
import { formatError } from "./lib/format";
import * as radioState from "./lib/radioState";
import { setHintMode } from "./lib/hintPrefs";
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
} from "./components/PageStack";
import { ConnectionBanner } from "./components/ConnectionBanner";
import { CommandPalette } from "./components/CommandPalette";
import { NowPlayingBar } from "./components/NowPlayingBar";
import { PreferencesModal } from "./components/PreferencesModal";
import { QueuePanel } from "./components/QueuePanel";
import { WhatsNewModal } from "./components/WhatsNew";
import { Sidebar } from "./components/Sidebar";
import { EmptyState } from "./components/EmptyState";
import { useToast } from "./components/Toast";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
import { LibraryPage } from "./pages/LibraryPage";
import { LyricsPage } from "./pages/LyricsPage";
import { PlaylistPage } from "./pages/PlaylistPage";
import { StationPage } from "./pages/StationPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, RepeatState } from "./types/spotify";
import type { CacheStats, Route, SessionStatePayload, WhatsNewNotes } from "./types/ui";
import { routeKey } from "./types/ui";
import { HeroBackdropProvider } from "./components/HeroBackdrop";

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
  // on the very first commit instead of a SignInPrompt flash + an extra
  // commit behind the IsSignedIn round trip. The RPC below reconciles the
  // real answer, and connect:revoked still drops to sign-in. A stale true
  // just means LibraryPage's first fetch fails into its inline retry UI.
  const [signedIn, setSignedIn] = useState(
    () => localStorage.getItem("aria.wasSignedIn") === "1",
  );
  useEffect(() => {
    localStorage.setItem("aria.wasSignedIn", signedIn ? "1" : "0");
  }, [signedIn]);
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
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

  useEffect(() => {
    backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
    backend.IsSignedIn().then(setSignedIn).catch(() => {});
    backend.GetSessionState().then(setSession).catch(() => {});
    backend.GetCacheStats().then(setCacheStats).catch(() => {});
    // Seed the hotkey-hint mode so KeyCaps honor the preference from first
    // paint; Preferences applies later changes live via setHintMode.
    backend
      .GetSettings()
      .then((s) => setHintMode(s.ui?.hotkey_hints))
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
        setPlayback((p) => (p ? { ...p, is_playing: true } : p));
      }),
      Events.On("session:state", (ev) => {
        setSession(ev.data as SessionStatePayload);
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
  }, [toast]);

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
  // runQuiet surfaces any backend error.
  const handleTogglePlayback = useCallback(() => {
    // Read latest playback via ref so this stays stable across ticks.
    const wasPlaying = playbackRef.current?.is_playing ?? false;
    setPlayback((p) => (p ? { ...p, is_playing: !wasPlaying } : p));
    runQuiet(() => (wasPlaying ? backend.Pause() : backend.Resume()));
  }, [runQuiet]);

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

      const t = e.target as HTMLElement | null;
      if (
        t &&
        (t.tagName === "INPUT" ||
          t.tagName === "TEXTAREA" ||
          t.isContentEditable)
      )
        return;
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

      // ESC pops the nav stack when no modal/overlay is consuming it.
      // PreferencesModal has its own close path; the lyrics overlay and
      // queue panel are toggles, not stack entries.
      const ov = overlayRef.current;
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
          const wasPlaying = pb?.is_playing ?? false;
          setPlayback((p) => (p ? { ...p, is_playing: !wasPlaying } : p));
          runQuiet(() => (wasPlaying ? backend.Pause() : backend.Resume()));
          break;
        }
        case "ArrowLeft": {
          if (!pb?.item) return;
          e.preventDefault();
          const next = Math.max(0, (pb.progress_ms ?? 0) - 5000);
          handleSeek(next);
          break;
        }
        case "ArrowRight": {
          if (!pb?.item) return;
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
          handleNext();
          break;
        case "p":
        case "P":
          handlePrev();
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

  return (
    <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
      <div className="flex-1 flex min-h-0">
        <Sidebar
          version={version}
          primary={nav.primary}
          onNavigate={nav.reset}
          onOpenPalette={() => setCommandOpen(true)}
          onToggleQueue={() => setQueueOpen((v) => !v)}
          queueOpen={queueOpen}
          signedIn={signedIn}
          sessionState={session?.state ?? "idle"}
          cacheStats={cacheStats}
          busy={busy}
          onSignIn={handleSignIn}
          onSignOut={handleSignOut}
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
            className="fixed inset-0 z-50 flex xs:hidden"
            role="dialog"
            aria-modal="true"
            aria-label="Navigation"
          >
            <div
              className="absolute inset-0 bg-black/60"
              onClick={() => setNavOpen(false)}
            />
            <div className="relative shadow-2xl">
              <Sidebar
                full
                version={version}
                primary={nav.primary}
                onNavigate={(p) => {
                  nav.reset(p);
                  setNavOpen(false);
                }}
                onOpenPalette={() => {
                  setCommandOpen(true);
                  setNavOpen(false);
                }}
                onToggleQueue={() => {
                  setQueueOpen((v) => !v);
                  setNavOpen(false);
                }}
                queueOpen={queueOpen}
                signedIn={signedIn}
                sessionState={session?.state ?? "idle"}
                cacheStats={cacheStats}
                busy={busy}
                onSignIn={handleSignIn}
                onSignOut={handleSignOut}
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
              onRetry={handleRetryConnect}
              busy={busy}
            />
          )}
          {signedIn && !lyricsOpen && (
            <BackBar onOpenNav={() => setNavOpen(true)} />
          )}
          {/* Page content region. The base (Library/Search) stays mounted
              and scrolls in <main> so toggling between them — or popping
              back from a detail route — preserves scroll position, loaded
              data, and observers. Detail routes render as sliding cards over
              the base via PageStack; the base fades out + parallaxes left
              while a card covers it. The whole region hides for the lyrics
              overlay. */}
          <div
            className="relative flex-1 min-h-0 overflow-hidden"
            style={lyricsOpen && signedIn ? { display: "none" } : undefined}
          >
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
              {!signedIn ? (
                <SignInPrompt onSignIn={handleSignIn} busy={busy} />
              ) : session?.state === "premium-required" ||
                session?.state === "not-registered" ? (
                // OAuth succeeded but the account can't drive aria — a
                // terminal state (aria.fm-i31 / aria.fm-089). Block the whole
                // pane with an explanation instead of letting every library
                // fetch 403 into a broken-looking empty UI.
                <AccountBlockedPrompt
                  state={session.state}
                  onSignOut={handleSignOut}
                  busy={busy}
                />
              ) : (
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
              )}
            </main>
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
              />
            </div>
          )}
        </div>

        <QueuePanel open={queueOpen} onClose={() => setQueueOpen(false)} />
      </div>

      <NowPlayingBar
        playback={playback}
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
        onSignOut={handleSignOut}
      />

    </div>
  );
}

function SignInPrompt({
  onSignIn,
  busy,
}: {
  onSignIn: () => void;
  busy: boolean;
}) {
  return (
    <div className="h-full flex items-center justify-center">
      <EmptyState
        icon={<Music size={48} strokeWidth={1.25} />}
        title="Sign in to start listening"
        hint="aria.fm connects to your Spotify account and acts as your active playback device. Premium required."
        action={
          <button
            onClick={onSignIn}
            disabled={busy}
            className="flex items-center gap-2 px-4 py-2 text-sm bg-primary hover:bg-primary/90 text-primary-foreground disabled:opacity-40 rounded-md transition"
          >
            <LogIn size={14} />
            Sign in with Spotify
          </button>
        }
      />
    </div>
  );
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
