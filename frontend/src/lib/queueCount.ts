import { useEffect, useState } from "react";
import * as backend from "./backend";
import { Events } from "./events";
import type { Queue } from "../types/spotify";
import { logRejection } from "./logRejection";

// How many tracks the user has queued by hand and not yet heard, including
// any parked while there was no session (aria.fm-bq4w).
//
// Deliberately not the queue length: the rest of an album or autoplay picks
// are not something the user put there. Lives outside the player bar because
// the same badge shows on the idle strip and the full transport.
export function useQueueCount(): number {
  const [count, setCount] = useState(0);
  useEffect(() => {
    let alive = true;
    // One read at mount so a queue built in an earlier run shows up before
    // the first queue:state event (which only fires on a change).
    backend
      .GetQueue()
      .then((q) => {
        if (alive) setCount(q?.queued ?? 0);
      })
      .catch(logRejection("GetQueue"));
    const off = Events.On("queue:state", (ev) => {
      const q = ev.data as Queue | null;
      setCount(q?.queued ?? 0);
    });
    return () => {
      alive = false;
      off();
    };
  }, []);
  return count;
}

// Past 99 the exact number stops being information and starts being a wide
// badge, so it caps.
export function formatQueueCount(n: number): string {
  return n > 99 ? "99+" : String(n);
}
