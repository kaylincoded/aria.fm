import { describe, expect, it } from "vitest";
import { fmtTime, formatError } from "./format";

describe("fmtTime", () => {
  it("renders m:ss with a zero-padded seconds field", () => {
    expect(fmtTime(0)).toBe("0:00");
    expect(fmtTime(9_000)).toBe("0:09");
    expect(fmtTime(61_000)).toBe("1:01");
    expect(fmtTime(600_000)).toBe("10:00");
  });

  it("floors rather than rounds, so a track never reads as finished early", () => {
    expect(fmtTime(1_999)).toBe("0:01");
    expect(fmtTime(59_999)).toBe("0:59");
  });

  it("clamps negatives to zero instead of rendering '-1:-1'", () => {
    expect(fmtTime(-5_000)).toBe("0:00");
  });

  it("does not cap at an hour — it keeps counting minutes", () => {
    expect(fmtTime(3_600_000)).toBe("60:00");
  });
});

describe("formatError", () => {
  // rpc() attaches the server's discriminators as `cause`; these shapes are
  // the contract between lib/rpc.ts and this function.
  const withCause = (cause: Record<string, unknown>) =>
    Object.assign(new Error("boom"), { cause });

  it("prefers the backend code over the HTTP status", () => {
    // A 404 means "no such thing" on content and "your device dropped off
    // Spotify" on the player. The code disambiguates; the status cannot.
    const msg = formatError(withCause({ code: "device_not_found", status: 404 }));
    expect(msg).not.toMatch(/404/);
    expect(msg.length).toBeGreaterThan(0);
  });

  it("says something for a 5xx without leaking JSON", () => {
    const msg = formatError(withCause({ status: 503 }));
    expect(msg).not.toMatch(/[{}]/);
    expect(msg).not.toMatch(/"status"/);
  });

  it("falls back to the raw message when there is no cause", () => {
    expect(formatError(new Error("plain failure"))).toContain("plain failure");
  });

  it("never renders undefined or [object Object]", () => {
    for (const input of [undefined, null, {}, 42, "a string", new Error("")]) {
      const msg = formatError(input);
      expect(msg).not.toMatch(/undefined|\[object Object\]/);
    }
  });
});
