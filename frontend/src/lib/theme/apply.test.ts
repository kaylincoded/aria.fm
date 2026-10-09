import { describe, expect, it } from "vitest";
import {
  applyColorScheme,
  applyTheme,
  applyToTarget,
  applyTokens,
  clearTokens,
  type StyleTarget,
  type ThemeTokens,
  type TransitionHost,
} from "./apply";
import { CATALOG } from "./catalog";
import { derive } from "./derive";
import { THEME_TOKENS } from "./tokens";

// aria.fm-86ex. No DOM: vitest runs in the "node" environment
// (vitest.config.ts), so these drive a fake StyleTarget.

function fakeTarget() {
  const props = new Map<string, string>();
  const target: StyleTarget = {
    setProperty: (k, v) => void props.set(k, v),
    removeProperty: (k) => {
      const had = props.get(k) ?? "";
      props.delete(k);
      return had;
    },
  };
  return { target, props };
}

const tokensFor = (slug: string): ThemeTokens =>
  derive(CATALOG.find((e) => e.doc.slug === slug)!.doc).tokens;

function fakeHost(withTransitions: boolean) {
  const { target, props } = fakeTarget();
  const calls: string[] = [];
  const host: TransitionHost = {
    documentElement: { style: target },
    ...(withTransitions
      ? {
          startViewTransition: (cb: () => void) => {
            calls.push("start");
            cb();
            return { finished: Promise.resolve() };
          },
        }
      : {}),
  };
  return { host, props, calls };
}

describe("applyTokens", () => {
  it("writes every token in the vocabulary", () => {
    const { target, props } = fakeTarget();
    applyTokens(target, tokensFor("nord"));
    expect(props.size).toBe(THEME_TOKENS.length);
    for (const t of THEME_TOKENS) expect(props.has(`--color-${t}`)).toBe(true);
  });

  it("refuses a palette with a hole in it", () => {
    // A partial set would leave the previous theme's value in place.
    const partial = { ...tokensFor("nord") } as Record<string, string>;
    delete partial.border;
    const { target } = fakeTarget();
    expect(() => applyTokens(target, partial as ThemeTokens)).toThrow(/--color-border/);
  });

  it("is idempotent, and switching leaves nothing of the old theme", () => {
    const { target, props } = fakeTarget();
    applyTokens(target, tokensFor("nord"));
    applyTokens(target, tokensFor("nord"));
    expect(props.size).toBe(THEME_TOKENS.length);
    applyTokens(target, tokensFor("gruvbox-dark"));
    expect(props.size).toBe(THEME_TOKENS.length);
    expect(props.get("--color-background")).toBe("#282828");
  });
});

describe("the native palette", () => {
  it("is selected by removing overrides, not by applying aria.fm as a theme", () => {
    // docs/theming.md: globals.css owns the native palette.
    const { target, props } = fakeTarget();
    applyToTarget(target, { kind: "tokens", tokens: tokensFor("dracula"), mode: "dark" });
    expect(props.size).toBeGreaterThan(0);
    applyToTarget(target, { kind: "native" });
    expect(props.size).toBe(0);
  });

  it("clears color-scheme too", () => {
    const { target, props } = fakeTarget();
    applyColorScheme(target, "light");
    expect(props.get("color-scheme")).toBe("light");
    applyToTarget(target, { kind: "native" });
    expect(props.has("color-scheme")).toBe(false);
  });

  it("leaves nothing behind after clearTokens", () => {
    const { target, props } = fakeTarget();
    applyTokens(target, tokensFor("one-dark"));
    clearTokens(target);
    expect(props.size).toBe(0);
  });
});

describe("color-scheme", () => {
  it("is set so native controls follow the palette", () => {
    // globals.css pins dark; a light theme must say otherwise or it gets dark
    // native widgets.
    const { target, props } = fakeTarget();
    applyToTarget(target, { kind: "tokens", tokens: tokensFor("nord"), mode: "light" });
    expect(props.get("color-scheme")).toBe("light");
  });
});

describe("applyTheme", () => {
  it("routes the swap through a view transition when the engine has one", async () => {
    const { host, props, calls } = fakeHost(true);
    await applyTheme(host, { kind: "tokens", tokens: tokensFor("kanagawa"), mode: "dark" });
    expect(calls).toEqual(["start"]);
    expect(props.get("--color-background")).toBe("#1f1f28");
  });

  it("still swaps when the engine has none", async () => {
    // The browser client may be anything; Electron is Chromium.
    const { host, props } = fakeHost(false);
    await applyTheme(host, { kind: "tokens", tokens: tokensFor("kanagawa"), mode: "dark" });
    expect(props.get("--color-background")).toBe("#1f1f28");
  });

  it("skips the transition when the caller asks it to", async () => {
    // Applying the saved theme at startup should not crossfade from an
    // unthemed first paint.
    const { host, calls, props } = fakeHost(true);
    await applyTheme(
      host,
      { kind: "tokens", tokens: tokensFor("everforest"), mode: "dark" },
      { animate: false },
    );
    expect(calls).toEqual([]);
    expect(props.get("--color-background")).toBe("#2d353b");
  });

  it("keeps the theme when the crossfade itself fails", async () => {
    // A failed animation must not look like a failed theme change; the swap
    // already happened inside the callback.
    const { target, props } = fakeTarget();
    const host: TransitionHost = {
      documentElement: { style: target },
      startViewTransition: (cb) => {
        cb();
        return { finished: Promise.reject(new Error("interrupted")) };
      },
    };
    await expect(
      applyTheme(host, { kind: "tokens", tokens: tokensFor("nord"), mode: "dark" }),
    ).resolves.toBeUndefined();
    expect(props.get("--color-background")).toBe("#2e3440");
  });

  it("applies every catalog theme without throwing", async () => {
    for (const e of CATALOG) {
      const { host, props } = fakeHost(true);
      await applyTheme(host, {
        kind: "tokens",
        tokens: derive(e.doc).tokens,
        mode: e.doc.mode,
      });
      expect(props.get("--color-background"), e.doc.name).toBe(e.doc.anchors!.background);
    }
  });
});
