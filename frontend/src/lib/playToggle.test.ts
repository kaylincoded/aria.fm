import { describe, expect, it } from "vitest";
import { createPlayToggle } from "./playToggle";

// A send() whose promises resolve only when the test says so, which is the
// whole point: the bug only exists in the window while a call is out.
function deferredSend() {
  const sent: boolean[] = [];
  const settle: Array<{ resolve: () => void; reject: (e: unknown) => void }> = [];
  const send = (want: boolean) =>
    new Promise<void>((resolve, reject) => {
      sent.push(want);
      settle.push({ resolve, reject });
    });
  return { sent, settle, send };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("createPlayToggle", () => {
  it("sends the first request immediately", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const p = t.request(true);
    expect(sent).toEqual([true]);
    expect(t.inFlight).toBe(true);

    settle[0].resolve();
    await p;
    expect(t.inFlight).toBe(false);
  });

  // aria.fm-e5ok: the three-resumes-in-four-seconds shape from the capture.
  it("does not stack calls while one is in flight", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(true);
    await t.request(false);
    await t.request(true);
    await t.request(false);

    expect(sent).toEqual([true]);

    settle[0].resolve();
    await tick();

    // One reconciling call for the last intent, not one per click.
    expect(sent).toEqual([true, false]);

    settle[1].resolve();
    await first;
  });

  it("ends on the state of the last click", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(false);
    await t.request(true);
    await t.request(false);
    await t.request(true); // last word: playing

    settle[0].resolve();
    await tick();

    expect(sent).toEqual([false, true]);
    expect(sent[sent.length - 1]).toBe(true);

    settle[1].resolve();
    await first;
  });

  it("sends nothing more when the clicks cancel out", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(true);
    await t.request(false);
    await t.request(true); // back to what is already being sent

    settle[0].resolve();
    await first;
    await tick();

    expect(sent).toEqual([true]);
  });

  it("drops the queued intent when the in-flight call fails", async () => {
    // A 404 "Device not found" means the follow-up would fail the same
    // way; the capture had two of them blocking 3.2s each.
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(true);
    await t.request(false);

    settle[0].reject(new Error("spotify 404: Device not found"));
    await expect(first).rejects.toThrow("Device not found");
    await tick();

    expect(sent).toEqual([true]);
    expect(t.inFlight).toBe(false);
  });

  it("propagates the error so the caller can still toast it", async () => {
    const { settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const p = t.request(true);
    settle[0].reject(new Error("boom"));
    await expect(p).rejects.toThrow("boom");
  });

  it("accepts new requests after a failure", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(true);
    settle[0].reject(new Error("boom"));
    await expect(first).rejects.toThrow();

    const second = t.request(false);
    expect(sent).toEqual([true, false]);
    settle[1].resolve();
    await second;
  });

  it("is sequential across a long burst", async () => {
    const { sent, settle, send } = deferredSend();
    const t = createPlayToggle(send);

    const first = t.request(true);
    for (let i = 0; i < 20; i++) await t.request(i % 2 === 0);

    settle[0].resolve();
    await tick();
    // 21 clicks, at most 2 calls — never more than one outstanding.
    expect(sent.length).toBeLessThanOrEqual(2);

    settle[1]?.resolve();
    await first;
  });
});
