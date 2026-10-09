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
import {
  UNVOUCHED_TIME,
  progressReading,
  progressTitle,
  type TransportMode,
} from "../lib/reachability";
import { CONTROL_SPRING } from "../lib/motion";
import { useContextMenu } from "../lib/contextMenu";
import { warmAlbum, warmArtist } from "../lib/entityCache";
import { hintAlbum, hintArtist } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { useProgressGlide } from "../lib/progressGlide";
import { formatQueueCount, useQueueCount } from "../lib/queueCount";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildTrackMenu } from "../lib/menus/track";
import { useNav } from "../lib/nav";
import { seedURI as radioSeedURI, useRadioActive } from "../lib/radioState";
import { KeyCaps } from "./KeyCaps";
import { usePrefersReducedMotion } from "./PageStack";
import { LikeButton } from "./LikeButton";
import { useToast } from "./Toast";
import type { Album, PlaybackState, RepeatState } from "../types/spotify";
import { FadeImg } from "./FadeImg";
import { sdkAlbum, sdkArtist, sdkTrack } from "../lib/legacy";
import { logRejection } from "../lib/logRejection";

// What the transport is allowed to do (aria.fm-ry1t):
//   live     — a backend process holds this playback; everything works
//   down     — the backend process is unreachable, so every control is
//              parked. The bar stays, frozen as paused.
//   carried  — a backend is back but `playback` is a snapshot carried over
//              from the process that died. Play restarts it (App builds the
//              request); everything else stays parked until real state
//              arrives.
//   stale    — the backend is alive and cannot reach Spotify (aria.fm-o8dt).
//              The track stays; the position readout is withheld, since it
//              can't be vouched for (aria.fm-a8t, aria.fm-tebo).
//
// The decision itself is transportMode() in lib/reachability.ts.
export type { TransportMode } from "../lib/reachability";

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

const SEEK_WHEEL_MS = 5000;
const SEEK_WHEEL_COMMIT_MS = 250;
const VOLUME_WHEEL_STEP = 5;

