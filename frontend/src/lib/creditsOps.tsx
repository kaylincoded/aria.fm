import { useEffect, useState, type ReactNode } from "react";
import { CreditsModal } from "../components/CreditsModal";
import type { Track } from "../types/spotify";

// Module-level trigger for the credits modal (aria.fm-mtcj), registered by
// the mounted provider — the same shape as requestNewPlaylist in
// playlistOps, and for the same reason: three separate components build
// track menus (TrackRow, CommandPalette, NowPlayingBar), and threading a
// callback through all three to reach a modal at the root is three chances
// to forget one.
let openCreditsFor: ((track: Track) => void) | null = null;

export function requestCredits(track: Track): void {
  openCreditsFor?.(track);
}

// True when a provider is mounted. The track menu hides "View credits"
// rather than offering an entry that would do nothing.
export function creditsAvailable(): boolean {
  return openCreditsFor !== null;
}

// CreditsProvider owns the modal. Mount once at the app root, beside
// PlaylistOpsProvider.
export function CreditsProvider({ children }: { children: ReactNode }) {
  const [track, setTrack] = useState<Track | null>(null);

  useEffect(() => {
    openCreditsFor = (t) => setTrack(t);
    return () => {
      openCreditsFor = null;
    };
  }, []);

  return (
    <>
      {children}
      {track ? (
        <CreditsModal
          trackUri={track.uri}
          trackName={track.name}
          onClose={() => setTrack(null)}
        />
      ) : null}
    </>
  );
}
