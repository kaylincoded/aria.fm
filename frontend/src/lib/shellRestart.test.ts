import { afterEach, describe, expect, it, vi } from "vitest";

import { canRestart, restartShell } from "./shellRestart";

// aria.fm-qcdr. The macOS update swaps the whole .app underneath the running
// process, so the restart is not cosmetic — without it the update is installed
// and not in effect, which is indistinguishable to the user from an update
// that did not happen.

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("canRestart", () => {
  it("is false in a browser, where there is no shell", () => {
    vi.stubGlobal("window", {});
    expect(canRestart()).toBe(false);
  });

  it("is false when the shell exists but predates this capability", () => {
    // An older shell with the zoom bridge and no restart. Treating any
    // ariaShell as restartable would offer a button that does nothing.
    vi.stubGlobal("window", { ariaShell: { setZoom: () => Promise.resolve() } });
    expect(canRestart()).toBe(false);
  });

  it("is true when the shell exposes restart", () => {
    vi.stubGlobal("window", { ariaShell: { restart: () => Promise.resolve(true) } });
    expect(canRestart()).toBe(true);
  });
});

describe("restartShell", () => {
  it("calls through to the shell", async () => {
    const restart = vi.fn().mockResolvedValue(true);
    vi.stubGlobal("window", { ariaShell: { restart } });
    await expect(restartShell()).resolves.toBe(true);
    expect(restart).toHaveBeenCalledOnce();
  });

  // Returning false rather than throwing is what lets the caller fall back to
  // "restart aria.fm to finish" instead of showing an error for something the
  // user can simply do themselves.
  it("reports false when there is no shell to ask", async () => {
    vi.stubGlobal("window", {});
    await expect(restartShell()).resolves.toBe(false);
  });

  it("reports false when the shell throws", async () => {
    vi.stubGlobal("window", {
      ariaShell: { restart: () => Promise.reject(new Error("ipc gone")) },
    });
    await expect(restartShell()).resolves.toBe(false);
  });
});
