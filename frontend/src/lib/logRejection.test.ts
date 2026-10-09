import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { logRejection, resetLogRejectionForTest } from "./logRejection";

describe("logRejection", () => {
  let warn: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    vi.useFakeTimers();
    resetLogRejectionForTest();
    warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  afterEach(() => {
    warn.mockRestore();
    vi.useRealTimers();
  });

  it("warns with the label and the error message", () => {
    logRejection("GetCacheStats")(new Error("socket closed"));
    expect(warn).toHaveBeenCalledWith("GetCacheStats failed:", "socket closed");
  });

  it("passes non-Error rejections through unchanged", () => {
    logRejection("GetQueue")({ code: 503 });
    expect(warn).toHaveBeenCalledWith("GetQueue failed:", { code: 503 });
  });

  it("mutes repeats of one label for a minute, then logs again", () => {
    const h = logRejection("GetReachState");
    h(new Error("a"));
    h(new Error("b"));
    expect(warn).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(60_000);
    h(new Error("c"));
    expect(warn).toHaveBeenCalledTimes(2);
  });

  it("does not let one label mute another", () => {
    logRejection("IsSignedIn")(new Error("x"));
    logRejection("GetSessionState")(new Error("y"));
    expect(warn).toHaveBeenCalledTimes(2);
  });
});
