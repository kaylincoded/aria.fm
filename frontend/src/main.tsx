import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { ToastProvider } from "./components/Toast";
import "./globals.css";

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
      <App />
    </ToastProvider>
  </StrictMode>,
);
