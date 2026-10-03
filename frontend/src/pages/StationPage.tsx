import { useCallback, useEffect, useRef, useState } from "react";
import { Play, Radio } from "lucide-react";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import { scrollRowToCenter } from "../lib/scroll";
import type { StationView, Track } from "../types/spotify";
import { FadeImg } from "../components/FadeImg";
import { useTrackArt } from "../lib/imageCache";
import { sdkTrack } from "../lib/legacy";

interface Props {
  seed: string;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

// StationPage is the "Go to radio" browse view: a point-in-time snapshot of
// a radio station. The header Play button starts the endless station
// (StartRadio); clicking a row plays the snapshot as a one-off track list
// from that point (which supersedes the station — same as any explicit
// play). The station is dynamic, so this list is a preview, not a playlist.
export function StationPage({
  seed,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const toast = useToast();
  const [station, setStation] = useState<StationView | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Through the same-origin proxy, like every other image sink in the app.
  // This one loaded station.image_url raw, which made it the single
  // cross-origin <img> in the product — and under an enforcing
  // Content-Security-Policy the only surface that violated img-src on a
  // healthy system (aria.fm-9mnj, measured in artifacts/csp-sweep-live-*.txt).
  const cover = useTrackArt(station?.image_url);

  // reloadKey lets the retry button re-run the fetch for the same seed.
  const [reloadKey, setReloadKey] = useState(0);
  const retry = useCallback(() => setReloadKey((k) => k + 1), []);

  // Scroll the currently-playing row into view once the list loads. The
  // backend serves a cached snapshot, so the current track sits wherever it
  // naturally fell in the list (or is absent once playback passes row 100) —
  // the highlight has to find it, not the other way around.
  const currentRowRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    if (station && currentTrackUri) {
      if (currentRowRef.current) scrollRowToCenter(currentRowRef.current);
    }
  }, [station, currentTrackUri]);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError(null);
    backend
      .GetStation(seed)
      .then((s) => {
        if (alive) setStation(s);
      })
      .catch((e) => {
        if (alive) setError(formatError(e, "Could not load radio"));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [seed, reloadKey]);

  // Play the station in the exact order shown (not a fresh StartRadio
  // resolve, which would play a differently-ordered batch than the list).
  const startRadio = async () => {
    const uris = (station?.tracks ?? []).map((t) => t.uri);
    try {
      await backend.PlayStation(seed, uris);
      toast.push("Starting radio…", "info", "spinner");
    } catch (e) {
      toast.push(formatError(e, "Could not start radio"));
    }
  };

  // Play from the clicked track WITHIN the station — keeps the radio context
  // (and its endless continuation) rather than playing the track standalone,
  // which is what generic Play would do (it clears the active station).
  const playFrom = (uri: string) => {
    const all = (station?.tracks ?? []).map((t) => t.uri);
    const i = all.indexOf(uri);
    const ordered = i >= 0 ? all.slice(i) : all;
    void backend
      .PlayStation(seed, ordered)
      .catch((e) => toast.push(formatError(e, "Could not play track")));
  };

  if (error) {
    return (
      <div className="flex flex-col items-center justify-center gap-4 py-24 px-6 text-center">
        <div className="w-16 h-16 rounded-full bg-secondary flex items-center justify-center">
          <Radio size={28} strokeWidth={1.25} className="text-muted-foreground/50" />
        </div>
        <div className="space-y-1">
          <p className="text-sm font-medium text-foreground">Couldn't load this radio</p>
          <p className="text-xs text-muted-foreground/70">{error}</p>
        </div>
        <button
          onClick={retry}
          className="px-4 py-2 text-sm bg-secondary hover:bg-secondary/80 text-foreground rounded-full transition"
        >
          Try again
        </button>
      </div>
    );
  }

  const tracks: Track[] = station?.tracks ?? [];

  return (
    <div className="px-6 py-6">
      <header className="flex gap-6 mb-8">
        <div className="w-48 h-48 rounded overflow-hidden flex-shrink-0 shadow-2xl bg-secondary flex items-center justify-center">
          {cover ? (
            <FadeImg
              src={cover}
              className="w-full h-full object-cover"
            />
          ) : (
            <Radio size={48} strokeWidth={1.25} className="text-muted-foreground/40" />
          )}
        </div>
        <div className="flex flex-col justify-end gap-2 min-w-0 flex-1">
          {/* Hero text: shadow + foreground-alpha, same rule as the album
              and playlist headers (aria.fm-jwpx). */}
          <p className="hero-text-shadow text-[10px] uppercase tracking-widest text-foreground/55">
            radio
          </p>
          <h1 className="hero-text-shadow text-4xl font-light leading-tight truncate">
            {station?.name ?? (loading ? "Loading…" : "Radio")}
          </h1>
          <p className="hero-text-shadow text-sm text-foreground/75">
            An endless mix of similar tracks.
          </p>
          <div className="mt-3 flex items-center gap-2">
            <button
              onClick={startRadio}
              disabled={loading}
              className="flex items-center gap-2 px-4 py-2 text-sm bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition disabled:opacity-50"
            >
              <Play size={14} fill="currentColor" />
              Play
            </button>
          </div>
        </div>
      </header>

      <div className="flex flex-col gap-0.5">
        {tracks.length === 0 && loading && <SkeletonRows count={10} />}
        {tracks.map((t, i) => {
          const isCur = currentTrackUri === t.uri;
          return (
            <div key={`${t.uri}-${i}`} ref={isCur ? currentRowRef : undefined}>
              <TrackRow
                wrapTitle
                track={sdkTrack(t)}
                isCurrent={isCur}
                isPlaying={isCur && !!isCurrentTrackPlaying}
                isPending={pendingPlayUri === t.uri}
                onPlay={playFrom}
                onTogglePlayback={onTogglePlayback}
                onAddToQueue={onAddToQueue}
                lazyOffscreen
              />
            </div>
          );
        })}
        {!loading && tracks.length === 0 && (
          <p className="text-sm text-muted-foreground/80 py-3">
            No tracks for this station.
          </p>
        )}
      </div>
    </div>
  );
}
