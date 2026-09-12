import { describe, expect, it } from "vitest";
import { formatQueueCount } from "./queueCount";

// The badge counts what the user queued by hand. Past 99 the exact number
// stops being information and starts being a wide badge.
describe("formatQueueCount", () => {
  it("renders small counts exactly", () => {
    expect(formatQueueCount(0)).toBe("0");
    expect(formatQueueCount(1)).toBe("1");
    expect(formatQueueCount(99)).toBe("99");
  });

  it("caps at 99+", () => {
    expect(formatQueueCount(100)).toBe("99+");
    expect(formatQueueCount(1000)).toBe("99+");
  });
});
