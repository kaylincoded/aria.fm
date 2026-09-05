import { useEffect, useMemo, useRef, useState } from "react";
import { Music2, RefreshCw, X } from "lucide-react";
import * as backend from "../lib/backend";
import { EmptyState } from "../components/EmptyState";
import { usePrefersReducedMotion } from "../components/PageStack";
import type { Lyrics, Track } from "../types/spotify";

interface Props {
  track: Track | undefined;
  progressMs: number;
  isPlaying: boolean;
  onClose: () => void;
}

type Status =
  | { kind: "idle" }
  | { kind: "loading" }
  | { kind: "ok"; lyrics: Lyrics }
  | { kind: "empty" }
  | { kind: "error"; message: string };

// LyricsPage renders the currently-playing track's lyrics, with active-
// line highlight and auto-scroll for LINE_SYNCED tracks. UNSYNCED tracks
// render as a plain centered list.
//
// Position model: server playback:state ticks every 2s; locally we
// interpolate at 100ms while is_playing, freezing on pause (player:paused
// already clamps is_playing via App.tsx). Active line index = largest i
// where lines[i].startTimeMs <= virtualProgressMs. Auto-scroll uses
// scrollIntoView({block:'center'}); manual scroll pauses auto for 5s so
// the user can read ahead without fighting the scroll.
export function LyricsPage({ track, progressMs, isPlaying, onClose }: Props) {
  const [status, setStatus] = useState<Status>({ kind: "idle" });
  const cacheRef = useRef<Map<string, Lyrics | null>>(new Map());

  const uri = track?.uri;

  useEffect(() => {
    if (!uri) {
      setStatus({ kind: "idle" });
      return;
    }

    const cached = cacheRef.current.get(uri);
    if (cached !== undefined) {
      setStatus(cached ? { kind: "ok", lyrics: cached } : { kind: "empty" });
      return;
    }

    let cancelled = false;
    setStatus({ kind: "loading" });
    backend
      .GetLyrics(uri)
      .then((lyrics) => {
        if (cancelled) return;
        cacheRef.current.set(uri, lyrics);
        setStatus(lyrics ? { kind: "ok", lyrics } : { kind: "empty" });
      })
      .catch((e) => {
        if (cancelled) return;
        setStatus({
          kind: "error",
          message: e instanceof Error ? e.message : String(e),
        });
      });

    return () => {
      cancelled = true;
    };
  }, [uri]);

  const retry = () => {
    if (!uri) return;
    cacheRef.current.delete(uri);
    setStatus({ kind: "loading" });
    backend
      .GetLyrics(uri)
      .then((lyrics) => {
        cacheRef.current.set(uri, lyrics);
        setStatus(lyrics ? { kind: "ok", lyrics } : { kind: "empty" });
      })
      .catch((e) =>
        setStatus({
          kind: "error",
          message: e instanceof Error ? e.message : String(e),
        }),
      );
  };

  return (
    <div className="relative h-full flex flex-col">
      {/* The visible way out; Escape does the same thing (App handles it,
          since lyrics is a toggle rather than a nav-stack entry). Lyrics
          hides the BackBar, so without this the only exit anyone can see is
          the transport's mic — a toggle that doesn't announce it is currently
          on (aria.fm-df1h). Sits outside the scroller so it stays put as the
          lyrics follow the track, and right-4 clears the scrollbar rather
          than sitting under it. */}
      <button
        onClick={onClose}
        aria-label="Close lyrics"
        title="Close lyrics"
        className="absolute right-4 top-3 z-10 rounded-md p-1.5 text-muted-foreground/70 transition hover:bg-secondary/60 hover:text-foreground [[data-aria-shell=darwin]_&]:[-webkit-app-region:no-drag]"
      >
        <X size={18} />
      </button>
      <LyricsBody
        status={status}
        hasTrack={!!track}
        onRetry={retry}
        progressMs={progressMs}
        isPlaying={isPlaying}
      />
    </div>
  );
}

