import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("./backend", () => ({}));

import { setSaved, subscribe } from "./librarySet";

describe("librarySet listeners", () => {
  const offs: Array<() => void> = [];
  afterEach(() => {
    offs.splice(0).forEach((off) => off());
    vi.restoreAllMocks();
  });

  it("logs a throwing listener and still notifies the rest", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const boom = new Error("boom");
    const after = vi.fn();
    offs.push(
      subscribe(() => {
        throw boom;
      }),
    );
    offs.push(subscribe(after));

    setSaved("track", "t1", true);

    expect(after).toHaveBeenCalledTimes(1);
    expect(error).toHaveBeenCalledWith("librarySet listener threw:", boom);
  });
});
