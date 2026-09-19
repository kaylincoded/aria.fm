import { describe, expect, it } from "vitest";

import {
  UNVOUCHED_TIME,
  fmtAge,
  progressReading,
  progressTitle,
  reachAgeMs,
  reachBannerLabel,
  stripIsUnambiguous,
  stripKind,
  transportMode,
  type ReachStatePayload,
} from "./reachability";
import { fmtTime } from "./format";
import type { SessionStatePayload } from "../types/ui";

// aria.fm-a8t's acceptance test is "pull the network cable mid-playback ->
// banner appears within ~15s", and it sat unproven for four months because
// nothing automated could tell the difference between a healthy app and an
// app that had not noticed. The live half of that is a cable and a lock. This
// is the half that runs on every commit.

const session = (state: SessionStatePayload["state"]): SessionStatePayload => ({
  state,
  attempt: 0,
  max_attempts: 4,
  next_retry_in_ms: 0,
});

const reach = (
  state: ReachStatePayload["state"],
  lastOK = 0,
): ReachStatePayload => ({
  state,
  last_ok_unix_ms: lastOK,
  failures: state === "lost" ? 3 : 0,
  last_error: state === "lost" ? "context deadline exceeded" : "",
});

const NONE = { connecting: false, reconnecting: false };
const BOTH = { connecting: true, reconnecting: true };

describe("stripKind", () => {
  it("raises the unreachable strip on a live session that cannot reach Spotify", () => {
    // THE WHOLE BUG, in one assertion. This is every one of runs 1-3: the
    // librespot session reported `connected` for the entire outage, so the
    // old banner had nothing to render and rendered nothing.
    expect(stripKind(session("connected"), reach("lost", 1), NONE)).toBe(
      "unreachable",
    );
  });

  it("shows nothing when both axes are healthy", () => {
    expect(stripKind(session("connected"), reach("ok", 1), BOTH)).toBe(null);
  });

  it("shows nothing when reachability is merely unobserved", () => {
    // `unknown` is not `lost`. An app that is not polling has no evidence,
    // and a banner raised on no evidence is the mirror image of this bug.
    expect(stripKind(session("connected"), reach("unknown"), NONE)).toBe(null);
    expect(stripKind(session("idle"), null, NONE)).toBe(null);
  });

  it("does not delay the unreachable strip", () => {
    // Not a style choice. The backend already spent 10s deciding, and the
    // ticket's budget is ~15s from the cable; a reveal delay on top of that
    // would miss it. `revealed` is all-false here and the strip still shows.
    expect(stripKind(session("connected"), reach("lost", 1), NONE)).toBe(
      "unreachable",
    );
  });

  it("keeps the session's own delays", () => {
    expect(stripKind(session("connecting"), null, NONE)).toBe(null);
    expect(stripKind(session("connecting"), null, BOTH)).toBe("connecting");
    expect(stripKind(session("reconnecting"), null, NONE)).toBe(null);
    expect(stripKind(session("reconnecting"), null, BOTH)).toBe("reconnecting");
  });

  it("lets a terminal disconnect outrank everything, undelayed", () => {
    expect(stripKind(session("disconnected"), reach("lost", 1), NONE)).toBe(
      "disconnected",
    );
  });

  it("never claims a dropped session when the session is fine", () => {
    // The constraint in one test: a Web API outage with a live librespot
    // session must not render as a reconnect.
    const kind = stripKind(session("connected"), reach("lost", 1), BOTH);
    expect(kind).not.toBe("reconnecting");
    expect(kind).not.toBe("disconnected");
    expect(kind).not.toBe("connecting");
  });
});

describe("stripIsUnambiguous", () => {
  it("holds for every state the backend can actually produce", () => {
    expect(stripIsUnambiguous("connected", "lost")).toBe(true);
    expect(stripIsUnambiguous("connected", "ok")).toBe(true);
    expect(stripIsUnambiguous("reconnecting", "unknown")).toBe(true);
    expect(stripIsUnambiguous("idle", "unknown")).toBe(true);
  });

  it("flags the combination that would mean the two axes had drifted", () => {
    // The backend stops polling when the session leaves `connected`, so a
    // `lost` reading beside a `reconnecting` session cannot happen — and if
    // it ever starts happening, one event is being reported twice.
    expect(stripIsUnambiguous("reconnecting", "lost")).toBe(false);
    expect(stripIsUnambiguous("idle", "lost")).toBe(false);
  });
});