function LyricsBody({
  status,
  hasTrack,
  onRetry,
  progressMs,
  isPlaying,
}: {
  status: Status;
  hasTrack: boolean;
  onRetry: () => void;
  progressMs: number;
  isPlaying: boolean;
}) {
  if (!hasTrack) {
    return (
      <ScrollShell>
        <EmptyState
          icon={<Music2 size={40} strokeWidth={1.25} />}
          title="Nothing playing"
          hint="Start a track to see its lyrics here."
        />
      </ScrollShell>
    );
  }

  switch (status.kind) {
    case "idle":
    case "loading":
      return (
        <ScrollShell>
          <div className="flex items-center justify-center py-16 text-xs uppercase tracking-widest text-muted-foreground/60">
            loading…
          </div>
        </ScrollShell>
      );

    case "empty":
      return (
        <ScrollShell>
          <EmptyState
            icon={<Music2 size={40} strokeWidth={1.25} />}
            title="No lyrics available"
            hint="Spotify doesn't have lyrics for this track."
          />
        </ScrollShell>
      );

    case "error":
      return (
        <ScrollShell>
          <EmptyState
            icon={<Music2 size={40} strokeWidth={1.25} />}
            title="Lyrics failed to load"
            hint={status.message}
            action={
              <button
                onClick={onRetry}
                className="flex items-center gap-1.5 px-3 py-1.5 text-xs bg-secondary hover:bg-secondary/80 rounded transition"
              >
                <RefreshCw size={12} />
                Retry
              </button>
            }
          />
        </ScrollShell>
      );

    case "ok":
      return (
        <LyricsLines
          lyrics={status.lyrics}
          progressMs={progressMs}
          isPlaying={isPlaying}
        />
      );
  }
}

function ScrollShell({ children }: { children: React.ReactNode }) {
  return <div className="flex-1 min-h-0 overflow-y-auto">{children}</div>;
}

// SCROLL_DURATION_MS — duration of the per-line opacity/translate fade.
// Tuned to feel coupled to the auto-scroll without lagging behind it.
const SCROLL_DURATION_MS = 900;
// SCROLL_EASE — Apple's standard spring-out cubic-bezier (also used by
// the line opacity fade). Keeps motion and brightness in lockstep.
const SCROLL_EASE = "cubic-bezier(0.32, 0.72, 0, 1)";

// scrollEase — SCROLL_EASE evaluated in JS (bisection on the bezier's
// x-axis), so the auto-follow scroll can ride the exact same curve as the
// per-line opacity/transform fades. Native scrollIntoView({smooth}) uses
// Chromium's own distance-based curve (~200ms for a one-line hop), which
// visibly SNAPPED against the 900ms line fades — the two motions must
// share one clock and one curve to read as a single gesture.
function scrollEase(x: number): number {
  if (x <= 0) return 0;
  if (x >= 1) return 1;
  const bx = (t: number) => 3 * t * (1 - t) * (1 - t) * 0.32 + t * t * t;
  const by = (t: number) =>
    3 * t * (1 - t) * (1 - t) * 0.72 + 3 * t * t * (1 - t) + t * t * t;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2;
    if (bx(mid) < x) lo = mid;
    else hi = mid;
  }
  return by((lo + hi) / 2);
}
// AUTO_RESUME_MS — after a manual scroll, how long auto-follow stays
// disabled before snapping back to the active line. 5s is enough to
// scroll-and-read without the auto-follow yanking the viewport away
// mid-read; short enough that the user doesn't have to do anything
// special to resume.
const AUTO_RESUME_MS = 5000;

