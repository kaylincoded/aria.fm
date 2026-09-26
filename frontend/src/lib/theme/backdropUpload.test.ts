import { describe, expect, it, vi } from "vitest";
import {
  ACCEPTED_TYPES,
  BackdropError,
  MAX_UPLOAD_BYTES,
  removeBackdrop,
  uploadBackdrop,
} from "./backdropUpload";

// aria.fm-tdjj. The failure paths are the point.
//
// A picker that silently does nothing when handed a 20 MB TIFF is the failure
// this project already has a rule about, and the server goes to the trouble of
// naming the rule that was broken. These assert the reason survives the trip
// to the person who has to act on it.

const file = (bytes: number, type = "image/png", name = "wall.png"): File =>
  new File([new Uint8Array(bytes)], name, { type });

const jsonRes = (status: number, body: unknown): Response =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

describe("uploadBackdrop", () => {
  it("returns what the server stored", async () => {
    const fetcher = vi.fn().mockResolvedValue(
      jsonRes(200, {
        ok: true,
        version: '"abc-123"',
        width: 2560,
        height: 1440,
        sourceWidth: 3400,
        sourceHeight: 1912,
      }),
    );
    const out = await uploadBackdrop(file(1024), fetcher as unknown as typeof fetch);
    expect(out.version).toBe('"abc-123"');
    // Carried so the picker can say "scaled from 3400x1912" rather than
    // silently shrinking someone's photo.
    expect(out.sourceWidth).toBe(3400);
    expect(out.width).toBe(2560);
  });

  it("posts multipart under the field the server reads", async () => {
    const fetcher = vi.fn().mockResolvedValue(jsonRes(200, { ok: true, version: "v" }));
    await uploadBackdrop(file(10), fetcher as unknown as typeof fetch);
    const [, init] = fetcher.mock.calls[0];
    const body = init.body as FormData;
    expect(init.method).toBe("POST");
    expect(body.get("image")).toBeInstanceOf(File);
  });

  it("refuses an oversized file without a round trip", async () => {
    // A 16 MB upload answered with "that was 16 MB" is a worse answer than an
    // instant one, and on a slow link a much worse one.
    const fetcher = vi.fn();
    await expect(
      uploadBackdrop(file(MAX_UPLOAD_BYTES + 1), fetcher as unknown as typeof fetch),
    ).rejects.toThrow(/over the 16 MB limit/);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("surfaces the server's own reason, not a generic one", async () => {
    const fetcher = vi.fn().mockResolvedValue(
      jsonRes(415, { ok: false, error: "that file is not a JPEG, PNG or GIF this build can read" }),
    );
    await expect(
      uploadBackdrop(file(10), fetcher as unknown as typeof fetch),
    ).rejects.toThrow(/not a JPEG, PNG or GIF/);
  });

  it("still says something when the body is not JSON", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response("<html>502</html>", { status: 502 }));
    await expect(
      uploadBackdrop(file(10), fetcher as unknown as typeof fetch),
    ).rejects.toThrow(/502/);
  });

  it("reports an unreachable server as such", async () => {
    const fetcher = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(
      uploadBackdrop(file(10), fetcher as unknown as typeof fetch),
    ).rejects.toThrow(/could not reach aria\.fm/);
  });

  it("refuses a 200 that did not confirm", async () => {
    // A success shape without ok/version means something answered that was
    // not this handler. Treating it as stored would show a backdrop that is
    // not there.
    const fetcher = vi.fn().mockResolvedValue(jsonRes(200, { almost: true }));
    await expect(
      uploadBackdrop(file(10), fetcher as unknown as typeof fetch),
    ).rejects.toThrow(/did not confirm/);
  });

  it("throws BackdropError, so the caller can tell it apart", async () => {
    const fetcher = vi.fn().mockResolvedValue(jsonRes(400, { error: "no image was attached" }));
    await expect(
      uploadBackdrop(file(10), fetcher as unknown as typeof fetch),
    ).rejects.toBeInstanceOf(BackdropError);
  });
});

describe("removeBackdrop", () => {
  it("sends DELETE", async () => {
    const fetcher = vi.fn().mockResolvedValue(jsonRes(200, { ok: true }));
    await removeBackdrop(fetcher as unknown as typeof fetch);
    expect(fetcher.mock.calls[0][1].method).toBe("DELETE");
  });

  it("surfaces a refusal", async () => {
    const fetcher = vi.fn().mockResolvedValue(
      jsonRes(500, { error: "could not remove the backdrop" }),
    );
    await expect(removeBackdrop(fetcher as unknown as typeof fetch)).rejects.toThrow(
      /could not remove/,
    );
  });
});

describe("the accepted types", () => {
  it("name exactly what the server can decode", () => {
    // internal/backdrop registers jpeg, png and gif. Offering the file picker
    // anything else means the rejection happens after the choice instead of
    // before it.
    expect(ACCEPTED_TYPES.split(",").sort()).toEqual([
      "image/gif",
      "image/jpeg",
      "image/png",
    ]);
  });
});
