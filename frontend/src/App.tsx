import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { LogIn, Music } from "lucide-react";
import * as backend from "./lib/backend";
import { recentContextMenuActivity } from "./lib/contextMenu";
import { NavProvider, useNav } from "./lib/nav";
import { BackBar } from "./components/BackBar";
import { ConnectionBanner } from "./components/ConnectionBanner";
import { NowPlayingBar } from "./components/NowPlayingBar";
import { PreferencesModal } from "./components/PreferencesModal";
import { QueuePanel } from "./components/QueuePanel";
import { Sidebar } from "./components/Sidebar";
import { EmptyState } from "./components/EmptyState";
import { useToast } from "./components/Toast";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
import { LibraryPage } from "./pages/LibraryPage";
import { LyricsPage } from "./pages/LyricsPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, RepeatState } from "./types/spotify";
import type { CacheStats, SessionStatePayload } from "./types/ui";

export default function App() {
  // mainRef is created at the top-level shell so NavProvider can wire its
  // scroll-restore listeners to the same <main> that AppContent renders
  // into. AppContent owns every other piece of state.
  const mainRef = useRef<HTMLElement>(null);
  return (
    <NavProvider scrollRoot={mainRef}>
      <AppContent mainRef={mainRef} />
    </NavProvider>
  );
}

