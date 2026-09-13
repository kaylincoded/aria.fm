import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const calls: Array<[string, unknown[]]> = [];
vi.mock("./rpc", () => ({
  rpc: (name: string, args: unknown[]) => {
    calls.push([name, args]);
    return Promise.resolve(null);
  },
}));

// aria.fm-m9p: console.info was piped to the backend in every build. warn,
// error and the unhandled-* listeners stay on everywhere — those are what a
// user's log needs when something went wrong — but info is chatter with no
// value after the fact.
describe("installDevLog", () => {
  const original = { warn: console.warn, error: console.error, info: console.info };

  // installDevLog registers two window listeners. It needs nothing else from a
  // DOM, so a two-line stub keeps this file on the node environment rather
  // than pulling in jsdom — which, per vitest.config.ts, drags in undici and
  // crashes on the Node in CI's container. The stub is the smaller and more
  // honest of the two: this test is about console piping, not about a DOM.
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

  // Both builds explicitly. The first version of this test ran only under
  // vitest's default DEV=true and still called itself "regardless of build" —
  // gating warn on DEV survived it untouched.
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

  // The unhandled-* listeners are the whole reason this bridge exists in a
  // packaged build: they catch what the user cannot see at all.
  it("registers the unhandled error listeners in every build", async () => {
    vi.stubEnv("DEV", false);
    await install();
    expect(listeners.map(([name]) => name)).toEqual(["error", "unhandledrejection"]);
    vi.unstubAllEnvs();
  });
});
