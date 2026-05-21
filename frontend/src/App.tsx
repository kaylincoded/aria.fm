import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Radio } from "lucide-react";
import * as backend from "./lib/backend";
import { NowPlayingBar } from "./components/NowPlayingBar";
import { QueuePanel } from "./components/QueuePanel";
import { Sidebar } from "./components/Sidebar";
import { LibraryPage } from "./pages/LibraryPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState } from "./types/spotify";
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

  const handleTogglePlayback = () =>
    run(async () => {
      if (playback?.is_playing) {
        await backend.Pause();
      } else {
        await backend.Resume();
      }
    });

  const handlePrev = () => run(() => backend.Previous());
  const handleNext = () => run(() => backend.Next());
  const handleVolume = (percent: number) =>
    run(() => backend.SetVolume(percent));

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
        busy={busy}
        onTogglePlayback={handleTogglePlayback}
        onPrev={handlePrev}
        onNext={handleNext}
        onVolume={handleVolume}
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
