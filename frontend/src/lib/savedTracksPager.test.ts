import { describe, expect, it } from "vitest";
import { createSavedTracksPager } from "./savedTracksPager";
import type { SavedTrack, SavedTracksPage, Track } from "../types/spotify";

function saved(id: string): SavedTrack {
  return { added_at: "", track: { id, uri: `spotify:track:${id}` } as Track };
}

const ids = (items: SavedTrack[]) => items.map((it) => it.track.id);

// A Liked Songs server the test controls: fetches stay pending until the test
// settles them, because the paging bugs all live in the window while one is out.
function fakeServer() {
  const calls: Array<{ limit: number; offset: number }> = [];
  const pending: Array<{
    resolve: (p: SavedTracksPage) => void;
    reject: (e: unknown) => void;
  }> = [];
  const fetchPage = (limit: number, offset: number) =>
    new Promise<SavedTracksPage>((resolve, reject) => {
      calls.push({ limit, offset });
      pending.push({ resolve, reject });
    });
  const page = (items: SavedTrack[], total: number, offset = 0): SavedTracksPage => ({
    items,
    total,
    limit: items.length,
    offset,
  });
  return { calls, pending, fetchPage, page };
}

describe("createSavedTracksPager", () => {
  it("loads the first page and reports its total", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });

    const load = pager.loadMore();
    expect(server.calls).toEqual([{ limit: 2, offset: 0 }]);
    expect(pager.getState().status).toBe("loading");

    server.pending[0].resolve(server.page([saved("a"), saved("b")], 5));
    await load;

    const s = pager.getState();
    expect(ids(s.items)).toEqual(["a", "b"]);
    expect(s.total).toBe(5);
    expect(s.status).toBe("loaded");
  });

  it("ignores loadMore while a page is already in flight", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });

    const first = pager.loadMore();
    await pager.loadMore();
    expect(server.calls).toHaveLength(1);

    server.pending[0].resolve(server.page([saved("a"), saved("b")], 5));
    await first;
    pager.loadMore();
    expect(server.calls).toEqual([
      { limit: 2, offset: 0 },
      { limit: 2, offset: 2 },
    ]);
  });

  it("stops fetching once the whole collection is loaded", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });

    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b")], 2));
    await load;

    await pager.loadMore();
    expect(server.calls).toHaveLength(1);
    expect(pager.getState().status).toBe("loaded");
  });

  // aria.fm-tvt: a save shifts the newest-first list down one, so the next
  // offset-paged fetch re-returns the boundary track already on screen.
  it("does not duplicate a boundary track the next page re-returns", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });

    const first = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b")], 6));
    await first;
    const second = pager.loadMore();
    server.pending[1].resolve(server.page([saved("b"), saved("c")], 6, 2));
    await second;

    expect(ids(pager.getState().items)).toEqual(["a", "b", "c"]);
    pager.loadMore();
    expect(server.calls[2]).toEqual({ limit: 2, offset: 4 });
  });

  // A cold-start fetch can race session bring-up and fail. That must read as
  // "failed" (retry affordance), not "no saved tracks", and a retry recovers.
  it("reports a failed first load and recovers on retry", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });

    const first = pager.loadMore();
    server.pending[0].reject(new Error("token not ready"));
    await first;
    expect(pager.getState()).toMatchObject({ items: [], status: "failed" });

    const retry = pager.loadMore();
    expect(server.calls[1]).toEqual({ limit: 2, offset: 0 });
    server.pending[1].resolve(server.page([saved("a")], 1));
    await retry;
    expect(pager.getState()).toMatchObject({ total: 1, status: "loaded" });
  });

  it("tells the caller whether a failure hit the first load or a later page", async () => {
    const server = fakeServer();
    const errors: boolean[] = [];
    const pager = createSavedTracksPager(server.fetchPage, {
      pageSize: 2,
      onError: (_e, { initial }) => errors.push(initial),
    });

    let load = pager.loadMore();
    server.pending[0].reject(new Error("cold start"));
    await load;
    load = pager.loadMore();
    server.pending[1].resolve(server.page([saved("a"), saved("b")], 4));
    await load;
    load = pager.loadMore();
    server.pending[2].reject(new Error("rate limited"));
    await load;

    expect(errors).toEqual([true, false]);
    expect(ids(pager.getState().items)).toEqual(["a", "b"]);
  });

  // Tracks saved while the Library was hidden land at the top of the
  // newest-first list. Virtuoso keys its cache by logical index, so the
  // prepend must lower firstItemIndex by the same count (aria.fm-tvt).
  it("merges newly saved tracks in at the top on refresh", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 3 });
    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b"), saved("c")], 5));
    await load;
    const before = pager.getState().firstItemIndex;

    const refresh = pager.refreshTop();
    expect(server.calls[1]).toEqual({ limit: 3, offset: 0 });
    server.pending[1].resolve(server.page([saved("n1"), saved("n2"), saved("a")], 7));
    await refresh;

    const s = pager.getState();
    expect(ids(s.items)).toEqual(["n1", "n2", "a", "b", "c"]);
    expect(s.firstItemIndex).toBe(before - 2);
    expect(s.total).toBe(7);
  });

  it("leaves the list alone when a background refresh fails", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });
    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b")], 4));
    await load;
    const before = pager.getState();

    const refresh = pager.refreshTop();
    server.pending[1].reject(new Error("offline"));
    await refresh;

    expect(pager.getState()).toEqual(before);
  });

  it("drops unsaved rows and keeps the total in step", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 3 });
    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b"), saved("c")], 9));
    await load;

    const unsaved = new Set(["b"]);
    pager.removeUnsaved((id) => !unsaved.has(id));

    const s = pager.getState();
    expect(ids(s.items)).toEqual(["a", "c"]);
    expect(s.total).toBe(8);
  });

  // Unsaving a loaded track removes it server-side too, so everything after
  // it moves up one position. Fetching the next page at the old offset would
  // silently skip the track that slid into the gap.
  it("does not skip a track after an unsave", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 3 });
    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b"), saved("c")], 6));
    await load;

    pager.removeUnsaved((id) => id !== "b");
    pager.loadMore();

    // Server is now a, c, d, e, f: "d" sits at offset 2, not 3.
    expect(server.calls[1]).toEqual({ limit: 3, offset: 2 });
  });

  it("notifies subscribers on every state change until they unsubscribe", async () => {
    const server = fakeServer();
    const pager = createSavedTracksPager(server.fetchPage, { pageSize: 2 });
    const seen: string[] = [];
    const unsubscribe = pager.subscribe(() => seen.push(pager.getState().status));

    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b")], 4));
    await load;
    pager.removeUnsaved((id) => id !== "a");
    unsubscribe();
    pager.removeUnsaved(() => false);

    expect(seen).toEqual(["loading", "loaded", "loaded"]);
  });

  // Every track /v1/me/tracks returns is by definition saved; the page seeds
  // the saved-state cache from this so row menus label the toggle correctly.
  it("reports every fetched page, including background refreshes", async () => {
    const server = fakeServer();
    const reported: string[][] = [];
    const pager = createSavedTracksPager(server.fetchPage, {
      pageSize: 2,
      onPage: (items) => reported.push(ids(items)),
    });

    const load = pager.loadMore();
    server.pending[0].resolve(server.page([saved("a"), saved("b")], 4));
    await load;
    const refresh = pager.refreshTop();
    server.pending[1].resolve(server.page([saved("n"), saved("a")], 5));
    await refresh;

    expect(reported).toEqual([["a", "b"], ["n", "a"]]);
  });
});
