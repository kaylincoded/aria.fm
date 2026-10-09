// Putting a palette on the page (aria.fm-86ex).
//
// Animated with a View Transition, not by interpolating the custom
// properties: interpolated color vars repaint every element reading them
// (thousands of library rows) for the whole transition, while a View
// Transition crossfades two bitmaps on the compositor.
//
// Works against a StyleTarget rather than the DOM because vitest runs in the
// "node" environment (jsdom crashes on CI's Node; see vitest.config.ts).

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
 * Every token is written every time, so switching is idempotent and
 * `clearTokens` is the only way back to the stylesheet's own values.
 */
export function applyTokens(target: StyleTarget, tokens: ThemeTokens): void {
  for (const token of THEME_TOKENS) {
    const value = tokens[token];
    // A missing token would otherwise leave the previous theme's value in
    // place.
    if (value === undefined) {
      throw new Error(`applyTokens: no value for --color-${token}`);
    }
    target.setProperty(`--color-${token}`, value);
  }
}

/**
 * Remove every override, so globals.css's own values apply again.
 *
 * This is how "aria.fm" is selected: the native palette is the
 * stylesheet's, not a theme routed through the engine (docs/theming.md).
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


/**
 * The real page as a TransitionHost.
 *
 * A cast because startViewTransition is newer than the DOM lib this project
 * compiles against; TransitionHost marks it optional for feature detection.
 */
export function pageHost(): TransitionHost {
  return document as unknown as TransitionHost;
}
