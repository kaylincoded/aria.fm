import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const calls: Array<[string, unknown[]]> = [];
vi.mock("./rpc", () => ({
  rpc: (name: string, args: unknown[]) => {
    calls.push([name, args]);
    return Promise.resolve(null);
  },
}));

// aria.fm-m9p: warn, error and the unhandled-* listeners pipe to the backend
// in every build; info only in dev.
describe("installDevLog", () => {
  const original = { warn: console.warn, error: console.error, info: console.info };

  // installDevLog only registers two window listeners, so a stub keeps this
  // file off jsdom, which crashes on the Node in CI's container (see
  // vitest.config.ts).
  const listeners: Array<[string, unknown]> = [];
  beforeEach(() => {
    calls.length = 0;
    listeners.length = 0;
    vi.stubGlobal("window", {
      addEventListener: (name: string, fn: unknown) => listeners.push([name, fn]),
    });
    vi.resetModules();
  });

  afterEach(() => {
    console.warn = original.warn;
    console.error = original.error;
    console.info = original.info;
    vi.unstubAllGlobals();
  });

  async function install() {
    const { installDevLog } = await import("./devlog");
    installDevLog();
  }

  // Both builds explicitly: vitest defaults to DEV=true, which would hide a
  // DEV gate on warn.
  it.each([true, false])("pipes warn and error with DEV=%s", async (dev) => {
    vi.stubEnv("DEV", dev);
    await install();
    console.warn("a warning");
    console.error("an error");
    await Promise.resolve();
    const levels = calls.filter(([n]) => n === "LogFrontend").map(([, a]) => a[0]);
    expect(levels).toContain("warn");
    expect(levels).toContain("error");
    vi.unstubAllEnvs();
  });

  it("pipes info in a dev build", async () => {
    vi.stubEnv("DEV", true);
    await install();
    console.info("chatter");
    await Promise.resolve();
    expect(calls.map(([, a]) => a[0])).toContain("info");
    vi.unstubAllEnvs();
  });

  it("does not pipe info in a production build", async () => {
    vi.stubEnv("DEV", false);
    await install();
    console.info("chatter");
    await Promise.resolve();
    expect(calls.map(([, a]) => a[0])).not.toContain("info");
    vi.unstubAllEnvs();
  });

  // The original console method must still fire either way: gating the pipe
  // must not gate the developer's own console.
  it("always calls through to the real console.info", async () => {
    vi.stubEnv("DEV", false);
    const spy = vi.fn();
    console.info = spy;
    await install();
    console.info("chatter");
    expect(spy).toHaveBeenCalledWith("chatter");
    vi.unstubAllEnvs();
  });

  // The unhandled-* listeners catch what a packaged build's user cannot see.
  it("registers the unhandled error listeners in every build", async () => {
    vi.stubEnv("DEV", false);
    await install();
    expect(listeners.map(([name]) => name)).toEqual(["error", "unhandledrejection"]);
    vi.unstubAllEnvs();
  });
});