function LyricsLines({
  lyrics,
  progressMs,
  isPlaying,
}: {
  lyrics: Lyrics;
  progressMs: number;
  isPlaying: boolean;
}) {
  const lines = lyrics.lines;

  // Pre-parse startTimeMs once per lyrics blob. Spotify wire format is
  // ms-as-string; lyric blobs typically have <200 lines so a fresh number
  // array is cheap.
  const startMs = useMemo(
    () => lines.map((l) => Number(l.startTimeMs) || 0),
    [lines],
  );
  const synced = useMemo(
    () =>
      lyrics.syncType === "LINE_SYNCED" &&
      startMs.some((ms, i) => i > 0 && ms > 0),
    [lyrics.syncType, startMs],
  );

  // Active-line state. Only updates when the line boundary actually
  // changes — driven by requestAnimationFrame from a refs-only virtual
  // clock so the component does NOT re-render at tick rate. The previous
  // setInterval(100ms) + setState approach forced 10Hz reconciliation
  // that blocked the compositor; this approach setStates only on
  // boundary crossings (≈ once per lyric line), letting the GPU run the
  // transform + opacity transitions at full monitor refresh.
  const lastEmitRef = useRef({ posMs: progressMs, at: performance.now() });
  const [activeIndex, setActiveIndex] = useState(() =>
    synced ? findActiveIndex(startMs, progressMs) : -1,
  );

  useEffect(() => {
    lastEmitRef.current = { posMs: progressMs, at: performance.now() };
    if (synced) {
      setActiveIndex((prev) => {
        const next = findActiveIndex(startMs, progressMs);
        return prev === next ? prev : next;
      });
    }
  }, [progressMs, synced, startMs]);

  useEffect(() => {
    if (!synced || !isPlaying) return;
    // Re-anchor the virtual clock to NOW on play resumption. Otherwise
    // the first rAF tick uses lastEmitRef.at from the last pre-pause emit
    // and adds the entire paused duration to virtualMs in one frame —
    // active index jumps forward, then snaps back when the next server
    // emit (~2s) re-seeds the anchor with the actual paused position.
    lastEmitRef.current = {
      posMs: lastEmitRef.current.posMs,
      at: performance.now(),
    };
    let raf = 0;
    let lastCheck = 0;
    // Throttle to ~15Hz. The active-line highlight only changes on line
    // boundaries (every few seconds), so reconciling at full monitor
    // refresh (up to 180Hz here) is wasted main-thread wakeups; 66ms is
    // imperceptible for highlight timing.
    const tick = (now: number) => {
      if (now - lastCheck >= 66) {
        lastCheck = now;
        const { posMs, at } = lastEmitRef.current;
        const v = posMs + (performance.now() - at);
        const next = findActiveIndex(startMs, v);
        setActiveIndex((prev) => (prev === next ? prev : next));
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [synced, isPlaying, startMs]);

  // Native-scroll auto-follow. The viewport uses overflow-y-auto so the
  // user can scroll freely; the active line is re-centred with the
  // browser-native smooth scroll (scrollIntoView), which animates on the
  // compositor. The previous custom JS animator wrote scrollTop every
  // frame (hundreds of scroll events) and read offsetTop/offsetHeight
  // (forced synchronous layout), which pegged the main thread at 1440p —
  // see docs/research/webkit-hyprland-performance.md (aria.fm-6z7).
  const viewportRef = useRef<HTMLDivElement | null>(null);
  const lineRefs = useRef<Array<HTMLParagraphElement | null>>([]);
  // Wall-clock until which onScroll events are still the tail of our
  // programmatic scroll. Native smooth scrolling dispatches many onScroll
  // events over an indeterminate duration; this window classifies them so
  // they aren't misread as a manual scroll.
  const programmaticUntilRef = useRef(0);
  const [autoPaused, setAutoPaused] = useState(false);
  const resumeTimerRef = useRef<number | null>(null);

  // Focus is line[activeIndex] when playing; pre-roll (activeIndex < 0)
  // anchors to line[0] so the first lyric is centered before it lights up.
  const focusIndex = activeIndex < 0 ? 0 : activeIndex;
  const reduced = usePrefersReducedMotion();

  // In-flight auto-follow scroll animation (rAF id), so a new focus line
  // or a user takeover can cancel it.
  const scrollAnimRef = useRef<number | null>(null);
  const cancelScrollAnim = () => {
    if (scrollAnimRef.current !== null) {
      cancelAnimationFrame(scrollAnimRef.current);
      scrollAnimRef.current = null;
    }
  };

  // recenter scrolls the focus line to the viewport centre.
  //
  // Smooth path: a rAF animator on the SAME duration and curve as the
  // per-line fades (SCROLL_DURATION_MS / scrollEase), so scroll and
  // brightness move as one gesture — native scrollIntoView({smooth}) uses
  // its own fast distance-based curve and snapped against the 900ms fades.
  // Layout is read ONCE up front (the old animator this page removed —
  // aria.fm-6z7 — pegged the main thread with per-frame offsetTop reads);
  // the loop only writes scrollTop.
  const recenter = (instant: boolean) => {
    const viewport = viewportRef.current;
    const target = lineRefs.current[focusIndex];
    if (!target) return;
    cancelScrollAnim();

    if (instant || reduced || !viewport) {
      programmaticUntilRef.current = Date.now() + 100;
      target.scrollIntoView({ block: "center", behavior: "auto" });
      return;
    }

    const vRect = viewport.getBoundingClientRect();
    const tRect = target.getBoundingClientRect();
    const delta =
      tRect.top + tRect.height / 2 - (vRect.top + vRect.height / 2);
    if (Math.abs(delta) < 1) return;
    const from = viewport.scrollTop;
    programmaticUntilRef.current = Date.now() + SCROLL_DURATION_MS + 150;
    const t0 = performance.now();
    const step = (now: number) => {
      const p = Math.min(1, (now - t0) / SCROLL_DURATION_MS);
      viewport.scrollTop = from + delta * scrollEase(p);
      scrollAnimRef.current = p < 1 ? requestAnimationFrame(step) : null;
    };
    scrollAnimRef.current = requestAnimationFrame(step);
  };

  // Native smooth scrolling auto-cancels when the user grabs the wheel;
  // the rAF animator must do the same or it fights the user for up to
  // 900ms. Zeroing programmaticUntil lets the very next scroll event
  // register as manual (→ autoPaused) instead of being classified as the
  // tail of our animation.
  const handleUserTakeover = () => {
    if (scrollAnimRef.current !== null) {
      cancelScrollAnim();
      programmaticUntilRef.current = 0;
    }
  };

  // Re-center when the focus line changes — unless the user is scrolling
  // manually (autoPaused re-resumes AUTO_RESUME_MS after the last scroll).
  useEffect(() => {
    if (!synced || autoPaused) return;
    recenter(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusIndex, synced, lines.length, autoPaused]);

  // Resize handling lives in its own effect so the ResizeObserver's
  // initial fire (which the spec dispatches on every observe()) can't
  // re-trigger a scroll. Skip the first callback; re-center instantly on
  // real size changes. Reads focusIndex from a ref so the closure stays
  // accurate without re-subscribing.
  const focusIndexRef = useRef(focusIndex);
  focusIndexRef.current = focusIndex;
  useEffect(() => {
    if (!synced) return;
    const viewport = viewportRef.current;
    if (!viewport) return;
    let initial = true;
    const ro = new ResizeObserver(() => {
      if (initial) {
        initial = false;
        return;
      }
      programmaticUntilRef.current = Date.now() + 200;
      lineRefs.current[focusIndexRef.current]?.scrollIntoView({
        block: "center",
        behavior: "auto",
      });
    });
    ro.observe(viewport);
    return () => ro.disconnect();
  }, [synced]);

  const handleScroll = () => {
    if (Date.now() < programmaticUntilRef.current) return;
    // User-initiated scroll detected. Pause auto-follow, arm resume timer.
    setAutoPaused(true);
    if (resumeTimerRef.current !== null) {
      window.clearTimeout(resumeTimerRef.current);
    }
    resumeTimerRef.current = window.setTimeout(() => {
      setAutoPaused(false);
      resumeTimerRef.current = null;
    }, AUTO_RESUME_MS);
  };

  useEffect(
    () => () => {
      if (resumeTimerRef.current !== null) {
        window.clearTimeout(resumeTimerRef.current);
      }
      if (scrollAnimRef.current !== null) {
        cancelAnimationFrame(scrollAnimRef.current);
      }
    },
    [],
  );

  if (lines.length === 0) {
    return (
      <ScrollShell>
        <EmptyState
          icon={<Music2 size={40} strokeWidth={1.25} />}
          title="No lyrics available"
        />
      </ScrollShell>
    );
  }

  // UNSYNCED path: classic static scroll. No transforms, no focus.
  if (!synced) {
    return (
      <div className="flex-1 min-h-0 overflow-y-auto">
        <div className="mx-auto max-w-2xl px-8 py-12 flex flex-col gap-5 text-center">
          {lines.map((line, i) => {
            const text = line.words.trim();
            if (text === "") {
              return <div key={i} className="h-2" aria-hidden="true" />;
            }
            return (
              <p key={i} className={LINE_BASE} style={{ opacity: 0.9 }}>
                {text}
              </p>
            );
          })}
          <p className="mt-10 text-[10px] uppercase tracking-widest text-muted-foreground/40">
            {lyrics.provider || "lyrics"} · unsynced
          </p>
        </div>
      </div>
    );
  }

  // SYNCED path: native-scroll auto-follow. Opacity / per-line lift are
  // still inline styles for cheap reconciliation; the container uses
  // overflow-y-auto + scrollTo({behavior:'smooth'}) for the auto-follow
  // motion. Manual scroll pauses auto for AUTO_RESUME_MS.
  return (
    <div
      ref={viewportRef}
      onScroll={handleScroll}
      onWheel={handleUserTakeover}
      onPointerDown={handleUserTakeover}
      className="flex-1 min-h-0 overflow-y-auto relative"
      style={{
        // Promote viewport to its own compositor layer so child transforms
        // composite against a stable backing — avoids re-rasterizing the
        // page background as lines translate over it.
        transform: "translateZ(0)",
        contain: "layout paint",
      }}
    >
      {/* Top/bottom padding = ~50vh so the first and last line can both
          reach the viewport center via scrollTo. */}
      <div
        className="mx-auto max-w-2xl px-8 flex flex-col gap-5 text-center"
        style={{
          paddingTop: "50vh",
          paddingBottom: "50vh",
        }}
      >
        {lines.map((line, i) => {
          const text = line.words.trim();
          if (text === "") {
            return (
              <div
                key={i}
                ref={(el) => {
                  lineRefs.current[i] = el as unknown as HTMLParagraphElement | null;
                }}
                className="h-2"
                aria-hidden="true"
              />
            );
          }
          // Pre-roll: shift the brightness band so line 0 reads as
          // "upcoming" rather than "active" until it actually plays.
          // Once activeIndex >= 0, normal distance band applies.
          const dist =
            activeIndex < 0 ? Math.min(i + 1, 5) : Math.abs(i - activeIndex);
          return (
            <p
              key={i}
              ref={(el) => {
                lineRefs.current[i] = el;
              }}
              className={LINE_BASE}
              style={{
                opacity: distanceOpacity(dist),
                transform: `translate3d(0, ${distanceLift(dist)}px, 0) scale(${distanceScale(dist)})`,
                transition: `opacity ${SCROLL_DURATION_MS}ms ${SCROLL_EASE}, transform ${SCROLL_DURATION_MS}ms ${SCROLL_EASE}`,
                // Promote ONLY the visible focus band. A permanent
                // will-change on every line gives a 50–100-line song that many
                // permanently-promoted compositor layers, all composited every
                // frame UI-process-side — which pegs the main thread at 1440p
                // (CPU-bound compositing, GPU idle). Far lines aren't animating
                // perceptibly, so they don't need a layer; transform/opacity
                // transitions on band lines still auto-promote while running.
                willChange: dist <= 2 ? "opacity, transform" : "auto",
                backfaceVisibility: "hidden",
              }}
            >
              {text}
            </p>
          );
        })}
        <p className="mt-10 text-[10px] uppercase tracking-widest text-muted-foreground/40">
          {lyrics.provider || "lyrics"} · synced
        </p>
      </div>
    </div>
  );
}

// LINE_BASE is the static class string applied to every line — uniform
// typography. Brightness (opacity) and motion (translateY) come through
// inline styles so they're GPU-composited; the className itself never
// changes, so the browser doesn't re-resolve styles on every tick.
const LINE_BASE = "text-xl md:text-2xl leading-relaxed font-medium";

// findActiveIndex finds the largest i where startMs[i] <= ms via binary
// search. Returns -1 when no line has started yet (pre-roll).
function findActiveIndex(startMs: number[], ms: number): number {
  let lo = 0;
  let hi = startMs.length - 1;
  let ans = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (startMs[mid] <= ms) {
      ans = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return ans;
}

// distanceOpacity maps distance-from-active to an opacity value. Tuned
// for Apple-Music feel: slow falloff in the focus band, steeper falloff
// for context lines, hard floor for far lines. Driven via inline style
// because opacity transitions are GPU-composited — avoids the main-thread
// repaint that text-color transitions trigger.
function distanceOpacity(dist: number | null): number {
  if (dist === null) return 0.9;
  if (dist <= 0) return 1;
  if (dist === 1) return 0.7;
  if (dist === 2) return 0.5;
  if (dist === 3) return 0.35;
  return 0.22;
}

// distanceScale gives the active line a subtle lift (Apple Music does
// this — the current lyric is ~3-4% larger and rises a hair). The motion
// is barely perceptible per-frame but the eye reads it as "this line is
// alive," which masks any micro-stutter in the opacity fade and makes
// the whole thing feel native. Pure compositor (transform), zero paint.
function distanceScale(dist: number | null): number {
  if (dist === null) return 1;
  if (dist <= 0) return 1.04;
  return 1;
}

function distanceLift(dist: number | null): number {
  if (dist === null) return 0;
  if (dist <= 0) return -2;
  return 0;
}
