import { useEffect, useState } from "react";
import { Heart } from "lucide-react";
import { formatError } from "../lib/format";
import {
  ensureKnownTrack,
  isSaved as libIsSaved,
  subscribe as subscribeLibrary,
  toggleSavedTrack,
} from "../lib/librarySet";
import { CONTROL_SPRING } from "../lib/motion";
import { useToast } from "./Toast";

interface Props {
  trackId: string;
  size?: number;
  className?: string;
}

// LikeButton toggles a track's Liked Songs membership. Always visible, never
// hover-revealed, so shape carries the state on every row (aria.fm-6al).
// Backed by the shared librarySet cache, so every surface stays in sync.
export function LikeButton({ trackId, size = 16, className = "" }: Props) {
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
    try {
      await toggleSavedTrack(trackId);
    } catch (e) {
      toast.push(formatError(e, "Could not update Liked Songs"));
    }
  };

  return (
    <button
      onClick={(e) => {
        e.stopPropagation();
        void toggle();
      }}
      className={`flex-shrink-0 ${CONTROL_SPRING} ${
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
