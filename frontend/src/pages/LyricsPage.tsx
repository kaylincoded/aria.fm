import { useEffect, useMemo, useRef, useState } from "react";
import { Music2, RefreshCw } from "lucide-react";
import * as backend from "../lib/backend";
import { EmptyState } from "../components/EmptyState";
import type { Lyrics, Track } from "../types/spotify";

interface Props {
  track: Track | undefined;
  progressMs: number;
  isPlaying: boolean;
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
export function LyricsPage({ track, progressMs, isPlaying }: Props) {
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
    <div className="h-full flex flex-col">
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

// SCROLL_DURATION_MS — duration of the translate transition for synced
// lyrics. Tuned to match the typography fade (lineClass duration).
const SCROLL_DURATION_MS = 900;
// SCROLL_EASE — Apple's standard spring-out cubic-bezier (also used by
// the line opacity fade). Keeps motion and brightness in lockstep.
const SCROLL_EASE = "cubic-bezier(0.32, 0.72, 0, 1)";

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
    const tick = () => {
      const { posMs, at } = lastEmitRef.current;
      const v = posMs + (performance.now() - at);
      const next = findActiveIndex(startMs, v);
      setActiveIndex((prev) => (prev === next ? prev : next));
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [synced, isPlaying, startMs]);

  // Transform-based scroll. For synced lyrics we don't use container
  // overflow — we translate the whole stack with a long-eased CSS
  // transition so motion stays in lockstep with the color fade. Native
  // scrollIntoView({smooth}) on WebKit feels chunky by comparison.
  //
  // Locked behavior matches Apple Music: no manual scroll override while
  // synced is playing. UNSYNCED lyrics keep native overflow scroll.
  const viewportRef = useRef<HTMLDivElement | null>(null);
  const stackRef = useRef<HTMLDivElement | null>(null);
  const lineRefs = useRef<Array<HTMLParagraphElement | null>>([]);
  const [translateY, setTranslateY] = useState(0);

  // Recompute the translate whenever the focus target changes. Focus is
  // line[activeIndex] when playing; pre-roll (activeIndex < 0) anchors to
  // line[0] so the first lyric is centered before it lights up.
  const focusIndex = activeIndex < 0 ? 0 : activeIndex;

  useEffect(() => {
    if (!synced) return;
    const viewport = viewportRef.current;
    const target = lineRefs.current[focusIndex];
    if (!viewport || !target) return;
    const recompute = () => {
      const vh = viewport.clientHeight;
      const ty = vh / 2 - target.offsetTop - target.offsetHeight / 2;
      setTranslateY(ty);
    };
    recompute();
    // Recompute on viewport resize so the active line stays centered when
    // the window changes width/height (line wrap shifts everything).
    const ro = new ResizeObserver(recompute);
    ro.observe(viewport);
    ro.observe(target);
    return () => ro.disconnect();
  }, [focusIndex, synced, lines.length]);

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

  // SYNCED path: locked auto-translate stack. Both transform and opacity
  // are inline styles so they're driven by the compositor — the only
  // re-renders happen when activeIndex changes (boundary cross), and
  // even then the same JSX elements get updated style props rather than
  // new className strings, keeping reconciliation cheap.
  return (
    <div
      ref={viewportRef}
      className="flex-1 min-h-0 overflow-hidden relative"
      style={{
        // Promote viewport to its own compositor layer so child transforms
        // composite against a stable backing — avoids re-rasterizing the
        // page background as lines translate over it.
        transform: "translateZ(0)",
        contain: "layout paint",
      }}
    >
      <div
        ref={stackRef}
        className="mx-auto max-w-2xl px-8 flex flex-col gap-5 text-center"
        style={{
          transform: `translate3d(0, ${translateY}px, 0)`,
          transition: `transform ${SCROLL_DURATION_MS}ms ${SCROLL_EASE}`,
          willChange: "transform",
          backfaceVisibility: "hidden",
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
                willChange: "opacity, transform",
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
