import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { LogIn, Music } from "lucide-react";
import * as backend from "./lib/backend";
import { ConnectionBanner } from "./components/ConnectionBanner";
import { NowPlayingBar } from "./components/NowPlayingBar";
import { PreferencesModal } from "./components/PreferencesModal";
import { QueuePanel } from "./components/QueuePanel";
import { Sidebar } from "./components/Sidebar";
import { EmptyState } from "./components/EmptyState";
import { useToast } from "./components/Toast";
import { LibraryPage } from "./pages/LibraryPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, RepeatState } from "./types/spotify";
import type { CacheStats, Page, SessionStatePayload } from "./types/ui";

export default function App() {
  const [version, setVersion] = useState<string>("…");
  const [signedIn, setSignedIn] = useState(false);
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
  const [preferencesOpen, setPreferencesOpen] = useState(false);
  const [currentPage, setCurrentPage] = useState<Page>("library");
  const [cacheStats, setCacheStats] = useState<CacheStats | null>(null);
  const mainRef = useRef<HTMLElement | null>(null);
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
        // be propagating. Preserve local is_playing and accept everything
        // else (track, progress, device).
        const recentFFI =
          Date.now() - lastPlayerEventRef.current < PLAYER_EVENT_AUTH_WINDOW_MS;
        setPlayback((prev) =>
          recentFFI && prev ? { ...ps, is_playing: prev.is_playing } : ps,
        );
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
        // Surface auth/startup errors once. Backoff retries themselves are
        // expressed via the banner, not toasts (would spam during outage).
        const cur = sessionRef.current?.state;
        if (cur === "reconnecting" || cur === "disconnected") return;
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

  const handlePlayTrack = (uri: string) =>
    runQuiet(() => backend.Play({ uris: [uri] }));
  const handlePlayContext = (uri: string) =>
    runQuiet(() => backend.Play({ context_uri: uri }));
  const handleAddToQueue = (uri: string) =>
    runQuiet(() => backend.AddToQueue(uri));

  // Keyboard shortcuts. Reads latest playback via ref so the listener
  // doesn't need to re-bind on every progress tick. Skips when focus is
  // in an editable element so search input typing isn't hijacked.
  const playbackRef = useRef(playback);
  playbackRef.current = playback;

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
      if (e.metaKey || e.ctrlKey || e.altKey) return;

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
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);

  return (
    <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
      <div className="flex-1 flex min-h-0">
        <Sidebar
          version={version}
          currentPage={currentPage}
          onNavigate={setCurrentPage}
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
          <main ref={mainRef} className="flex-1 min-h-0 overflow-y-auto">
            {!signedIn ? (
              <SignInPrompt onSignIn={handleSignIn} busy={busy} />
            ) : currentPage === "library" ? (
              <LibraryPage
                scrollRoot={mainRef}
                currentTrackUri={playback?.item?.uri}
                onPlay={handlePlayTrack}
                onAddToQueue={handleAddToQueue}
              />
            ) : (
              <SearchPage
                currentTrackUri={playback?.item?.uri}
                onPlayTrack={handlePlayTrack}
                onPlayContext={handlePlayContext}
                onAddToQueue={handleAddToQueue}
              />
            )}
          </main>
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
