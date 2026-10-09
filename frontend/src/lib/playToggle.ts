// The play/pause toggle's in-flight guard (aria.fm-e5ok). Overlapping
// transport calls from rapid clicks left the player in neither the requested
// state nor the one the bar showed.
//
// Latest intent wins: at most one call is in flight; clicks during it
// collapse into one remembered intent, sent afterwards only if it differs
// from what was just sent. N rapid clicks cost at most two calls and end on
// the state of the last click.

export type ToggleSend = (want: boolean) => Promise<void>;

export interface PlayToggle {
  /**
   * Ask for `want` (true = playing).
   *
   * Resolves immediately when the click was folded into a call already in
   * flight. Otherwise resolves when the call it owns has settled AND any
   * reconciling call that follows it has too — the returned promise
   * covers the whole chain, not just the first hop. Rejects with the
   * transport error when a call in that chain fails, so the caller's
   * error handling is unchanged.
   */
  request(want: boolean): Promise<void>;
  /** True while a transport call is outstanding. For tests and debug. */
  readonly inFlight: boolean;
}

export function createPlayToggle(send: ToggleSend): PlayToggle {
  let inFlight = false;
  let queued: boolean | null = null;

  async function drive(want: boolean): Promise<void> {
    inFlight = true;
    try {
      await send(want);
    } catch (e) {
      // The follow-up would almost certainly fail the same way (device gone,
      // session down), so drop the queued intent.
      queued = null;
      throw e;
    } finally {
      inFlight = false;
    }
    // Settled cleanly. If the user changed their mind while we were out,
    // reconcile with exactly one more call.
    const next = queued;
    queued = null;
    if (next !== null && next !== want) await drive(next);
  }

  return {
    request(want: boolean): Promise<void> {
      if (inFlight) {
        // Collapses any number of clicks into one remembered intent.
        queued = want;
        return Promise.resolve();
      }
      return drive(want);
    },
    get inFlight() {
      return inFlight;
    },
  };
}
