import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { LogIn, LogOut, Pause as PauseIcon, Play, Radio } from "lucide-react";
import * as backend from "./lib/backend";
import type { PlaybackState } from "./types/spotify";

type ConnectState =
  | "idle"
  | "advertising"
  | "paired"
  | "connected"
  | "playing"
  | "ended"
  | "error";

export default function App() {
  const [version, setVersion] = useState<string>("…");
  const [signedIn, setSignedIn] = useState(false);
  const [connectState, setConnectState] = useState<ConnectState>("idle");
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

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
    run(async () => {
      await backend.StartConnect("Aria");
    });

  const handleTogglePlayback = () =>
    run(async () => {
      if (playback?.is_playing) {
        await backend.Pause();
      } else {
        await backend.Resume();
      }
    });

  const track = playback?.item;
  const cover = track?.album.images[0]?.url;

  return (
    <main className="min-h-screen bg-neutral-950 text-neutral-100 font-sans flex flex-col items-center justify-center p-8 gap-6">
      <header className="flex flex-col items-center gap-1">
        <h1 className="text-4xl font-light tracking-tight">aria.fm</h1>
        <p className="text-[10px] uppercase tracking-widest text-neutral-600">v{version}</p>
      </header>

      <div className="flex items-center gap-3 text-xs text-neutral-500 font-mono">
        <span>auth:{signedIn ? "ok" : "—"}</span>
        <span>·</span>
        <span>connect:{connectState}</span>
      </div>

      {error && (
        <div className="px-3 py-2 text-xs text-red-300 bg-red-950/40 border border-red-900 rounded">
          {error}
        </div>
      )}

      {!signedIn ? (
        <button
          onClick={handleSignIn}
          disabled={busy}
          className="flex items-center gap-2 px-5 py-2.5 bg-emerald-600 hover:bg-emerald-500 disabled:opacity-40 rounded-md transition"
        >
          <LogIn size={16} />
          Sign in to Spotify
        </button>
      ) : (
        <div className="flex flex-col items-center gap-5">
          {connectState === "idle" && (
            <button
              onClick={handleStartConnect}
              disabled={busy}
              className="flex items-center gap-2 px-4 py-2 bg-blue-600 hover:bg-blue-500 disabled:opacity-40 rounded-md transition"
            >
              <Radio size={16} />
              Start Connect device
            </button>
          )}

          {track ? (
            <div className="flex flex-col items-center gap-4">
              {cover && (
                <img
                  src={cover}
                  alt={track.album.name}
                  className="w-48 h-48 rounded-md shadow-2xl"
                />
              )}
              <div className="text-center">
                <div className="text-lg font-medium">{track.name}</div>
                <div className="text-sm text-neutral-400">
                  {track.artists.map((a) => a.name).join(", ")}
                </div>
              </div>
              <button
                onClick={handleTogglePlayback}
                disabled={busy}
                className="p-3 bg-white hover:bg-neutral-200 text-black disabled:opacity-40 rounded-full transition"
                aria-label={playback?.is_playing ? "Pause" : "Resume"}
              >
                {playback?.is_playing ? <PauseIcon size={20} /> : <Play size={20} />}
              </button>
            </div>
          ) : connectState !== "idle" ? (
            <p className="text-sm text-neutral-500 max-w-xs text-center">
              Open Spotify, tap the Connect device picker, pick <span className="text-neutral-300">Aria</span>, then play any track.
            </p>
          ) : null}

          <button
            onClick={handleSignOut}
            disabled={busy}
            className="mt-4 flex items-center gap-1.5 px-3 py-1 text-xs text-neutral-500 hover:text-neutral-200 transition"
          >
            <LogOut size={12} />
            sign out
          </button>
        </div>
      )}
    </main>
  );
}
