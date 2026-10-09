import { useEffect, type Dispatch, type RefObject, type SetStateAction } from "react";
import { toggleSavedTrack } from "./librarySet";
import type { useNav } from "./nav";
import { matchesShortcut } from "./shortcuts";
import type { TransportMode } from "./reachability";

// The signed-in app's global keymap (aria.fm-3j7i). The order of its guards
// is the behavior: chords that fire even while typing, then the typing and
// slider guards, then Escape's precedence over the overlays, then the bare
// transport keys.

// Input types that count as "the user is typing" for the global shortcut
// guard. An allowlist, so a new input type has to opt in to swallowing
// shortcuts.
const TYPING_INPUT_TYPES = new Set([
  "text",
  "search",
  "email",
  "url",
  "tel",
  "password",
  "number",
  "date",
  "datetime-local",
  "month",
  "week",
  "time",
]);

// Only what the keymap reads off the playing item, so this file names no
// provider type.
interface ShortcutPlayback {
  progress_ms: number;
  item: { id: string; duration_ms: number } | null;
}

interface Overlays {
  preferencesOpen: boolean;
  lyricsOpen: boolean;
  queueOpen: boolean;
  commandOpen: boolean;
  whatsNewOpen: boolean;
}

type Toggle = Dispatch<SetStateAction<boolean>>;

// Live values arrive through refs because the listener binds once per
// sign-in; the handlers it calls are the ones captured on that bind.
export function useGlobalShortcuts({
  signedIn,
  overlayRef,
  navRef,
  playbackRef,
  transportRef,
  setCommandOpen,
  setQueueOpen,
  setPreferencesOpen,
  setLyricsOpen,
  runQuiet,
  handleTogglePlayback,
  handleSeek,
  handleNext,
  handlePrev,
}: {
  signedIn: boolean;
  overlayRef: RefObject<Overlays>;
  navRef: RefObject<ReturnType<typeof useNav>>;
  playbackRef: RefObject<ShortcutPlayback | null>;
  transportRef: RefObject<TransportMode>;
  setCommandOpen: Toggle;
  setQueueOpen: Toggle;
  setPreferencesOpen: Toggle;
  setLyricsOpen: Toggle;
  runQuiet: (fn: () => Promise<void>) => Promise<void>;
  handleTogglePlayback: () => void;
  handleSeek: (ms: number) => void;
  handleNext: () => void;
  handlePrev: () => void;
}): void {
  useEffect(() => {
    if (!signedIn) return;
    const onKey = (e: KeyboardEvent) => {
      // Ctrl/⌘+K: before the editable-element guard so it works while typing.
      if (matchesShortcut(e, "palette")) {
        e.preventDefault();
        if (!overlayRef.current.preferencesOpen && !overlayRef.current.whatsNewOpen)
          setCommandOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+L and Ctrl/⌘+. sit up here so they also fire while the
      // palette, which advertises them, is open.
      if (matchesShortcut(e, "library")) {
        e.preventDefault();
        setCommandOpen(false);
        navRef.current.reset("library");
        return;
      }
      if (matchesShortcut(e, "queue")) {
        e.preventDefault();
        setCommandOpen(false);
        setQueueOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+S toggles Liked Songs membership for the PLAYING track.
      // preventDefault matters: Chromium otherwise offers to save the page.
      if (matchesShortcut(e, "likeCurrent")) {
        e.preventDefault();
        const item = playbackRef.current?.item;
        if (item?.id) runQuiet(() => toggleSavedTrack(item.id).then(() => {}));
        return;
      }
      // While the palette is open it owns the keyboard (Esc/arrows/Enter).
      if (overlayRef.current.commandOpen) return;

      // Only controls that take text swallow bare shortcuts, so a focused
      // slider doesn't kill space/n/p (aria.fm-yvdb).
      const t = e.target as HTMLElement | null;
      const inputType = t?.tagName === "INPUT" ? (t as HTMLInputElement).type : "";
      if (
        t &&
        (t.isContentEditable ||
          t.tagName === "TEXTAREA" ||
          (t.tagName === "INPUT" && TYPING_INPUT_TYPES.has(inputType)))
      )
        return;
      // A focused slider does own its arrow keys.
      if (inputType === "range" && e.key.startsWith("Arrow")) return;
      // Cmd/Ctrl+, opens Preferences — Spotify/macOS standard.
      if (matchesShortcut(e, "preferences")) {
        e.preventDefault();
        setPreferencesOpen((v) => !v);
        return;
      }
      // Alt+Left goes back, but not while an overlay hides the page.
      {
        const ov = overlayRef.current;
        if (
          e.altKey &&
          e.key === "ArrowLeft" &&
          navRef.current.canBack &&
          !ov.preferencesOpen &&
          !ov.whatsNewOpen &&
          !ov.lyricsOpen &&
          !ov.queueOpen
        ) {
          e.preventDefault();
          navRef.current.back();
          return;
        }
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const ov = overlayRef.current;
      // Lyrics takes Escape before the nav stack, except under overlays that
      // handle Escape themselves, so one press never closes two things
      // (aria.fm-df1h).
      if (
        e.key === "Escape" &&
        ov.lyricsOpen &&
        !ov.preferencesOpen &&
        !ov.whatsNewOpen &&
        !ov.commandOpen
      ) {
        e.preventDefault();
        setLyricsOpen(false);
        return;
      }

      // ESC pops the nav stack when no overlay is consuming it.
      if (
        e.key === "Escape" &&
        navRef.current.canBack &&
        !ov.preferencesOpen &&
        !ov.whatsNewOpen &&
        !ov.lyricsOpen &&
        !ov.queueOpen
      ) {
        e.preventDefault();
        navRef.current.back();
        return;
      }

      const pb = playbackRef.current;
      switch (e.key) {
        case " ": {
          e.preventDefault();
          // One toggle per press; preventDefault above still stops a held
          // space from scrolling.
          if (e.repeat) break;
          handleTogglePlayback();
          break;
        }
        // No seek/skip while the transport is parked (aria.fm-ry1t).
        case "ArrowLeft": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.max(0, (pb.progress_ms ?? 0) - 5000);
          handleSeek(next);
          break;
        }
        case "ArrowRight": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.min(
            pb.item.duration_ms,
            (pb.progress_ms ?? 0) + 5000,
          );
          handleSeek(next);
          break;
        }
        case "n":
        case "N":
          if (transportRef.current === "live") handleNext();
          break;
        case "p":
        case "P":
          if (transportRef.current === "live") handlePrev();
          break;
      }
    };
    // Mouse side-button → nav.back is not wired: the WebKitGTK shell it was
    // tried under reported side and right clicks identically. Worth
    // revisiting now that the shell is Electron.
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);
}
