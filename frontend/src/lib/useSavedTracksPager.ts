import { useRef, useState, useSyncExternalStore } from "react";
import {
  createSavedTracksPager,
  type FetchSavedTracks,
  type PagedItem,
  type SavedTracksPager,
  type SavedTracksState,
} from "./savedTracksPager";

interface Options<T> {
  pageSize: number;
  onError?: (e: unknown, ctx: { initial: boolean }) => void;
  onPage?: (items: T[]) => void;
}

// One pager per mounted Library page. The callbacks are read through a ref so
// a new toast handle or closure never rebuilds the pager (and its cursor).
export function useSavedTracksPager<T extends PagedItem>(
  fetchPage: FetchSavedTracks<T>,
  opts: Options<T>,
): SavedTracksState<T> & { pager: SavedTracksPager<T> } {
  const optsRef = useRef(opts);
  optsRef.current = opts;
  const [pager] = useState(() =>
    createSavedTracksPager<T>(fetchPage, {
      pageSize: opts.pageSize,
      onError: (e, ctx) => optsRef.current.onError?.(e, ctx),
      onPage: (items) => optsRef.current.onPage?.(items),
    }),
  );
  const state = useSyncExternalStore(pager.subscribe, pager.getState);
  return { ...state, pager };
}