// One surface, two sizes (aria.fm-bq4w). The status strip and the full player
// are the same <footer>, so the queue button and volume slider are the same
// DOM nodes in both states and ride the height change.
//
// Arrivals stagger, departures don't: growing, the container opens first and
// content lands ~60ms apart; collapsing, everything transient leaves together,
// THEN the height goes.
const BAR_H = 80;
const STRIP_H = 40;
const GROW = "cubic-bezier(0.32, 0.72, 0, 1)";
const GROW_MS = 320;
const SHRINK_MS = 260;
const IN_MS = 220;
const OUT_MS = 140;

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
  // Same number on both bars: what's waiting to play (aria.fm-bq4w).
  const queueCount = useQueueCount();

  // The last thing that was loaded, held so the player layer can fade OUT
  // still wearing its artwork and title.
  const lastTrack = useRef<typeof track>(null);
  if (track) lastTrack.current = track;
  const shownTrack = track ?? lastTrack.current;
  const lastPlayback = useRef<PlaybackState | null>(null);
  if (playback?.item) lastPlayback.current = playback;
  const shownPlayback = playback?.item ? playback : lastPlayback.current;

  const coverURL =
    shownTrack?.album.images?.[shownTrack.album.images.length - 1]?.url;
  const cover = useTrackArt(coverURL);

  const reduced = usePrefersReducedMotion();
  const duration = shownTrack?.duration_ms ?? 0;
  const isPlaying = shownPlayback?.is_playing ?? false;

  const [scrubbing, setScrubbing] = useState(false);

  // The bar's position is a clock read against a frame, not a ticking state
  // value (aria.fm-yvdb). useProgressGlide writes the fill directly, so the
  // glide costs no renders; `localProgress` is the once-a-second value React
  // renders.
  //
  // Inputs are `playback`, not `shownPlayback`, so a bar fading out freezes
  // instead of gliding on. `playing` is false while `stale`, or the glide
  // would invent progress through an outage (aria.fm-a8t).
  const glide = useProgressGlide({
    positionMs: playback?.progress_ms ?? 0,
    trackKey: playback?.item?.uri ?? null,
    durationMs: duration,
    playing: (playback?.is_playing ?? false) && transport !== "stale",
    scrubbing,
    reduced,
  });
  const localProgress = glide.displayMs;

  // Volume comes from the local persisted setting, NOT
  // playback.device.volume_percent: the cloud-side volume is pinned to 100%
  // (app.pinSpotifyVolume), so the slider would snap to 100 every poll.
  //
  // "volume:local" events carry MPRIS/media-key changes; the slider's own
  // echo is suppressed via volumeInteractRef.
  const [localVolume, setLocalVolume] = useState(100);
  // Overflow sheet for the compact (below-md) bar: everything the narrow
  // layout can't fit inline lives here rather than being dropped.
  const [moreOpen, setMoreOpen] = useState(false);
  // Escape closes only the sheet; without stopPropagation the global binding
  // would also pop the nav stack.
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
    backend.GetLocalVolume().then(setLocalVolume).catch(logRejection("GetLocalVolume"));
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

  // No debounce: the backend path is local FFI, microseconds of work, so
  // debouncing only adds lag.
  const handleVolume = (percent: number) => {
    volumeInteractRef.current = Date.now();
    setLocalVolume(percent);
    onVolume(percent);
  };

  const wheelVolume = (e: React.WheelEvent<HTMLInputElement>) => {
    const delta = e.deltaY < 0 ? VOLUME_WHEEL_STEP : -VOLUME_WHEEL_STEP;
    handleVolume(Math.max(0, Math.min(100, localVolume + delta)));
  };

  const idle = !playback || !track;
  const shuffleOn = shownPlayback?.shuffle_state ?? false;
  const repeat = (shownPlayback?.repeat_state as RepeatState) ?? "off";

  // See TransportMode. `parked` is every control that needs a player with
  // this track loaded; `down` additionally parks play and volume, which a
  // reachable backend can serve even with nothing loaded.
  const down = transport === "down";
  const parked = transport !== "live";
  // The position, or nothing, depending on whether anything can vouch for it.
  const reading = progressReading(localProgress, transport);
  // A parked control must not look live. The spring is a Tailwind hover:
  // variant, which :disabled doesn't suppress, so it is overridden here.
  const PARKED =
    "disabled:opacity-40 disabled:cursor-not-allowed disabled:hover:scale-100 disabled:active:scale-100";
  const downTitle = down
    ? "Waiting for the aria.fm background service"
    : undefined;

  // The bar itself. On the way down the height waits for the content to
  // clear (delay OUT_MS) so the box never collapses through artwork that is
  // still on screen.
  const footerStyle: React.CSSProperties = {
    height: idle ? STRIP_H : BAR_H,
    borderTopColor: idle
      ? "color-mix(in srgb, var(--color-border) 40%, transparent)"
      : "transparent",
    transition: reduced
      ? undefined
      : idle
        ? `height ${SHRINK_MS}ms ${GROW} ${OUT_MS}ms, border-top-color ${SHRINK_MS}ms ${GROW} ${OUT_MS}ms`
        : `height ${GROW_MS}ms ${GROW}, border-top-color ${GROW_MS}ms ${GROW}`,
  };

  // A transient cell: rises and fades in on its own beat when the bar grows,
  // leaves with everything else when it collapses.
  const cell = (delayMs: number): React.CSSProperties => ({
    opacity: idle ? 0 : 1,
    transform: idle ? "translateY(6px)" : "none",
    transition: reduced
      ? undefined
      : idle
        ? `opacity ${OUT_MS}ms ease-in, transform ${OUT_MS}ms ease-in`
        : `opacity ${IN_MS}ms ease-out ${delayMs}ms, transform ${IN_MS}ms ${GROW} ${delayMs}ms`,
    pointerEvents: idle ? "none" : "auto",
  });

  // Artwork arrives first and grows into place rather than sliding.
  const artCell: React.CSSProperties = {
    ...cell(60),
    transform: idle ? "scale(0.86)" : "none",
  };

  // The idle label is the last thing in and the first thing out — it belongs
  // to the collapsed state, so it waits for the collapse to finish.
  const labelCell: React.CSSProperties = {
    opacity: idle ? 1 : 0,
    transition: reduced
      ? undefined
      : idle
        ? `opacity ${IN_MS}ms ease-out ${OUT_MS + SHRINK_MS - 140}ms`
        : `opacity ${OUT_MS}ms ease-in`,
    pointerEvents: idle ? "auto" : "none",
  };

  // Reads the clock rather than the rendered value: successive notches land
  // between renders, and accumulating onto a once-a-second number would lose
  // every notch but the last one of each second.
  const wheelSeek = (e: React.WheelEvent<HTMLInputElement>) => {
    const delta = e.deltaY < 0 ? SEEK_WHEEL_MS : -SEEK_WHEEL_MS;
    const next = Math.max(0, Math.min(duration, glide.read() + delta));
    glide.seek(next);
    if (seekWheelTimer.current !== null) window.clearTimeout(seekWheelTimer.current);
    seekWheelTimer.current = window.setTimeout(() => onSeek(next), SEEK_WHEEL_COMMIT_MS);
  };

  // A drag can end somewhere the input never hears about (pointer lost to
  // another element, a compositor pointercancel). commitSeek is the only
  // thing that clears `scrubbing`, which gates progressGlide's frame loop and
  // poll reconcile, so a lost pointerup would freeze the bar for good.
  useEffect(() => {
    if (!scrubbing) return;
    const release = () => setScrubbing(false);
    // The input's own onPointerUp runs first when the pointer did land on it,
    // so the seek is still committed; this only catches the ones that got away.
    window.addEventListener("pointerup", release);
    window.addEventListener("pointercancel", release);
    return () => {
      window.removeEventListener("pointerup", release);
      window.removeEventListener("pointercancel", release);
    };
  }, [scrubbing]);

  const commitSeek = (ms: number) => {
    setScrubbing(false);
    glide.seek(ms);
    onSeek(ms);
  };

  const cycleRepeat = () => {
    const next: RepeatState = repeat === "off" ? "context" : repeat === "context" ? "track" : "off";
    onSetRepeat(next);
  };

  const accent = (on: boolean) =>
    on ? "text-primary hover:text-primary/90" : "text-muted-foreground hover:text-foreground";

  // One bar height at every width (aria.fm-b0a4): h-20 gives the 56px artwork
  // 12px each side.
  return (
    <footer
      className="relative flex-shrink-0 bg-card border-t flex items-center px-3 md:px-4 gap-3 md:gap-4"
      style={footerStyle}
    >
      {/* The seek bar spans the whole footer edge at every width
          (aria.fm-b0a4): the full width is the scrub target and it costs no
          height. */}
      <input
        type="range"
        min={0}
        max={Math.max(duration, 1)}
        step={1000}
        value={Math.min(localProgress, duration)}
        onPointerDown={() => setScrubbing(true)}
        onChange={(e) => glide.scrub(Number(e.target.value))}
        onPointerUp={(e) => {
          const el = e.target as HTMLInputElement;
          commitSeek(Number(el.value));
          // A pointer seek must not leave the bar holding focus: Space
          // belongs to the transport.
          el.blur();
        }}
        onKeyUp={(e) => {
          if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
            commitSeek(Number((e.target as HTMLInputElement).value));
          }
        }}
        onWheel={parked || idle ? undefined : wheelSeek}
        disabled={parked || idle}
        className="slider slider-edge absolute inset-x-0 top-0 z-20"
        style={cell(160)}
        aria-label="Seek"
        aria-hidden={idle}
        tabIndex={idle ? -1 : undefined}
      />

      {/* The seek LINE, which the input no longer paints (.slider-edge in
          globals.css). The inner <i> is the fill; useProgressGlide is the only
          writer of its transform, since React re-applying the once-a-second
          value would undo the frame just painted. */}
      <div className="seek-fill absolute inset-x-0 top-0 z-10" style={cell(160)} aria-hidden>
        <i ref={glide.ref} />
      </div>

      {/* The drag thumb: the native thumb follows the input's whole-second
          value and lags the gliding line (aria.fm-v27k). The input keeps the
          grab band and the a11y tree; its own thumb is invisible. */}
      <div
        className="seek-thumb absolute inset-x-0 top-0 z-30"
        /* cell() sets pointerEvents INLINE, overriding .seek-thumb's
           stylesheet rule, so it is reset here; above the input at z-30 the
           thumb would otherwise eat the press. */
        style={{ ...cell(160), pointerEvents: "none" }}
        aria-hidden
      >
        <i ref={glide.thumbRef} />
      </div>

      {/* Left cell: the status label and the loaded track occupy the same
          box and cross-fade, so neither one pops over the other. Clipped
          because the 56px artwork outgrows the 40px strip while it leaves. */}
      <div className="relative h-full min-w-0 flex-1 md:w-56 lg:w-72 md:flex-none overflow-hidden">
        <div className="absolute inset-0 flex items-center" style={labelCell}>
          <span className="min-w-0 truncate text-xs text-muted-foreground/60">
            {down ? "Waiting for the aria.fm background service" : "Nothing playing"}
          </span>
        </div>

        {shownTrack && (
          <div className="absolute inset-0 flex items-center gap-3" inert={idle}>
            {cover ? (
              <button
                onClick={() => {
                  hintAlbum(shownTrack.album as Album);
                  nav.navigate({ kind: "album", id: shownTrack.album.id });
                }}
                onContextMenu={(e) =>
                  ctxMenu.open(e, () =>
                    buildAlbumMenu(sdkAlbum(shownTrack.album), {
                      navArtist: (id) => nav.navigate({ kind: "artist", id }),
                      navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                      toast: (msg, kind, icon) => toast.push(msg, kind, icon),
                    }),
                  )
                }
                onMouseEnter={() => warmAlbum(shownTrack.album.id)}
                className="flex-shrink-0 rounded-sm overflow-hidden focus:outline-none focus:ring-2 focus:ring-primary/50"
                aria-label={`Go to album ${shownTrack.album.name}`}
                title={shownTrack.album.name}
                style={artCell}
              >
                <FadeImg
                  src={cover}
                  className="w-14 h-14 object-cover shadow-lg"
                />
              </button>
            ) : (
              <div
                className="w-14 h-14 rounded-sm bg-secondary flex-shrink-0"
                style={artCell}
              />
            )}
            <div className="min-w-0 flex-1" style={cell(100)}>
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
                  hintAlbum(shownTrack.album as Album);
                  nav.navigate({ kind: "album", id: shownTrack.album.id });
                }}
                onContextMenu={(e) =>
                  ctxMenu.open(e, () =>
                    buildTrackMenu(sdkTrack(shownTrack), {
                      navArtist: (id) => {
                        const hit = shownTrack.artists.find((x) => x.id === id);
                        if (hit) hintArtist(hit);
                        nav.navigate({ kind: "artist", id });
                      },
                      navAlbum: (id) => {
                        hintAlbum(shownTrack.album as Album);
                        nav.navigate({ kind: "album", id });
                      },
                      navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                      toast: (msg, kind, icon) => toast.push(msg, kind, icon),
                    }),
                  )
                }
                onMouseEnter={() => warmAlbum(shownTrack.album.id)}
                className="block max-w-full truncate text-left text-sm text-foreground hover:underline"
                title={`Go to album ${shownTrack.album.name}`}
              >
                {shownTrack.name}
              </button>
              <div className="truncate text-xs text-muted-foreground/80">
                {shownTrack.artists.map((a, i) => (
                  <span key={a.id}>
                    {i > 0 && ", "}
                    <button
                      onClick={() => {
                        hintArtist(a);
                        nav.navigate({ kind: "artist", id: a.id });
                      }}
                      onContextMenu={(e) =>
                        ctxMenu.open(e, () =>
                          buildArtistMenu(sdkArtist(a), {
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
            <span
              className="flex flex-shrink-0 items-center gap-1.5"
              style={cell(100)}
            >
              <span className="hidden md:contents">
                <KeyCaps shortcut="likeCurrent" />
              </span>
              <LikeButton trackId={shownTrack.id} size={16} className="p-1" />
            </span>
          </div>
        )}
      </div>

      <div
        className={`${
          idle ? "hidden md:flex" : "flex"
        } flex-none flex-col items-center md:flex-1 md:max-w-2xl md:mx-auto`}
        style={cell(120)}
      >
        <div className="relative flex items-center gap-2 md:gap-4">
          {/* Transport controls: transform-only spring on hover, disabled
              under reduced motion. */}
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
            aria-label={isPlaying ? "Pause" : "Resume"}
          >
            {isPlaying ? (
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

      {moreOpen && !idle && (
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
                className="flex items-center gap-1.5 p-2 text-muted-foreground hover:text-foreground transition"
                aria-label={
                  queueCount > 0 ? `Toggle queue, ${queueCount} waiting` : "Toggle queue"
                }
              >
                <ListMusic size={16} />
                <QueueBadge count={queueCount} />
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

      {/* Right cluster. Queue and volume are the SAME nodes in both states and
          keep their width, so they never slide sideways. Below md the live
          bar hides this cluster (those controls live in the sheet). */}
      <div
        className={`items-center gap-2 justify-end lg:w-72 ${
          idle ? "flex md:w-56" : "hidden md:flex w-56"
        }`}
      >
        {/* The readout sits with the other secondary chrome (aria.fm-b0a4). */}
        <span
          className={`hidden lg:block flex-shrink-0 whitespace-nowrap mr-1 font-mono text-[10px] tabular-nums ${
            reading.vouched
              ? "text-muted-foreground/80"
              : "text-muted-foreground/45 italic"
          }`}
          style={cell(140)}
          title={
            reading.vouched
              ? undefined
              : progressTitle(reading.lastKnownMs, null, fmtTime)
          }
        >
          {reading.vouched ? fmtTime(reading.ms ?? 0) : UNVOUCHED_TIME} /{" "}
          {fmtTime(duration)}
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
          style={cell(140)}
          aria-hidden={idle}
          tabIndex={idle ? -1 : undefined}
        >
          <Mic2 size={14} />
        </button>
        <button
          onClick={onToggleQueue}
          className="flex items-center gap-1.5 p-1.5 text-muted-foreground hover:text-foreground transition"
          aria-label={
            queueCount > 0 ? `Toggle queue, ${queueCount} waiting` : "Toggle queue"
          }
          title="Queue"
        >
          <ListMusic size={14} />
          <QueueBadge count={queueCount} />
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

// A count on the queue button, shown only when something is waiting. Quiet by
// design: it reports, it doesn't summon.
function QueueBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return (
    <span className="rounded-full bg-secondary px-1.5 py-px text-[10px] leading-4 tabular-nums text-foreground/80">
      {formatQueueCount(count)}
    </span>
  );
}
