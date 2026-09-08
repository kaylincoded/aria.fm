import { useEffect, useState } from "react";
import * as backend from "./backend";
import { Events } from "./events";
import type { Queue } from "../types/spotify";

// How many tracks are waiting — Spotify's own queue plus anything parked
// while there's no session (aria.fm-bq4w); the backend merges both before it
// emits, so this is one number with one meaning.
//
// Lives outside the player bar because the count belongs to the queue, not to
// a particular bar: the same badge shows on the idle strip and on the full
// transport, and neither should own the subscription.
export function useQueueCount(): number {
  const [count, setCount] = useState(0);
  useEffect(() => {
    let alive = true;
    // One read at mount so a queue built in an earlier run shows up before
    // the first queue:state event (which only fires on a change).
    backend
      .GetQueue()
      .then((q) => {
        if (alive) setCount(q?.queue.length ?? 0);
      })
      .catch(() => {});
    const off = Events.On("queue:state", (ev) => {
      const q = ev.data as Queue | null;
      setCount(q?.queue.length ?? 0);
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
