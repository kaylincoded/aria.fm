// The play/pause toggle's in-flight guard (aria.fm-e5ok).
//
// The bug this exists to stop: the toggle used to flip optimistic state
// and fire Pause()/Resume() fire-and-forget on every click, with nothing
// gating a second click while the first was still out. Clicking
// pause/play/pause quickly put three overlapping transport calls on the
// wire — three local spirc resumes inside four seconds in the capture,
// then two Web API plays queued behind 404s that blocked 3.2s each. The
// player ended up in neither the state the user asked for nor the one the
// bar showed.
//
// Suppressing the fallout was already a known workaround: runQuiet drops
// Spotify's 403 "Restriction violated", which its own comment attributes
// to "rapid toggle clicks". That hid the toast, not the races.
//
// The rule here is latest-intent-wins. At most one transport call is in
// flight at a time; clicks that arrive during one are collapsed into a
// single remembered intent, and when the call settles the controller
// sends one more only if the user now wants something different from what
// was just sent. So N rapid clicks cost at most two calls and always end
// on the state of the last click.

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
      // A failed transport call means the follow-up would almost
      // certainly fail the same way — the device is gone, or the session
      // is down. Drop the queued intent rather than sending a second
      // doomed call into the same 3-second timeout.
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
