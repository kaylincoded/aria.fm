import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Radio } from "lucide-react";
import * as backend from "./lib/backend";
import { NowPlayingBar } from "./components/NowPlayingBar";
import { QueuePanel } from "./components/QueuePanel";
import { Sidebar } from "./components/Sidebar";
import { LibraryPage } from "./pages/LibraryPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, RepeatState } from "./types/spotify";
import type { ConnectState, Page } from "./types/ui";

export default function App() {
  const [version, setVersion] = useState<string>("…");
  const [signedIn, setSignedIn] = useState(false);
  const [connectState, setConnectState] = useState<ConnectState>("idle");
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [queueOpen, setQueueOpen] = useState(false);
  const [currentPage, setCurrentPage] = useState<Page>("library");

  useEffect(() => {
    backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
    backend.IsSignedIn().then(setSignedIn).catch(() => {});

    const handlers: Array<() => void> = [
      Events.On("playback:state", (ev) => {
        setPlayback(ev.data as PlaybackState | null);
      }),
      Events.On("connect:advertising", () => setConnectState("advertising")),
      Events.On("connect:credentials", () => setConnectState("paired")),
      Events.On("connect:connected", () => setConnectState("connected")),
      Events.On("connect:playing", () => setConnectState("playing")),
      Events.On("connect:ended", () => setConnectState("ended")),
      Events.On("connect:error", (ev) => {
        setConnectState("error");
        setError(String(ev.data ?? "connect error"));
      }),
    ];
    return () => handlers.forEach((off) => off());
  }, []);

  // run() gates the UI with `busy` for slow flows (sign-in, sign-out,
  // StartConnect). runQuiet() reports errors without disabling buttons —
  // used for transport actions where a brief Web API roundtrip would
  // otherwise flash every control on each click.
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const runQuiet = async (fn: () => Promise<void>) => {
    setError(null);
    try {
      await fn();
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      // Spotify returns 403 "Restriction violated" when transport commands
      // race with state (e.g., Pause while already paused, or rapid
      // toggle clicks). The next emitLoop tick reconciles the UI —
      // suppress the toast.
      if (msg.includes("403") && msg.includes("Restriction violated")) return;
      setError(msg);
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
      setConnectState("idle");
      setPlayback(null);
    });

  const handleStartConnect = () =>
    run(() => backend.StartConnect("Aria"));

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

  return (
    <div className="h-screen bg-neutral-950 text-neutral-100 font-sans flex flex-col overflow-hidden">
      <div className="flex-1 flex min-h-0">
        <Sidebar
          version={version}
          currentPage={currentPage}
          onNavigate={setCurrentPage}
          onToggleQueue={() => setQueueOpen((v) => !v)}
          queueOpen={queueOpen}
          signedIn={signedIn}
          connectState={connectState}
          busy={busy}
          onSignIn={handleSignIn}
          onSignOut={handleSignOut}
          onStartConnect={handleStartConnect}
        />

        <main className="flex-1 min-w-0 overflow-y-auto">
          {error && (
            <div className="m-4 px-3 py-2 text-xs text-red-300 bg-red-950/40 border border-red-900 rounded">
              {error}
            </div>
          )}

          {!signedIn ? (
            <SignInPrompt />
          ) : connectState === "idle" && !playback ? (
            <ConnectPrompt />
          ) : !playback ? (
            <ConnectInstructions />
          ) : currentPage === "library" ? (
            <LibraryPage />
          ) : (
            <SearchPage />
          )}
        </main>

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
    </div>
  );
}

function SignInPrompt() {
  return (
    <div className="h-full flex flex-col items-center justify-center text-neutral-500 gap-2 p-8">
      <p className="text-sm">Sign in to Spotify to continue.</p>
      <p className="text-xs text-neutral-700">Use the button in the sidebar.</p>
    </div>
  );
}

function ConnectPrompt() {
  return (
    <div className="h-full flex flex-col items-center justify-center text-neutral-500 gap-3 p-8">
      <Radio size={28} className="text-neutral-700" />
      <p className="text-sm">Start the Connect device to begin playback.</p>
      <p className="text-xs text-neutral-700">Use the button in the sidebar.</p>
    </div>
  );
}

function ConnectInstructions() {
  return (
    <div className="h-full flex flex-col items-center justify-center text-neutral-500 gap-2 p-8 text-center">
      <p className="text-sm max-w-xs">
        Open Spotify, tap the Connect device picker, pick{" "}
        <span className="text-neutral-300">Aria</span>, then play any track.
      </p>
    </div>
  );
}
