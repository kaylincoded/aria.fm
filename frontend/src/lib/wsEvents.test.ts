import { describe, expect, it } from "vitest";

import { parseFrame } from "./wsEvents";

// aria.fm-m9p. The socket is same-origin and the server is ours, so this is
// not about a hostile peer. It is about not handing arbitrary parsed JSON to a
// dispatcher keyed on a string the frame itself supplies: before this, any
// object with a truthy `event` reached handlers, and a non-string topic failed
// somewhere downstream instead of here.
describe("parseFrame", () => {
  it("accepts a well-formed frame", () => {
    expect(parseFrame(JSON.stringify({ event: "playback:state", data: { is_playing: true } })))
      .toEqual({ event: "playback:state", data: { is_playing: true } });
  });

  it("accepts a frame with no data", () => {
    expect(parseFrame(JSON.stringify({ event: "radio:stopped" })))
      .toEqual({ event: "radio:stopped", data: undefined });
  });

  // data is deliberately unvalidated: every topic has its own shape, and a
  // schema here would be a second copy of pkg/types that drifts. The topic is
  // the part this function is responsible for.
  it("passes data through whatever it is", () => {
    for (const data of [null, 0, "", [1, 2], { nested: { deep: true } }]) {
      expect(parseFrame(JSON.stringify({ event: "e", data }))?.data).toEqual(data);
    }
  });

  it.each([
    ["not JSON at all", "}{"],
    ["a JSON scalar", "42"],
    ["a JSON string", '"just a string"'],
    ["null", "null"],
    ["an array", "[1,2,3]"],
    ["no event field", JSON.stringify({ data: 1 })],
    ["an empty event", JSON.stringify({ event: "", data: 1 })],
    ["a numeric event", JSON.stringify({ event: 123, data: 1 })],
    ["an object event", JSON.stringify({ event: { topic: "x" }, data: 1 })],
    ["a null event", JSON.stringify({ event: null })],
  ])("rejects %s", (_name, raw) => {
    expect(parseFrame(raw)).toBeNull();
  });

  // The socket hands us whatever the browser gives it; a Blob or ArrayBuffer
  // frame must be refused rather than stringified into nonsense.
  it.each([
    ["a number", 42],
    ["undefined", undefined],
    ["an object", { event: "already-parsed" }],
  ])("rejects %s from the socket", (_name, raw) => {
    expect(parseFrame(raw)).toBeNull();
  });
});
