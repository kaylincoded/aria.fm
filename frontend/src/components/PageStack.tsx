import { useEffect, useState } from "react";
import type { Route } from "../types/ui";
import { routeKey } from "../types/ui";
import { HeroBackdropLayer } from "./HeroBackdrop";

// PageStack renders the detail routes stacked above the persisted
// Library/Search base. A push cross-fades the new card in while it nudges a
// short distance left from the right (the push direction); a pop cross-fades
// the top card out as it nudges back to the right, revealing the page
// beneath. The leaving card stays mounted until its transition ends.
//
// Deliberately light: a small translate + opacity on already-promoted layers
// rather than a full-width slide of these heavy pages — WebKitGTK's
// compositor stays smooth on the former, janks on the latter. Cards are
// self-scrolling and transparent; a single persistent HeroBackdropLayer
// behind them is the opaque background (so the hero stays still across
// detail<->detail nav). The base's own cross-fade (first push / last pop) is
// handled by App.tsx.

const DURATION_MS = 200;
const EASE = "ease-out";
// Exported so surfaces outside the stack that change state on a nav can ride
// the same clock — the sidebar's selected fill among them (aria.fm-jkcs). A
// nav-driven change on a different curve reads as its own event and pulls the
// eye off the page that's actually moving.
export const PAGE_DURATION_MS = DURATION_MS;
export const PAGE_EASE = EASE;
// Distance the entering/leaving card travels — a subtle directional nudge,
// not a full-width slide. Positive = from/to the right (the push/pop way).
const SHIFT = "24px";

// Shared transition for every animating surface (the detail cards here and
// the base <main> in App.tsx) so they move and fade in lockstep.
export const PAGE_TRANSITION = `transform ${DURATION_MS}ms ${EASE}, opacity ${DURATION_MS}ms ${EASE}`;

type CardStatus = "entering" | "active" | "exiting";

interface Card {
  key: string;
  route: Route;
  status: CardStatus;
}

interface Props {
  // Detail routes above the primary, depth order (nav.detailRoutes).
  routes: Route[];
  // True while a slide is in flight; translating cards drop their visible
  // scrollbar so the native bar doesn't ride along with the translate. Width
  // is held constant by scrollbar-gutter:stable regardless, so this never
  // causes a reflow — it's purely cosmetic.
  animating: boolean;
  renderRoute: (route: Route) => React.ReactNode;
}

// useMediaQuery answers a media query reactively — the generalisation of
// usePrefersReducedMotion below, used for the sidebar's md threshold
// (aria.fm-b0a4). Lives here because this is where the pattern already was.
export function useMediaQuery(query: string): boolean {
  const [matches, setMatches] = useState(
    () => typeof window !== "undefined" && !!window.matchMedia?.(query).matches,
  );
  useEffect(() => {
    const mq = window.matchMedia(query);
    const onChange = () => setMatches(mq.matches);
    onChange();
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [query]);
  return matches;
}

export function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(
    () =>
      typeof window !== "undefined" &&
      window.matchMedia?.("(prefers-reduced-motion: reduce)").matches,
  );
  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const onChange = () => setReduced(mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);
  return !!reduced;
}

