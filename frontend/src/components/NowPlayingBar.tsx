import { useEffect, useRef, useState } from "react";
import { Events } from "../lib/events";
import * as backend from "../lib/backend";
import {
  ListMusic,
  Mic2,
  MoreHorizontal,
  Pause as PauseIcon,
  Play,
  Repeat,
  Repeat1,
  Shuffle,
  SkipBack,
  SkipForward,
  Volume2,
} from "lucide-react";
import { fmtTime } from "../lib/format";
import { CONTROL_SPRING } from "../lib/motion";
import { useContextMenu } from "../lib/contextMenu";
import { warmAlbum, warmArtist } from "../lib/entityCache";
import { hintAlbum, hintArtist } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildTrackMenu } from "../lib/menus/track";
import { useNav } from "../lib/nav";
import { seedURI as radioSeedURI, useRadioActive } from "../lib/radioState";
import { KeyCaps } from "./KeyCaps";
import { LikeButton } from "./LikeButton";
import { useToast } from "./Toast";
import type { Album, PlaybackState, RepeatState } from "../types/spotify";

// What the transport is allowed to do (aria.fm-ry1t):
//   live     — a backend process holds this playback; everything works
//   down     — the backend process is unreachable. Nothing can be sent
//              anywhere, so every control is parked. The bar stays, frozen
//              as paused, because the snapshot is still what was playing.
//   carried  — a backend is back but `playback` is a snapshot carried over
//              from the process that died: no player holds it. Play restarts
//              it (App builds the request); seek / skip / shuffle / repeat
//              would act on a player that has nothing loaded, so they stay
//              parked until real state arrives.
export type TransportMode = "live" | "down" | "carried";

interface Props {
  playback: PlaybackState | null;
  transport: TransportMode;
  onTogglePlayback: () => void;
  onPrev: () => void;
  onNext: () => void;
  onSeek: (positionMs: number) => void;
  onVolume: (percent: number) => void;
  onSetShuffle: (on: boolean) => void;
  onSetRepeat: (state: RepeatState) => void;
  onToggleQueue: () => void;
  onToggleLyrics: () => void;
  lyricsOpen: boolean;
}

// Custom sliders (see .slider in globals.css) lose the native filled
// track, so the fill percentage is fed back via a CSS variable.
function sliderFill(value: number, max: number): React.CSSProperties {
  const pct = max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0;
  return { "--fill": `${pct}%` } as React.CSSProperties;
}

const TICK_MS = 250;
const SEEK_WHEEL_MS = 5000;
const SEEK_WHEEL_COMMIT_MS = 250;
const VOLUME_WHEEL_STEP = 5;

