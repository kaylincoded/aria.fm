// Putting a palette on the page (aria.fm-86ex).
//
// The swap itself is three lines. The care is in how it is animated and how
// it is undone.
//
// Not animated by interpolating the custom properties. @property-registered
// colour vars do interpolate, but every element reading one repaints for the
// whole transition, and on the library that is a few thousand rows. A View
// Transition snapshots the page once, swaps, and crossfades two bitmaps on
// the compositor — one composited fade regardless of how much is on screen.
//
// Testable without a DOM on purpose: vitest runs in the "node" environment
// here, because jsdom pulls in undici and crashes on the Node that CI's
// golang:1.26-trixie image ships (see vitest.config.ts). So the work happens
// against a StyleTarget, which CSSStyleDeclaration satisfies, and the
// document wiring is the one thin function that cannot be unit tested.

import type { ThemeToken } from "./tokens";
import { THEME_TOKENS } from "./tokens";

/** The slice of CSSStyleDeclaration this needs. */
export interface StyleTarget {
  setProperty(property: string, value: string): void;
  removeProperty(property: string): string;
}

export type ThemeTokens = Readonly<Record<ThemeToken, string>>;

/**
 * Write a palette onto a style target.
 *
 * Every token is written, every time — including any that happen to match
 * what is already there. Writing the whole set is what makes switching
 * idempotent and makes `clearTokens` the only way to get back to the
 * stylesheet's own values.
 */
export function applyTokens(target: StyleTarget, tokens: ThemeTokens): void {
  for (const token of THEME_TOKENS) {
    const value = tokens[token];
    // A theme missing a token would otherwise leave the PREVIOUS theme's
    // value in place, which reads as one colour that refuses to change.
    if (value === undefined) {
      throw new Error(`applyTokens: no value for --color-${token}`);
    }
    target.setProperty(`--color-${token}`, value);
  }
}

/**
 * Remove every override, so globals.css's own values apply again.
 *
 * This is how "aria.fm" is selected: not by applying aria.fm's palette as a
 * theme, but by taking the overrides off. The native palette is the
 * stylesheet's, and routing it through the engine would let the app's own
 * identity drift with the engine (docs/theming.md).
 */
export function clearTokens(target: StyleTarget): void {
  for (const token of THEME_TOKENS) {
    target.removeProperty(`--color-${token}`);
  }
}

/**
 * Tell the engine which way the page reads, so native controls, scrollbars
 * and form widgets follow. globals.css pins `dark`; a light theme has to say
 * so or the browser draws its own furniture for the wrong palette.
 */
export function applyColorScheme(target: StyleTarget, mode: "dark" | "light"): void {
  target.setProperty("color-scheme", mode);
}

export function clearColorScheme(target: StyleTarget): void {
  target.removeProperty("color-scheme");
}

/** What a caller wants applied: a theme's palette, or nothing (the native one). */
export type ThemeApplication =
  | { kind: "native" }
  | { kind: "tokens"; tokens: ThemeTokens; mode: "dark" | "light" };

export function applyToTarget(target: StyleTarget, what: ThemeApplication): void {
  if (what.kind === "native") {
    clearTokens(target);
    clearColorScheme(target);
    return;
  }
  applyTokens(target, what.tokens);
  applyColorScheme(target, what.mode);
}

/** The subset of Document this module drives, so callers can pass a fake. */
export interface TransitionHost {
  documentElement: { style: StyleTarget };
  startViewTransition?: (cb: () => void) => { finished: Promise<unknown> };
}

/**
 * Apply a theme, crossfading if the engine can.
 *
 * Resolves when the transition has finished, or immediately when there is
 * none. A rejected transition is swallowed: the swap itself already happened
 * inside the callback, and a failed *animation* must not look like a failed
 * theme change.
 */
export async function applyTheme(
  host: TransitionHost,
  what: ThemeApplication,
  options: { animate?: boolean } = {},
): Promise<void> {
  const animate = options.animate ?? true;
  const style = host.documentElement.style;

  if (!animate || typeof host.startViewTransition !== "function") {
    applyToTarget(style, what);
    return;
  }

  const transition = host.startViewTransition(() => {
    applyToTarget(style, what);
  });
  try {
    await transition.finished;
  } catch {
    // The page is already themed; only the crossfade was lost.
  }
}

/** True when this engine can crossfade. Chromium can; the web client may not. */
export function canCrossfade(host: TransitionHost): boolean {
  return typeof host.startViewTransition === "function";
}

/**
 * The real page as a TransitionHost.
 *
 * A cast because startViewTransition is newer than the DOM lib this project
 * compiles against; the optional member on TransitionHost is what makes the
 * feature detection honest rather than decorative.
 */
export function pageHost(): TransitionHost {
  return document as unknown as TransitionHost;
}
