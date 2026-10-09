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
//   stale    — the backend is alive and cannot reach Spotify (aria.fm-o8dt).
//              The track stays, because the track is still what is loaded.
//              The POSITION does not: it is a number last confirmed some
//              time ago, and the screenshot in
//              docs/verification/aria.fm-a8t.md has this bar sitting on 0:04
//              of 8:01 while the network was gone, presented exactly as if
//              it were current. aria.fm-tebo's 150s run is worse — 2 seconds
//              on screen while the track was really 2m34s in, then a 152s
//              jump. So the readout is withheld rather than repeated.
//
// The decision itself is transportMode() in lib/reachability.ts, where the
// ordering between these is asserted.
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
// are the same <footer>, not two renders: the queue button and the volume
// slider are literally the same DOM nodes in both states, so they ride the
// height change instead of being destroyed and rebuilt 40px higher. That
// continuity is the whole effect — the fades below are decoration on top of
// it.
//
// Arrivals stagger, departures don't. Growing: the container opens first and
// the new content lands in the room that just appeared, ~60ms apart, which
// reads as a single gesture rather than four. Collapsing: everything
// transient leaves together, THEN the height goes — a staggered exit looks
// like the UI is reluctant to let go.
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
  // still wearing its artwork and title. Without it the content blanks on the
  // frame playback ends and only the empty box animates, which is the tell
  // that two states were swapped rather than one surface resized.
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

  // The bar's position is a clock read against a frame, not a state value that
  // ticks (aria.fm-yvdb). useProgressGlide owns the seek input's --fill and
  // writes it directly, so the glide costs no renders; `localProgress` below
  // is the once-a-second value React DOES render — the input's value and the
  // timestamp, neither of which can show anything finer.
  //
  // The inputs are `playback`, not `shownPlayback`: a bar fading out after
  // playback ended freezes and empties rather than gliding on through a track
  // nothing is playing, which is what the interval this replaced did.
  //
  // `playing` is also false while the transport is `stale`. A glide left
  // running through an outage does not merely hold a stale number, it
  // manufactures new ones at one second per second — the bar would count
  // confidently through a track that stopped streaming minutes ago. That is
  // strictly worse than the frozen readout in the aria.fm-a8t screenshot,
  // and it is what happens by default when the last frame said is_playing.
  const glide = useProgressGlide({
    positionMs: playback?.progress_ms ?? 0,
    trackKey: playback?.item?.uri ?? null,
    durationMs: duration,
    playing: (playback?.is_playing ?? false) && transport !== "stale",
    scrubbing,
    reduced,
  });
  const localProgress = glide.displayMs;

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
  // This is playbackView() from scripts/outage-view.mjs moved into the
  // product: a reading is a value plus its provenance, and one that cannot be
  // vouched for is withheld rather than repeated under the present tense.
  const reading = progressReading(localProgress, transport);
  // A parked control must not look live: no hover spring, dimmed, and the
  // cursor says so. Chromium's :disabled suppresses :hover/:active, but
  // the spring is a Tailwind hover: variant on the class itself, so it is
  // overridden explicitly.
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

  // Artwork arrives first and grows into place rather than sliding: it's the
  // one element with real size, so scale is what reads.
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

  // A drag can end somewhere the input never hears about: the pointer lost to
  // another element, or a pointercancel from the compositor. commitSeek is the
  // only thing that clears `scrubbing`, and progressGlide gates BOTH its frame
  // loop and its poll reconcile on that flag (progressGlide.ts:293, :321) — so
  // a pointerup that goes missing does not degrade the bar, it ends it. The bar
  // freezes for the rest of the session while playback carries on underneath.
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

  // One bar height at every width (aria.fm-b0a4). h-24 existed to house the
  // labelled seek row and was pure padding once that row went; h-16 then left
  // the 56px artwork with 4px of air top and bottom, which read as a crop.
  // h-20 gives it 12px on each side.
  return (
    <footer
      className="relative flex-shrink-0 bg-card border-t flex items-center px-3 md:px-4 gap-3 md:gap-4"
      style={footerStyle}
    >
      {/* The seek bar, at every width (aria.fm-b0a4). It started as the
          compact layout's concession and turned out to be the better control
          full stop: the whole bar width is the scrub target instead of a
          slider pinched between two time labels, and it costs no height, so
          the transport doesn't need a third stacked row. Desktop keeps the
          numbers as a caption under the buttons. */}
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
          // A pointer seek must not leave the bar holding focus. Space is the
          // next thing a hand reaches for and it belongs to the transport;
          // blurring here also means the focus treatment can only ever be
          // reached by keyboard, which is the only place it earns its keep.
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

      {/* The seek LINE, which the input above no longer paints (see
          .slider-edge in globals.css). It sits under the input so the thumb
          still draws over it, and takes no pointer events — the input is the
          whole control as far as the user and the accessibility tree are
          concerned.

          The inner <i> is the filled part, and useProgressGlide is the only
          writer of its transform: React renders no transform here at all,
          because re-applying the once-a-second value would undo the frame that
          had just been painted. */}
      <div className="seek-fill absolute inset-x-0 top-0 z-10" style={cell(160)} aria-hidden>
        <i ref={glide.ref} />
      </div>

      {/* The drag thumb, for the same reason the line moved out here: the
          native range thumb is positioned from the input's value, and that
          value is quantised to whole seconds twice over — displayMs moves once
          a second by design, and step={1000} snaps it again. Beside a line
          gliding every frame that reads as the dot dragging its heels
          (aria.fm-v27k). The input keeps the 14px grab band and the
          accessibility tree; its own thumb is invisible. */}
      <div
        className="seek-thumb absolute inset-x-0 top-0 z-30"
        /* cell() sets pointerEvents INLINE, and inline beats the stylesheet, so
           .seek-thumb's own `pointer-events: none` never reached this element.
           Sitting above the input at z-30 it then ate the press: grabbing the
           visible dot never reached the range input, no drag began, and moving
           the mouse swept a text selection across the page instead. The fill
           has the same inline override and gets away with it only because it
           is below the input. */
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

      {/* Right cluster. Queue and volume are the SAME nodes in both states —
          they never fade, they just ride the bar up and down. Same w-56 at
          md+ in both, so they don't slide sideways either. Below md the live
          bar hides this cluster (the narrow layout keeps those controls in
          the sheet above), so continuity there is a wash. */}
      <div
        className={`items-center gap-2 justify-end lg:w-72 ${
          idle ? "flex md:w-56" : "hidden md:flex w-56"
        }`}
      >
        {/* The readout belongs with the other secondary chrome, on the row
            everything else already sits on (aria.fm-b0a4). Under the
            transport it was an orphan baseline, and the seek bar it annotates
            now spans the whole footer, so it has no near end to sit beside. */}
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
// design: it reports, it doesn't summon — the queue is somewhere you go when
// you're curious, not an alert. Tabular figures so 1 and 11 sit the same
// width apart from the icon.
function QueueBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return (
    <span className="rounded-full bg-secondary px-1.5 py-px text-[10px] leading-4 tabular-nums text-foreground/80">
      {formatQueueCount(count)}
    </span>
  );
}
