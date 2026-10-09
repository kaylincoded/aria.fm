import { useEffect, type Dispatch, type RefObject, type SetStateAction } from "react";
import { toggleSavedTrack } from "./librarySet";
import type { useNav } from "./nav";
import { matchesShortcut } from "./shortcuts";
import type { TransportMode } from "./reachability";

// The signed-in app's global keymap, moved out of AppContent unchanged
// (aria.fm-3j7i). The order of its guards is the behavior: chords that fire
// even while typing, then the typing and slider guards, then Escape's
// precedence over the overlays, then the bare transport keys.

// What counts as "the user is typing", for the global shortcut guard below.
// Listed by what CAN take text rather than by what cannot, so an input type
// added to the app later has to opt IN to swallowing every bare shortcut.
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
// sign-in, as it did inline; the handlers it calls are the ones captured
// on that bind.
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
      // Ctrl/⌘+K toggles the global command palette. Handled before the
      // editable-element guard so it works while typing in the Search box too
      // (⌘ on macOS, Ctrl on Linux/Windows).
      if (matchesShortcut(e, "palette")) {
        e.preventDefault();
        if (!overlayRef.current.preferencesOpen && !overlayRef.current.whatsNewOpen)
          setCommandOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+L → Library and Ctrl/⌘+. → Queue live up here with Ctrl+K so
      // they also fire while the palette is open — its command rows advertise
      // exactly these chords, and a hint that only works when the palette is
      // closed would be a lie.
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

      // Typing swallows every bare shortcut; a control you cannot type into
      // must not. Every <input> used to count, which meant a focused slider
      // silently disabled space, n and p — so a click on the seek bar left
      // play/pause dead until you clicked somewhere else (aria.fm-yvdb).
      const t = e.target as HTMLElement | null;
      const inputType = t?.tagName === "INPUT" ? (t as HTMLInputElement).type : "";
      if (
        t &&
        (t.isContentEditable ||
          t.tagName === "TEXTAREA" ||
          (t.tagName === "INPUT" && TYPING_INPUT_TYPES.has(inputType)))
      )
        return;
      // A focused slider does own its arrow keys — stepping the value is what
      // they are for there, and the seek bar commits that step on keyup — so
      // the global seek/skip bindings stand aside for those and only those.
      if (inputType === "range" && e.key.startsWith("Arrow")) return;
      // Cmd/Ctrl+, opens Preferences — Spotify/macOS standard.
      if (matchesShortcut(e, "preferences")) {
        e.preventDefault();
        setPreferencesOpen((v) => !v);
        return;
      }
      // Alt+Left goes back in the nav stack (browser-style). Gated on
      // canBack and on any visible overlay so a back-nav can't happen
      // out of the user's view while lyrics / queue / prefs are open.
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
      // Lyrics answers Escape before the nav stack gets it: it covers the
      // page and hides the BackBar, so there is nothing else Escape can
      // usefully mean while it is open. Guarded on the overlays that own
      // Escape themselves — Preferences, What's New and the palette — so one
      // press never closes two things; the queue panel has no Escape handler
      // of its own, so nothing there to collide with (aria.fm-df1h).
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

      // ESC pops the nav stack when no modal/overlay is consuming it.
      // PreferencesModal has its own close path; the queue panel is a toggle,
      // not a stack entry, and lyrics is handled just above.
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
          // Ignore OS auto-repeat while space is held — one play/pause per
          // press. preventDefault still runs on repeats so a held space
          // doesn't scroll the page.
          if (e.repeat) break;
          handleTogglePlayback();
          break;
        }
        // Seek and skip act on the player holding this track; with the
        // transport parked (aria.fm-ry1t) there is none, and the bar's own
        // buttons are disabled for the same reason.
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
    // Mouse-side-button → nav.back is intentionally NOT wired in this
    // build. WebKitGTK + Wails3 alpha strips real button codes on
    // non-primary mouse presses, so right-click and side-button both
    // report button=0,buttons=0 on mousedown and there's no reliable
    // way to distinguish them. The previous heuristic caught right-
    // clicks too and navigated away whenever a context menu opened.
    // BackBar's UI button + keyboard back stay; physical side-button
    // can land again if a future WebKitGTK ships real button codes.
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);
}