describe("the sentence on the strip", () => {
  it("names the condition without claiming a dropped session", () => {
    const label = reachBannerLabel(42_000);
    expect(label).toBe("Can't reach Spotify — retrying. Last response 42s ago.");
    // The observation harness classifies by matching the rendered line, and
    // the session strips it already matches are "(re)connecting to spotify"
    // and "disconnected from spotify". This must not collide with either, or
    // a run would record the wrong kind.
    expect(label).not.toMatch(/(re)?connecting to spotify/i);
    expect(label).not.toMatch(/disconnected from spotify/i);
    expect(label).toMatch(/can't reach spotify/i);
  });

  it("stays honest before Spotify has ever answered", () => {
    expect(reachBannerLabel(null)).toBe("Can't reach Spotify — retrying.");
  });

  it("ages through the long outages that were actually measured", () => {
    // Run 3 was fifteen minutes of total blackout.
    expect(reachBannerLabel(900_000)).toContain("15m ago");
    // Run 1's session did not report itself down until 357.7s.
    expect(reachBannerLabel(357_700)).toContain("5m 57s ago");
  });
});

describe("fmtAge", () => {
  it.each([
    [0, "0s"],
    [999, "0s"],
    [1_000, "1s"],
    [59_999, "59s"],
    [60_000, "1m"],
    [61_000, "1m 1s"],
    [530_800, "8m 50s"],
  ])("%ims -> %s", (ms, want) => {
    expect(fmtAge(ms)).toBe(want);
  });
});

describe("reachAgeMs", () => {
  it("ages the timestamp against the caller's clock, not the sender's", () => {
    // The point of shipping an instant: this stays right as the outage goes
    // on, with no further frames. Run 3 produced none for fifteen minutes.
    const r = reach("lost", 1_000_000);
    expect(reachAgeMs(r, 1_010_000)).toBe(10_000);
    expect(reachAgeMs(r, 1_900_000)).toBe(900_000);
  });

  it("is null when Spotify has never answered", () => {
    expect(reachAgeMs(reach("lost", 0), 1_000_000)).toBe(null);
    expect(reachAgeMs(null, 1_000_000)).toBe(null);
  });

  it("never goes negative on a clock that disagrees", () => {
    expect(reachAgeMs(reach("lost", 2_000_000), 1_000_000)).toBe(0);
  });
});

describe("transportMode", () => {
  it("is stale when the backend is up and Spotify is not reachable", () => {
    expect(transportMode(false, false, true)).toBe("stale");
  });

  it("is live when everything is fine", () => {
    expect(transportMode(false, false, false)).toBe("live");
  });

  it("lets a dead backend subsume a Spotify outage", () => {
    // If the process is gone, its last word about Spotify is as stale as
    // everything else it said.
    expect(transportMode(true, false, true)).toBe("down");
    expect(transportMode(true, true, true)).toBe("down");
  });

  it("keeps carried ahead of stale", () => {
    expect(transportMode(false, true, true)).toBe("carried");
  });
});

describe("progressReading", () => {
  it("withholds the position during an outage and keeps it under another name", () => {
    // THE FROZEN TRANSPORT READING. The screenshot in
    // docs/verification/aria.fm-a8t.md has the now-playing bar sitting on
    // 0:04 of 8:01 while the network was gone, presented exactly as if it
    // were current.
    const r = progressReading(4_000, "stale");
    expect(r.ms).toBe(null);
    expect(r.vouched).toBe(false);
    expect(r.lastKnownMs).toBe(4_000);
  });

  it("vouches for the position in every other mode", () => {
    for (const mode of ["live", "down", "carried"] as const) {
      const r = progressReading(154_396, mode);
      expect(r.ms).toBe(154_396);
      expect(r.vouched).toBe(true);
    }
  });

  it("renders the withheld reading as something no one can read as a time", () => {
    expect(UNVOUCHED_TIME).not.toMatch(/\d/);
  });
});

describe("progressTitle", () => {
  it("names the last confirmed position rather than hiding it", () => {
    // tebo's 150s run: the bar showed 2 seconds while the track was really
    // 2m34s in. The honest version of that screen says both numbers.
    expect(progressTitle(2_000, 152_000, fmtTime)).toBe(
      "Position unconfirmed for 2m 32s — last known 0:02",
    );
  });

  it("copes with never having had a confirmation", () => {
    expect(progressTitle(0, null, fmtTime)).toBe(
      "Position unconfirmed — last known 0:00",
    );
  });
});