export function NowPlayingBar({
  playback,
  transport,
  onTogglePlayback,
  onPrev,
  onNext,
  onSeek,
  onVolume,
  onSetShuffle,
  onSetRepeat,
  onToggleQueue,
  onToggleLyrics,
  lyricsOpen,
}: Props) {
  const nav = useNav();
  const ctxMenu = useContextMenu();
  const radioActive = useRadioActive();
  const toast = useToast();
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

  // Volume is sourced from the local persisted setting — NOT
  // playback.device.volume_percent, which is the Spotify-cloud-side
  // volume that Aria pins to 100% per session (see app.pinSpotifyVolume
  // + aria-fm-volume-model memory). Reading the Web API value here would
  // make the slider snap to 100 every poll.
  //
  // Fetch once on mount, then listen for "volume:local" events so
  // MPRIS/media-key/programmatic changes propagate. Self-echo from the
  // slider's own onVolume is debounced via volumeInteractRef.
  const [localVolume, setLocalVolume] = useState(100);
  // Overflow sheet for the compact (below-md) bar. Everything the narrow
  // layout can't fit inline lives here rather than being dropped: shuffle,
  // repeat, lyrics, queue and the volume slider. Hiding a control because
  // the window is narrow just takes the feature away.
  const [moreOpen, setMoreOpen] = useState(false);
  // Escape closes the sheet — and only the sheet. Without stopPropagation the
  // app's global Escape binding would pop the nav stack instead, so
  // dismissing a popover would navigate you backwards.
  useEffect(() => {
    if (!moreOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      setMoreOpen(false);
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, [moreOpen]);
  const volumeInteractRef = useRef(0);

  useEffect(() => {
    backend.GetLocalVolume().then(setLocalVolume).catch(() => {});
    const off = Events.On("volume:local", (ev) => {
      if (Date.now() - volumeInteractRef.current < 1000) return;
      const v = typeof ev.data === "number" ? ev.data : Number(ev.data);
      if (!Number.isFinite(v)) return;
      setLocalVolume(v);
    });
    return () => off();
  }, []);

  const seekWheelTimer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (seekWheelTimer.current !== null) window.clearTimeout(seekWheelTimer.current);
    },
    [],
  );

  if (!playback || !track) return null;

  const duration = track.duration_ms;
  const shuffleOn = playback.shuffle_state;
  const repeat = (playback.repeat_state as RepeatState) ?? "off";

  // See TransportMode. `parked` is every control that needs a player with
  // this track loaded; `down` additionally parks play and volume, which a
  // reachable backend can serve even with nothing loaded.
  const down = transport === "down";
  const parked = transport !== "live";
  // A parked control must not look live: no hover spring, dimmed, and the
  // cursor says so. Chromium's :disabled suppresses :hover/:active, but
  // the spring is a Tailwind hover: variant on the class itself, so it is
  // overridden explicitly.
  const PARKED =
    "disabled:opacity-40 disabled:cursor-not-allowed disabled:hover:scale-100 disabled:active:scale-100";
  const downTitle = down
    ? "Waiting for the aria.fm background service"
    : undefined;

  // Fire onVolume immediately on every slider change. The backend path is
  // local FFI (oto.Player.SetVolume + Spirc.set_volume) — microseconds of
  // work — so debouncing only adds visible lag with no benefit. Even the
  // Web API fallback only fires when no librespot session is live, a rare
  // path where rapid drags aren't expected.
  const handleVolume = (percent: number) => {
    volumeInteractRef.current = Date.now();
    setLocalVolume(percent);
    onVolume(percent);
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
    on ? "text-primary hover:text-primary/90" : "text-muted-foreground hover:text-foreground";

  // One bar height at every width (aria.fm-b0a4). h-24 existed to house the
  // labelled seek row and was pure padding once that row went; h-16 then left
  // the 56px artwork with 4px of air top and bottom, which read as a crop.
  // h-20 gives it 12px on each side.
  return (
    <footer className="relative h-20 flex-shrink-0 bg-card border-t border-transparent flex items-center px-3 md:px-4 gap-3 md:gap-4">
      {/* The seek bar, at every width (aria.fm-b0a4). It started as the
          compact layout's concession and turned out to be the better control
          full stop: the whole bar width is the scrub target instead of a
          slider pinched between two time labels, and it costs no height, so
          the transport doesn't need a third stacked row. Desktop keeps the
          numbers as a caption under the buttons. */}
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
        onWheel={parked ? undefined : wheelSeek}
        disabled={parked}
        className="slider slider-edge absolute inset-x-0 top-0 z-10"
        style={sliderFill(localProgress, duration)}
        aria-label="Seek"
      />
      <div className="flex items-center gap-3 min-w-0 flex-1 md:w-56 lg:w-72 md:flex-none">
        {cover ? (
          <button
            onClick={() => {
              hintAlbum(track.album as Album);
              nav.navigate({ kind: "album", id: track.album.id });
            }}
            onContextMenu={(e) =>
              ctxMenu.open(e, () =>
                buildAlbumMenu(track.album as Album, {
                  navArtist: (id) => nav.navigate({ kind: "artist", id }),
                  navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                  toast: (msg, kind, icon) => toast.push(msg, kind, icon),
                }),
              )
            }
            onMouseEnter={() => warmAlbum(track.album.id)}
            className="flex-shrink-0 rounded-sm overflow-hidden focus:outline-none focus:ring-2 focus:ring-primary/50"
            aria-label={`Go to album ${track.album.name}`}
            title={track.album.name}
          >
            <img
              src={cover}
              alt={track.album.name}
              className="w-14 h-14 shadow-lg"
            />
          </button>
        ) : (
          <div className="w-14 h-14 rounded-sm bg-secondary flex-shrink-0" />
        )}
        <div className="min-w-0 flex-1">
          {radioActive && (
            <button
              onClick={() => {
                const s = radioSeedURI();
                if (s) nav.navigate({ kind: "station", seed: s });
              }}
              className="text-[10px] font-semibold uppercase tracking-wide text-primary/90 leading-none mb-0.5 hover:underline"
              title="Go to radio"
            >
              Radio
            </button>
          )}
          <button
            onClick={() => {
              hintAlbum(track.album as Album);
              nav.navigate({ kind: "album", id: track.album.id });
            }}
            onContextMenu={(e) =>
              ctxMenu.open(e, () =>
                buildTrackMenu(track, {
                  navArtist: (id) => {
                    const hit = track.artists.find((x) => x.id === id);
                    if (hit) hintArtist(hit);
                    nav.navigate({ kind: "artist", id });
                  },
                  navAlbum: (id) => {
                    hintAlbum(track.album as Album);
                    nav.navigate({ kind: "album", id });
                  },
                  navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                  toast: (msg, kind, icon) => toast.push(msg, kind, icon),
                }),
              )
            }
            onMouseEnter={() => warmAlbum(track.album.id)}
            className="block max-w-full truncate text-left text-sm text-foreground hover:underline"
            title={`Go to album ${track.album.name}`}
          >
            {track.name}
          </button>
          <div className="truncate text-xs text-muted-foreground/80">
            {track.artists.map((a, i) => (
              <span key={a.id}>
                {i > 0 && ", "}
                <button
                  onClick={() => {
                    hintArtist(a);
                    nav.navigate({ kind: "artist", id: a.id });
                  }}
                  onContextMenu={(e) =>
                    ctxMenu.open(e, () =>
                      buildArtistMenu(a, {
                        navRadio: (seed) =>
                          nav.navigate({ kind: "station", seed }),
                        toast: (msg, kind, icon) => toast.push(msg, kind, icon),
                      }),
                    )
                  }
                  onMouseEnter={() => warmArtist(a.id)}
                  className="hover:text-foreground hover:underline transition"
                >
                  {a.name}
                </button>
              </span>
            ))}
          </div>
        </div>
        <span className="flex flex-shrink-0 items-center gap-1.5">
          <span className="hidden md:contents">
            <KeyCaps keys={["mod", "S"]} />
          </span>
          <LikeButton trackId={track.id} size={16} className="p-1" />
        </span>
      </div>

      <div className="flex flex-none flex-col items-center md:flex-1 md:max-w-2xl md:mx-auto">
        <div className="relative flex items-center gap-2 md:gap-4">
          {/* Transport controls: solid (filled) icons, and a springy
              scale-on-hover — ~200ms with a slight overshoot curve so it
              lands soft instead of snapping. Press gives a small dip.
              Transform-only (composited); disabled under reduced motion. */}
          <button
            onClick={() => onSetShuffle(!shuffleOn)}
            disabled={parked}
            className={`hidden md:block p-1 ${accent(shuffleOn)} ${CONTROL_SPRING} ${PARKED}`}
            aria-label={shuffleOn ? "Disable shuffle" : "Enable shuffle"}
          >
            <Shuffle size={14} />
          </button>
          <button
            onClick={onPrev}
            disabled={parked}
            className={`p-1 text-foreground/80 hover:text-foreground ${CONTROL_SPRING} ${PARKED}`}
            aria-label="Previous"
          >
            <SkipBack size={18} fill="currentColor" />
          </button>
          <button
            onClick={onTogglePlayback}
            disabled={down}
            title={downTitle}
            className={`p-2 bg-primary hover:bg-primary/90 text-primary-foreground rounded-full ${CONTROL_SPRING} ${PARKED}`}
            aria-label={playback.is_playing ? "Pause" : "Resume"}
          >
            {playback.is_playing ? (
              <PauseIcon size={16} fill="currentColor" />
            ) : (
              <Play size={16} fill="currentColor" />
            )}
          </button>
          <button
            onClick={onNext}
            disabled={parked}
            className={`p-1 text-foreground/80 hover:text-foreground ${CONTROL_SPRING} ${PARKED}`}
            aria-label="Next"
          >
            <SkipForward size={18} fill="currentColor" />
          </button>
          <button
            onClick={cycleRepeat}
            disabled={parked}
            className={`hidden md:block p-1 ${accent(repeat !== "off")} ${CONTROL_SPRING} ${PARKED}`}
            aria-label={`Repeat ${repeat}`}
          >
            {repeat === "track" ? <Repeat1 size={14} /> : <Repeat size={14} />}
          </button>
          {/* Compact layout only: opens the sheet holding every control the
              narrow bar can't seat inline (aria.fm-b0a4). */}
          <button
            onClick={() => setMoreOpen((v) => !v)}
            className={`md:hidden p-1 ${accent(moreOpen)} ${CONTROL_SPRING}`}
            aria-label="More controls"
            aria-expanded={moreOpen}
          >
            <MoreHorizontal size={18} />
          </button>
        </div>


      </div>

      {moreOpen && (
        <>
          {/* Transparent catcher: one tap anywhere else dismisses. */}
          <div
            className="fixed inset-0 z-40 md:hidden"
            onClick={() => setMoreOpen(false)}
          />
          <div className="absolute bottom-full right-2 z-50 mb-2 w-60 rounded-lg border border-border bg-card p-3 shadow-2xl md:hidden">
            <div className="flex items-center justify-around">
              <button
                onClick={() => onSetShuffle(!shuffleOn)}
                disabled={parked}
                className={`p-2 ${accent(shuffleOn)} ${PARKED}`}
                aria-label={shuffleOn ? "Disable shuffle" : "Enable shuffle"}
                aria-pressed={shuffleOn}
              >
                <Shuffle size={16} />
              </button>
              <button
                onClick={cycleRepeat}
                disabled={parked}
                className={`p-2 ${accent(repeat !== "off")} ${PARKED}`}
                aria-label={`Repeat ${repeat}`}
              >
                {repeat === "track" ? (
                  <Repeat1 size={16} />
                ) : (
                  <Repeat size={16} />
                )}
              </button>
              <button
                onClick={() => {
                  onToggleLyrics();
                  setMoreOpen(false);
                }}
                className={`p-2 ${accent(lyricsOpen)}`}
                aria-label="Toggle lyrics"
                aria-pressed={lyricsOpen}
              >
                <Mic2 size={16} />
              </button>
              <button
                onClick={() => {
                  onToggleQueue();
                  setMoreOpen(false);
                }}
                className="p-2 text-muted-foreground hover:text-foreground transition"
                aria-label="Toggle queue"
              >
                <ListMusic size={16} />
              </button>
            </div>
            {/* Volume stays a slider, not a pair of +/- items: it's a
                continuous control and deserves to keep being one. */}
            <div className="mt-2 flex items-center gap-2 px-1">
              <Volume2 size={14} className="text-muted-foreground flex-shrink-0" />
              <input
                type="range"
                min={0}
                max={100}
                value={localVolume}
                onChange={(e) => handleVolume(Number(e.target.value))}
                onWheel={down ? undefined : wheelVolume}
                disabled={down}
                className="slider slider-quiet flex-1"
                style={sliderFill(localVolume, 100)}
                aria-label="Volume"
              />
            </div>
          </div>
        </>
      )}

      <div className="hidden md:flex items-center gap-2 w-56 lg:w-72 justify-end">
        {/* The readout belongs with the other secondary chrome, on the row
            everything else already sits on (aria.fm-b0a4). Under the
            transport it was an orphan baseline, and the seek bar it annotates
            now spans the whole footer, so it has no near end to sit beside. */}
        <span className="hidden lg:block flex-shrink-0 whitespace-nowrap mr-1 font-mono text-[10px] tabular-nums text-muted-foreground/80">
          {fmtTime(localProgress)} / {fmtTime(duration)}
        </span>
        <button
          onClick={onToggleLyrics}
          className={`p-1.5 transition ${
            lyricsOpen
              ? "text-primary"
              : "text-muted-foreground hover:text-foreground"
          }`}
          aria-label="Toggle lyrics"
          aria-pressed={lyricsOpen}
          title="Lyrics"
        >
          <Mic2 size={14} />
        </button>
        <button
          onClick={onToggleQueue}
          className="p-1.5 text-muted-foreground hover:text-foreground transition"
          aria-label="Toggle queue"
        >
          <ListMusic size={14} />
        </button>
        <Volume2 size={14} className="text-muted-foreground flex-shrink-0" />
        <input
          type="range"
          min={0}
          max={100}
          value={localVolume}
          onChange={(e) => handleVolume(Number(e.target.value))}
          onWheel={down ? undefined : wheelVolume}
          disabled={down}
          className="slider slider-quiet w-24"
          style={sliderFill(localVolume, 100)}
          aria-label="Volume"
        />
      </div>
    </footer>
  );
}

