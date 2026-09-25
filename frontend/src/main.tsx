import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { ToastProvider } from "./components/Toast";
import { ContextMenuProvider } from "./lib/contextMenu";
import { PlaylistOpsProvider } from "./lib/playlistOps";
import { CreditsProvider } from "./lib/creditsOps";
import { installDevLog } from "./lib/devlog";
import "./globals.css";

// Wire console.warn / console.error to also stream to the backend log, so a
// frontend error in a packaged build leaves a trace the user can quote.
// console.info is piped only in dev (see devlog.ts, aria.fm-m9p).
installDevLog();

// Track input mode globally so the focus-ring CSS only kicks in on real
// keyboard navigation. Tab outside a text input → flag on. Any pointer
// activity → flag off. WebKit's native :focus-visible heuristic alone
// leaks rings after button clicks; this gate is stricter.
const setKeyboardNav = (on: boolean) => {
  if (on) {
    document.body.dataset.keyboardNav = "true";
  } else {
    delete document.body.dataset.keyboardNav;
  }
};

window.addEventListener(
  "keydown",
  (e) => {
    if (e.key !== "Tab") return;
    const t = e.target as HTMLElement | null;
    if (
      t &&
      (t.tagName === "INPUT" ||
        t.tagName === "TEXTAREA" ||
        t.isContentEditable)
    ) {
      return;
    }
    setKeyboardNav(true);
  },
  true,
);

["mousedown", "pointerdown", "touchstart"].forEach((evt) => {
  window.addEventListener(evt, () => setKeyboardNav(false), true);
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ToastProvider>
      <ContextMenuProvider>
        <PlaylistOpsProvider>
          <CreditsProvider>
            <App />
          </CreditsProvider>
        </PlaylistOpsProvider>
      </ContextMenuProvider>
    </ToastProvider>
  </StrictMode>,
);
