import { useRef, useState, useSyncExternalStore } from "react";
import {
  createSavedTracksPager,
  type FetchSavedTracks,
  type SavedTracksPager,
  type SavedTracksState,
} from "./savedTracksPager";
import type { SavedTrack } from "../types/spotify";

interface Options {
  pageSize: number;
  onError?: (e: unknown, ctx: { initial: boolean }) => void;
  onPage?: (items: SavedTrack[]) => void;
}

// One pager per mounted Library page. The callbacks are read through a ref so
// a new toast handle or closure never rebuilds the pager (and its cursor).
export function useSavedTracksPager(
  fetchPage: FetchSavedTracks,
  opts: Options,
): SavedTracksState & { pager: SavedTracksPager } {
  const optsRef = useRef(opts);
  optsRef.current = opts;
  const [pager] = useState(() =>
    createSavedTracksPager(fetchPage, {
      pageSize: opts.pageSize,
      onError: (e, ctx) => optsRef.current.onError?.(e, ctx),
      onPage: (items) => optsRef.current.onPage?.(items),
    }),
  );
  const state = useSyncExternalStore(pager.subscribe, pager.getState);
  return { ...state, pager };
}
