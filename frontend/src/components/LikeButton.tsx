import { useEffect, useState } from "react";
import { Heart } from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import {
  ensureKnownTrack,
  invalidate as invalidateSaved,
  isSaved as libIsSaved,
  setSaved as libSetSaved,
  subscribe as subscribeLibrary,
} from "../lib/librarySet";
import { CONTROL_SPRING } from "../lib/motion";
import { useToast } from "./Toast";

interface Props {
  trackId: string;
  size?: number;
  // When true, the heart is hidden until the enclosing .group is
  // hovered — UNLESS the track is already saved, in which case it
  // stays visible (solid pink), matching Spotify's row behaviour.
  // TrackRow passes true; the now-playing bar leaves it false so the
  // heart is always shown.
  revealOnHover?: boolean;
  className?: string;
}

// LikeButton toggles a track's Liked Songs membership. Hollow when not
// saved, solid pink when saved. Backed by the shared librarySet cache,
// so toggling from any surface (this button, the right-click menu, the
// now-playing bar) flips every other instance live. Saved-state is read
// synchronously and refined by a background contains-fetch when cold.
export function LikeButton({
  trackId,
  size = 16,
  revealOnHover = false,
  className = "",
}: Props) {
  const toast = useToast();
  const [saved, setSaved] = useState<boolean | undefined>(() =>
    libIsSaved("track", trackId),
  );

  useEffect(() => {
    setSaved(libIsSaved("track", trackId));
    ensureKnownTrack(trackId); // batched; no-op if already cached
    return subscribeLibrary(() => setSaved(libIsSaved("track", trackId)));
  }, [trackId]);

  const isSaved = saved === true;

  const toggle = async () => {
    const cur = libIsSaved("track", trackId) ?? false;
    libSetSaved("track", trackId, !cur); // optimistic; notify flips the heart
    try {
      if (cur) {
        await backend.RemoveSavedTracks([trackId]);
      } else {
        await backend.SaveTracks([trackId]);
      }
    } catch (e) {
      invalidateSaved("track", trackId);
      toast.push(formatError(e, cur ? "Could not remove" : "Could not save"));
    }
  };

  // Hidden-until-hover only applies to unsaved rows; a saved heart stays
  // lit so the user can see what's already in their library at a glance.
  const visibility =
    revealOnHover && !isSaved ? "opacity-0 group-hover:opacity-100" : "";

  return (
    <button
      onClick={(e) => {
        e.stopPropagation();
        void toggle();
      }}
      className={`flex-shrink-0 ${CONTROL_SPRING} ${visibility} ${
        isSaved
          ? "text-primary hover:text-primary/90"
          : "text-muted-foreground/80 hover:text-foreground"
      } ${className}`}
      aria-label={isSaved ? "Remove from Liked Songs" : "Save to Liked Songs"}
      aria-pressed={isSaved}
      title={isSaved ? "Remove from Liked Songs" : "Save to Liked Songs"}
    >
      <Heart size={size} fill={isSaved ? "currentColor" : "none"} />
    </button>
  );
}
