import { useEffect, useRef, useState } from "react";
import {
  ListMusic,
  Pause as PauseIcon,
  Play,
  Repeat,
  Repeat1,
  Shuffle,
  SkipBack,
  SkipForward,
  Volume2,
} from "lucide-react";
import { useTrackArt } from "../lib/imageCache";
import type { PlaybackState, RepeatState } from "../types/spotify";

interface Props {
  playback: PlaybackState | null;
  onTogglePlayback: () => void;
  onPrev: () => void;
  onNext: () => void;
  onSeek: (positionMs: number) => void;
  onVolume: (percent: number) => void;
  onSetShuffle: (on: boolean) => void;
  onSetRepeat: (state: RepeatState) => void;
  onToggleQueue: () => void;
}

const TICK_MS = 250;
const VOLUME_DEBOUNCE_MS = 150;
const SEEK_WHEEL_MS = 5000;
const SEEK_WHEEL_COMMIT_MS = 250;
const VOLUME_WHEEL_STEP = 5;

export function NowPlayingBar({
  playback,
  onTogglePlayback,
  onPrev,
  onNext,
  onSeek,
  onVolume,
  onSetShuffle,
  onSetRepeat,
  onToggleQueue,
}: Props) {
  const track = playback?.item ?? null;
  const coverURL = track?.album.images?.[track.album.images.length - 1]?.url;
  const cover = useTrackArt(coverURL);

  const [localProgress, setLocalProgress] = useState(0);
  const [scrubbing, setScrubbing] = useState(false);
  const scrubbingRef = useRef(false);
  scrubbingRef.current = scrubbing;

  // Sync local progress from server on every playback:state event, but
  // never while the user is actively dragging the scrub thumb.
  useEffect(() => {
    if (scrubbingRef.current) return;
    setLocalProgress(playback?.progress_ms ?? 0);
  }, [playback?.progress_ms, playback?.item?.uri]);

  // Advance local progress between emitLoop ticks (every 2s) so the scrub
  // bar moves smoothly instead of jumping.
  useEffect(() => {
    if (!playback?.is_playing || scrubbing) return;
    const duration = playback.item?.duration_ms ?? Infinity;
    const id = window.setInterval(() => {
      setLocalProgress((p) => Math.min(p + TICK_MS, duration));
    }, TICK_MS);
    return () => window.clearInterval(id);
  }, [playback?.is_playing, scrubbing, playback?.item?.duration_ms]);

  const [localVolume, setLocalVolume] = useState(playback?.device.volume_percent ?? 50);
  const volumeInteractRef = useRef(0);

  // Sync volume from server unless the user touched the slider in the last
  // second — avoids snapping back to a stale value mid-drag/scroll.
  useEffect(() => {
    if (Date.now() - volumeInteractRef.current < 1000) return;
    setLocalVolume(playback?.device.volume_percent ?? 50);
  }, [playback?.device.volume_percent]);

  const volumeTimer = useRef<number | null>(null);
  const seekWheelTimer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (volumeTimer.current !== null) window.clearTimeout(volumeTimer.current);
      if (seekWheelTimer.current !== null) window.clearTimeout(seekWheelTimer.current);
    },
    [],
  );

  if (!playback || !track) return null;

  const duration = track.duration_ms;
  const shuffleOn = playback.shuffle_state;
  const repeat = (playback.repeat_state as RepeatState) ?? "off";

  const handleVolume = (percent: number) => {
    volumeInteractRef.current = Date.now();
    setLocalVolume(percent);
    if (volumeTimer.current !== null) window.clearTimeout(volumeTimer.current);
    volumeTimer.current = window.setTimeout(() => onVolume(percent), VOLUME_DEBOUNCE_MS);
  };

  const wheelSeek = (e: React.WheelEvent<HTMLInputElement>) => {
    const delta = e.deltaY < 0 ? SEEK_WHEEL_MS : -SEEK_WHEEL_MS;
    setLocalProgress((p) => {
      const next = Math.max(0, Math.min(duration, p + delta));
      if (seekWheelTimer.current !== null) window.clearTimeout(seekWheelTimer.current);
      seekWheelTimer.current = window.setTimeout(() => onSeek(next), SEEK_WHEEL_COMMIT_MS);
      return next;
    });
  };

  const wheelVolume = (e: React.WheelEvent<HTMLInputElement>) => {
    const delta = e.deltaY < 0 ? VOLUME_WHEEL_STEP : -VOLUME_WHEEL_STEP;
    handleVolume(Math.max(0, Math.min(100, localVolume + delta)));
  };

  const commitSeek = (ms: number) => {
    setScrubbing(false);
    setLocalProgress(ms);
    onSeek(ms);
  };

  const cycleRepeat = () => {
    const next: RepeatState = repeat === "off" ? "context" : repeat === "context" ? "track" : "off";
    onSetRepeat(next);
  };

  const accent = (on: boolean) =>
    on ? "text-emerald-400 hover:text-emerald-300" : "text-neutral-400 hover:text-neutral-100";

  return (
    <footer className="h-24 flex-shrink-0 bg-neutral-900 border-t border-neutral-800 flex items-center px-4 gap-4">
      <div className="flex items-center gap-3 min-w-0 w-72">
        {cover ? (
          <img
            src={cover}
            alt={track.album.name}
            className="w-14 h-14 rounded-sm flex-shrink-0 shadow-lg"
          />
        ) : (
          <div className="w-14 h-14 rounded-sm bg-neutral-800 flex-shrink-0" />
        )}
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm text-neutral-100">{track.name}</div>
          <div className="truncate text-xs text-neutral-500">
            {track.artists.map((a) => a.name).join(", ")}
          </div>
        </div>
      </div>

      <div className="flex-1 flex flex-col items-center gap-1.5 max-w-2xl mx-auto">
        <div className="flex items-center gap-4">
          <button
            onClick={() => onSetShuffle(!shuffleOn)}
            className={`p-1 ${accent(shuffleOn)} transition`}
            aria-label={shuffleOn ? "Disable shuffle" : "Enable shuffle"}
          >
            <Shuffle size={14} />
          </button>
          <button
            onClick={onPrev}
            className="p-1 text-neutral-300 hover:text-white transition"
            aria-label="Previous"
          >
            <SkipBack size={18} />
          </button>
          <button
            onClick={onTogglePlayback}
            className="p-2 bg-white hover:bg-neutral-200 text-black rounded-full transition"
            aria-label={playback.is_playing ? "Pause" : "Resume"}
          >
            {playback.is_playing ? <PauseIcon size={16} /> : <Play size={16} />}
          </button>
          <button
            onClick={onNext}
            className="p-1 text-neutral-300 hover:text-white transition"
            aria-label="Next"
          >
            <SkipForward size={18} />
          </button>
          <button
            onClick={cycleRepeat}
            className={`p-1 ${accent(repeat !== "off")} transition`}
            aria-label={`Repeat ${repeat}`}
          >
            {repeat === "track" ? <Repeat1 size={14} /> : <Repeat size={14} />}
          </button>
        </div>

        <div className="flex items-center gap-2 w-full text-[10px] font-mono text-neutral-500">
          <span className="w-10 text-right tabular-nums">{fmtTime(localProgress)}</span>
          <input
            type="range"
            min={0}
            max={duration}
            step={1000}
            value={Math.min(localProgress, duration)}
            onPointerDown={() => setScrubbing(true)}
            onChange={(e) => setLocalProgress(Number(e.target.value))}
            onPointerUp={(e) => commitSeek(Number((e.target as HTMLInputElement).value))}
            onKeyUp={(e) => {
              if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
                commitSeek(Number((e.target as HTMLInputElement).value));
              }
            }}
            onWheel={wheelSeek}
            className="flex-1 accent-emerald-400 h-1"
            aria-label="Seek"
          />
          <span className="w-10 tabular-nums">{fmtTime(duration)}</span>
        </div>
      </div>

      <div className="flex items-center gap-2 w-56 justify-end">
        <button
          onClick={onToggleQueue}
          className="p-1.5 text-neutral-400 hover:text-neutral-100 transition"
          aria-label="Toggle queue"
        >
          <ListMusic size={14} />
        </button>
        <Volume2 size={14} className="text-neutral-400 flex-shrink-0" />
        <input
          type="range"
          min={0}
          max={100}
          value={localVolume}
          onChange={(e) => handleVolume(Number(e.target.value))}
          onWheel={wheelVolume}
          className="w-24 accent-neutral-300"
          aria-label="Volume"
        />
      </div>
    </footer>
  );
}

function fmtTime(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${s.toString().padStart(2, "0")}`;
}
