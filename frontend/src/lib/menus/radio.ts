import type { ToastFn } from "../../components/Toast";
import type { ContextMenuItem } from "../contextMenu";
import * as backend from "../backend";
import { formatError } from "../format";

// startRadioItem is the shared "Start radio" context-menu action for any
// seed entity (track/artist/album/playlist). Radio is an endless station
// seeded by the entity: the backend resolves it, plays the first batch, and
// tops the queue up as it drains. A bare track with no station of its own
// falls back to its primary artist's radio (handled server-side).
export function startRadioItem(
  seedUri: string,
  toast: ToastFn,
): ContextMenuItem {
  return {
    label: "Start radio",
    onSelect: async () => {
      try {
        await backend.StartRadio(seedUri);
        toast("Starting radio…", "info", "spinner");
      } catch (e) {
        toast(formatError(e, "Could not start radio"));
      }
    },
  };
}

// goToRadioItem navigates to the station's browse page (a point-in-time
// snapshot) without playing. Paired with startRadioItem in each menu.
export function goToRadioItem(
  seedUri: string,
  navRadio: (seedUri: string) => void,
): ContextMenuItem {
  return {
    label: "Go to radio",
    onSelect: () => navRadio(seedUri),
  };
}