function AppContent({
  mainRef,
}: {
  mainRef: React.RefObject<HTMLElement>;
}) {
  const nav = useNav();
  const [version, setVersion] = useState<string>("…");
  const [signedIn, setSignedIn] = useState(false);
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
  const [lyricsOpen, setLyricsOpen] = useState(false);
  const [preferencesOpen, setPreferencesOpen] = useState(false);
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
      toast.push(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const runQuiet = async (fn: () => Promise<void>) => {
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
      toast.push(msg);
    }
  };

  const handleSignIn = () =>
    run(async () => {
      await backend.SignIn();
      setSignedIn(true);
    });

  const handleSignOut = () =>
    run(async () => {
      await backend.SignOut();
      setSignedIn(false);
      setPlayback(null);
    });

  const handleRetryConnect = () =>
    run(async () => {
      await backend.RetryConnect();
    });

  // Transport actions optimistically mutate local playback state so the UI
  // flips instantly. The next playback:state emit (≤2s) reconciles, and
  // runQuiet surfaces any backend error.
  const handleTogglePlayback = () => {
    const wasPlaying = playback?.is_playing ?? false;
    setPlayback((p) => (p ? { ...p, is_playing: !wasPlaying } : p));
    runQuiet(() => (wasPlaying ? backend.Pause() : backend.Resume()));
  };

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
  const markPending = (uri: string) => {
    pendingSnapshotRef.current = playbackRef.current?.item?.uri ?? null;
    setPendingPlayUri(uri);
  };

  // Each play helper sets pendingPlayUri to the surface the user just
  // clicked. For context plays without a track offset (e.g. album/
  // playlist Play button) we use the context URI as the key so that
  // header-level button can render its own spinner; track-row clicks
  // use the specific track URI.
  const handlePlayTrack = (uri: string) => {
    markPending(uri);
    return runQuiet(() => backend.Play({ uris: [uri] }));
  };
  // Library plays use the Liked Songs context so Next/Previous auto-advance
  // through the user's library after the clicked track finishes. Search
  // results stay on the single-URI path — no context to advance through.
  const handlePlayFromLibrary = (uri: string) => {
    markPending(uri);
    return runQuiet(() => backend.PlayFromLibrary(uri));
  };
  const handlePlayContext = (uri: string) => {
    markPending(uri);
    return runQuiet(() => backend.Play({ context_uri: uri }));
  };
  // Used by detail pages where row click should start at THIS track but
  // keep the album/playlist context so Next advances through it.
  const handlePlayInContext = (contextUri: string, trackUri?: string) => {
    markPending(trackUri ?? contextUri);
    return runQuiet(() =>
      backend.Play({ context_uri: contextUri, offset_uri: trackUri }),
    );
  };
  // For finite track lists with no natural context URI — e.g. an artist's
  // top tracks, which span multiple albums. Spotify treats the URI list
  // as the playback context so Next advances through the rest. Without
  // this, clicking a single top-track sends only that one URI; the track
  // ends with no successor and Spotify enters a stuck state.
  const handlePlayTrackList = (uris: string[], offsetUri?: string) => {
    markPending(offsetUri ?? uris[0]);
    return runQuiet(() => backend.Play({ uris, offset_uri: offsetUri }));
  };
  const handleAddToQueue = (uri: string) =>
    runQuiet(() => backend.AddToQueue(uri));

  // Keyboard shortcuts. Reads latest playback / nav state via ref so the
  // listener doesn't need to re-bind on every progress tick or nav push.
  // Skips when focus is in an editable element so search input typing
  // isn't hijacked.
  const playbackRef = useRef(playback);
  playbackRef.current = playback;
  const navRef = useRef(nav);
  navRef.current = nav;
  const overlayRef = useRef({ preferencesOpen, lyricsOpen, queueOpen });
  overlayRef.current = { preferencesOpen, lyricsOpen, queueOpen };

  useEffect(() => {
    if (!signedIn) return;
    const onKey = (e: KeyboardEvent) => {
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
    // Mouse side-button (Mouse4 / back) → nav.back.
    //
    // WebKitGTK in this Wails3 build doesn't expose the real button
    // code on non-primary presses (everything reports button=0), and
    // it intermittently swallows the mouseup / auxclick half of the
    // sequence — only mousedown reliably fires. The signature for a
    // side-button press is:
    //
    //   mousedown event with button=0 AND buttons=0
    //
    // Normal left clicks have buttons=1 (left held) on mousedown. So
    // buttons=0 on mousedown uniquely identifies a non-primary press.
    // auxclick is still wired as a redundant signal for the cases
    // where the full event sequence does fire, deduped on the same
    // tick via lastBackAt.
    //
    // Right-clicks under WebKitGTK *also* match button=0,buttons=0 —
    // there's no way to distinguish them from a side-button press at
    // the mousedown level. To keep the right-click context menus from
    // accidentally navigating, the back-nav fire is deferred by a few
    // ticks and cancelled if a `contextmenu` event arrives in that
    // window. Side-buttons don't trigger contextmenu in any sane
    // configuration, so the signal is robust.
    let lastBackAt = 0;
    let pendingBackTimer: number | null = null;
    const cancelPendingBack = () => {
      if (pendingBackTimer != null) {
        window.clearTimeout(pendingBackTimer);
        pendingBackTimer = null;
      }
    };
    const fireBack = () => {
      const now = Date.now();
      if (now - lastBackAt < 250) return;
      const ov = overlayRef.current;
      if (
        !navRef.current.canBack ||
        ov.preferencesOpen ||
        ov.lyricsOpen ||
        ov.queueOpen
      )
        return;
      lastBackAt = now;
      navRef.current.back();
    };
    const onMouseDown = (e: MouseEvent) => {
      if (e.button === 0 && e.buttons === 0) {
        e.preventDefault();
        cancelPendingBack();
        // Two cancel paths: (a) a synchronous contextmenu event arrives
        // before the timer (the cheap case); (b) the timer elapses and
        // we ask the ContextMenuProvider whether it just opened a menu
        // (covers WebKitGTK builds where the window-level contextmenu
        // event doesn't bubble reliably). 80ms gives the synthetic
        // React onContextMenu handler enough headroom to run and
        // record its timestamp before we check.
        pendingBackTimer = window.setTimeout(() => {
          pendingBackTimer = null;
          if (recentContextMenuActivity()) return;
          fireBack();
        }, 80);
      }
    };
    const onContextMenu = () => {
      // Belt to the recentContextMenuActivity()-suspenders. Fires when
      // the native contextmenu event does reach window (works in most
      // builds); the timestamp check covers when it doesn't.
      cancelPendingBack();
    };
    const onAuxClick = (e: MouseEvent) => {
      e.preventDefault();
      cancelPendingBack();
      fireBack();
    };
    window.addEventListener("keydown", onKey);
    window.addEventListener("mousedown", onMouseDown);
    window.addEventListener("contextmenu", onContextMenu, true);
    window.addEventListener("auxclick", onAuxClick);
    return () => {
      cancelPendingBack();
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("mousedown", onMouseDown);
      window.removeEventListener("contextmenu", onContextMenu, true);
      window.removeEventListener("auxclick", onAuxClick);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);

  return (
    <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
      <div className="flex-1 flex min-h-0">
        <Sidebar
          version={version}
          primary={nav.primary}
          onNavigate={nav.reset}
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

        <div className="flex-1 min-w-0 flex flex-col">
          {signedIn && (
            <ConnectionBanner
              session={session}
              onRetry={handleRetryConnect}
              busy={busy}
            />
          )}
          {signedIn && !lyricsOpen && <BackBar />}
          {/* Primary pages (Library, Search) stay mounted always so that
              toggling between them — or popping back from a detail route —
              preserves scroll position, loaded data, and observers. The
              lyrics overlay hides this whole <main> via display:none for
              the same reason. Detail routes (album/artist/playlist/...)
              are ephemeral: mounted on push, unmounted on back. */}
          <main
            ref={mainRef}
            className="flex-1 min-h-0 overflow-y-auto"
            style={lyricsOpen && signedIn ? { display: "none" } : undefined}
          >
            {!signedIn ? (
              <SignInPrompt onSignIn={handleSignIn} busy={busy} />
            ) : (
              <>
                <div
                  style={{
                    display: nav.current.kind === "library" ? "block" : "none",
                  }}
                >
                  <LibraryPage
                    scrollRoot={mainRef}
                    currentTrackUri={playback?.item?.uri}
                    isCurrentTrackPlaying={playback?.is_playing ?? false}
                    pendingPlayUri={pendingPlayUri}
                    onPlay={handlePlayFromLibrary}
                    onTogglePlayback={handleTogglePlayback}
                    onAddToQueue={handleAddToQueue}
                  />
                </div>
                <div
                  style={{
                    display: nav.current.kind === "search" ? "block" : "none",
                  }}
                >
                  <SearchPage
                    currentTrackUri={playback?.item?.uri}
                    isCurrentTrackPlaying={playback?.is_playing ?? false}
                    pendingPlayUri={pendingPlayUri}
                    onPlayTrack={handlePlayTrack}
                    onPlayContext={handlePlayContext}
                    onTogglePlayback={handleTogglePlayback}
                    onAddToQueue={handleAddToQueue}
                  />
                </div>
                {/* Detail routes mount fresh on push, unmount on back. */}
                {nav.current.kind === "album" && (
                  <AlbumPage
                    key={nav.current.id}
                    id={nav.current.id}
                    currentTrackUri={playback?.item?.uri}
                    isCurrentTrackPlaying={playback?.is_playing ?? false}
                    pendingPlayUri={pendingPlayUri}
                    onPlayInContext={handlePlayInContext}
                    onTogglePlayback={handleTogglePlayback}
                    onAddToQueue={handleAddToQueue}
                  />
                )}
                {nav.current.kind === "artist" && (
                  <ArtistPage
                    key={nav.current.id}
                    id={nav.current.id}
                    currentTrackUri={playback?.item?.uri}
                    isCurrentTrackPlaying={playback?.is_playing ?? false}
                    pendingPlayUri={pendingPlayUri}
                    onPlayTrackList={handlePlayTrackList}
                    onPlayInContext={handlePlayInContext}
                    onTogglePlayback={handleTogglePlayback}
                    onAddToQueue={handleAddToQueue}
                  />
                )}
                {(nav.current.kind === "playlist" ||
                  nav.current.kind === "show" ||
                  nav.current.kind === "episode") && (
                  <DetailPlaceholder
                    kind={nav.current.kind}
                    id={nav.current.id}
                  />
                )}
              </>
            )}
          </main>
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
        hint="Aria connects to your Spotify account and acts as your active playback device. Premium required."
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