export function PageStack({ routes, animating, renderRoute }: Props) {
  const reduced = usePrefersReducedMotion();

  const [cards, setCards] = useState<Card[]>(() =>
    routes.map((r) => ({
      key: routeKey(r),
      route: r,
      status: "active" as CardStatus,
    })),
  );

  // Reconcile the rendered cards with the desired detail stack. New top
  // routes mount as "entering" (off-screen right); a popped top route is
  // kept as "exiting" so it can slide out, then removed on transitionend.
  useEffect(() => {
    setCards((prev) => {
      const desiredSet = new Set(routes.map(routeKey));
      const byKey = new Map(prev.map((c) => [c.key, c]));

      const next: Card[] = routes.map((r) => {
        const k = routeKey(r);
        const existing = byKey.get(k);
        if (existing && existing.status !== "exiting") return existing;
        return { key: k, route: r, status: "entering" };
      });

      // Cards present before but gone now. Only the top one animates out
      // (a pop); any others were covered, so drop them immediately.
      const leaving = prev.filter(
        (c) => c.status !== "exiting" && !desiredSet.has(c.key),
      );
      const stillExiting = prev.filter((c) => c.status === "exiting");
      if (leaving.length > 0) {
        const top = leaving[leaving.length - 1];
        next.push({ ...top, status: "exiting" });
      }
      // Keep any in-flight exiting cards that haven't finished yet.
      for (const c of stillExiting) {
        if (!next.some((n) => n.key === c.key)) next.push(c);
      }
      return next;
    });
  }, [routes]);

  // Flip freshly-mounted "entering" cards to "active" after they've painted
  // off-screen, so the transform change animates. Double rAF guarantees the
  // entering position is committed before we trigger the transition.
  useEffect(() => {
    if (!cards.some((c) => c.status === "entering")) return;
    let raf2 = 0;
    const raf1 = requestAnimationFrame(() => {
      raf2 = requestAnimationFrame(() => {
        setCards((prev) =>
          prev.map((c) =>
            c.status === "entering" ? { ...c, status: "active" } : c,
          ),
        );
      });
    });
    return () => {
      cancelAnimationFrame(raf1);
      cancelAnimationFrame(raf2);
    };
  }, [cards]);

  // Safety net for removing exiting cards: onTransitionEnd handles the
  // normal case, but with reduced motion the transition is "none" and never
  // fires, and an interrupted transition can drop the event. Sweep any
  // exiting card after the animation window regardless.
  useEffect(() => {
    if (!cards.some((c) => c.status === "exiting")) return;
    const t = setTimeout(
      () => setCards((prev) => prev.filter((c) => c.status !== "exiting")),
      DURATION_MS + 80,
    );
    return () => clearTimeout(t);
  }, [cards]);

  if (cards.length === 0) return null;

  // The front card = topmost non-exiting card; it's interactive, opaque, and
  // sits at rest (translateX 0, opacity 1). Everything else fades out.
  let frontIdx = -1;
  for (let i = cards.length - 1; i >= 0; i--) {
    if (cards[i].status !== "exiting") {
      frontIdx = i;
      break;
    }
  }

  const transition = reduced ? "none" : PAGE_TRANSITION;

  // The persistent hero backdrop sits behind every card and shows the front
  // card's registered hero. When the front route changes but its hero URL
  // doesn't (e.g. artist <-> album for the same artist), the layer doesn't
  // repaint, so the backdrop stays dead still while the content cards
  // slide/fade over it. While popping to root (no front card) it tracks the
  // exiting card and fades out with the base cross-fade.
  const backdropKey =
    frontIdx >= 0 ? cards[frontIdx].key : cards[cards.length - 1]?.key;
  // Artist and album pages always resolve a hero, but only after they
  // mount and load; the layer holds the previous hero for them until it
  // arrives, instead of dropping to dark in between (aria.fm-2ew3).
  const frontKind = frontIdx >= 0 ? cards[frontIdx].route.kind : undefined;
  const heroRoute = frontKind === "artist" || frontKind === "album";

  return (
    <>
      <HeroBackdropLayer
        routeKey={backdropKey}
        heroRoute={heroRoute}
        visible={frontIdx >= 0}
        transition={transition}
      />
      {/* Isolated group for the cross-fade (aria.fm-2ew3). Two cards fading
          in opposite directions with normal blending never add back up to
          the page: at the midpoint each is half-transparent, so the darker
          scrim behind them shows through — a dip that read as a dark flash
          even when the two pages shared a hero. plus-lighter adds the
          premultiplied layers linearly (a*new + (1-a)*old, exactly what CSS
          view transitions do), and the isolation keeps that addition among
          the cards only, composited normally over the hero. The blend is on
          only while a slide runs; at rest one card is at 1 and the rest at
          0, where normal and plus-lighter render identically. */}
      <div
        className="absolute inset-0"
        style={{ isolation: "isolate", zIndex: 1, pointerEvents: "none" }}
      >
        {cards.map((card, i) => {
          const isFront = i === frontIdx;
          // entering starts nudged in from the right and flips to active (→ 0)
          // next frame; exiting nudges back out to the right. A settled card
          // (front or covered) sits at 0.
          const tx =
            card.status === "entering" || card.status === "exiting"
              ? SHIFT
              : "0px";
          // Cross-fade: the front card is opaque; the entering card fades up
          // from 0 (it becomes front on the next frame), and exiting/covered
          // cards fade out so they never compete with the front one. The card
          // directly under an entering one holds at 1 until the entering card
          // flips to active, so both fades run on the same frame with the same
          // curve and their opacities always sum to 1 — the plus-lighter group
          // below relies on that (aria.fm-2ew3).
          const underEntering =
            !isFront &&
            card.status !== "exiting" &&
            cards[frontIdx]?.status === "entering" &&
            i === frontIdx - 1;
          const opacity =
            card.status === "entering" ? 0 : isFront || underEntering ? 1 : 0;

          return (
            <div
              key={card.key}
              // No bg here: the HeroBackdropLayer behind the stack is the uniform
              // opaque background (its bg-background/90 overlay reads as solid
              // dark over the app root, faint hero showing through where present).
              // Transparent cards let that single backdrop persist across
              // detail<->detail navigation instead of each card fading its own.
              // overflow-clip: the card is transformed, so it's the containing
              // block for position:fixed descendants — FrostPanel's 100vh frost
              // image among them. That image runs past the card by the bar
              // heights, and without clipping it counted as scrollable overflow
              // on the overflow-hidden region wrapper above the stack, which a
              // scrollIntoView then scrolled and nothing could scroll back
              // (aria.fm-fb7u). clip (not hidden) so the card itself doesn't
              // become a scroll container and inherit the same trap.
              className="absolute inset-0 overflow-clip"
              style={{
                transform: `translate3d(${tx}, 0, 0)`,
                opacity,
                transition,
                // Hint only during the slide; a permanent will-change keeps a
                // compositor layer promoted forever (memory + setup cost).
                willChange:
                  card.status === "entering" || card.status === "exiting"
                    ? "transform, opacity"
                    : "auto",
                pointerEvents: isFront ? "auto" : "none",
                zIndex: i + 1,
                mixBlendMode:
                  animating && !reduced ? "plus-lighter" : undefined,
              }}
              onTransitionEnd={
                card.status === "exiting"
                  ? (e) => {
                      if (e.propertyName !== "transform") return;
                      setCards((prev) =>
                        prev.filter((c) => c.key !== card.key),
                      );
                    }
                  : undefined
              }
              aria-hidden={!isFront}
            >
              <div
                className="absolute inset-0"
                // The card's scroll container — pages target it directly via
                // lib/scroll.ts instead of scrollIntoView (aria.fm-fb7u).
                data-page-scroll=""
                style={{
                  // Only the settled front card shows a scrollbar; covered/
                  // sliding cards hide it so the native thumb doesn't ride along
                  // with the translate. This toggles the bar's VISIBILITY only —
                  // scrollbar-gutter:stable below keeps the gutter (and thus the
                  // card's content width) reserved in every state, so flipping
                  // overflow auto<->hidden never reflows the page. Before the
                  // gutter was added this snap at slide-end shifted durations
                  // right and made the hero art look momentarily zoomed.
                  overflowY: isFront && !animating ? "auto" : "hidden",
                  scrollbarGutter: "stable",
                }}
              >
                {renderRoute(card.route)}
              </div>
            </div>
          );
        })}
      </div>
    </>
  );
}
