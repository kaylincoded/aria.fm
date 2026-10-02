// Preload script: runs in an isolated context with access to a limited Node
// surface, and bridges a minimal, safe API onto the page's `window`.
//
// The renderer (the Go-served frontend) can call window.ariaShell.* to drive
// native window controls once it grows custom window chrome.

const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('ariaShell', {
  // Each call invokes a 'win:*' IPC channel handled in main.js.
  minimize: () => ipcRenderer.invoke('win:minimize'),
  maximize: () => ipcRenderer.invoke('win:maximize'), // toggles maximize/unmaximize
  close: () => ipcRenderer.invoke('win:close'),
  toggleFullscreen: () => ipcRenderer.invoke('win:fullscreen'),
  // Display scale (aria.fm-js84). Real shell zoom, not a CSS transform, so
  // the layout viewport shrinks with it and vh-sized surfaces stay window-
  // sized. The renderer owns the value and its persistence; this only
  // applies it. Its presence is also how the frontend knows zoom is ours to
  // drive here — in a browser there is no ariaShell and the platform's own
  // Ctrl +/- is left alone.
  setZoom: (factor) => ipcRenderer.invoke('win:zoom', factor),

  // Restart the app to finish an applied update (aria.fm-qcdr). On macOS the
  // update replaced the whole bundle underneath the running process, so a
  // restart is not a nicety — it is the only way the new version takes
  // effect. Its presence is also how the frontend knows it can offer the
  // button at all: in a browser there is no ariaShell.
  restart: () => ipcRenderer.invoke('app:restart'),

  // This launch's API credential (aria.fm-hl3n.6), for the Authorization
  // header on /api and the event socket's subprotocol. Resolves to null on
  // any page that isn't the sidecar's own origin; main.js decides.
  apiCredential: () => ipcRenderer.invoke('api:credential'),
});

// macOS chrome parity: the window uses titleBarStyle 'hiddenInset' (set in
// main.js) to match Wails' MacTitleBarHiddenInset. Wails also set
// InvisibleTitleBarHeight:50 — an invisible 50px draggable strip at the top of
// the content. Replicate it by injecting a fixed, transparent drag region.
//
// This is injected from the shell (not the frontend) so the shared, Go-served
// UI stays identical for the Wails and chromium --app paths. Like the old Wails
// strip, it captures clicks in the top 50px to start a window drag; that region
// of the macOS layout was kept clear under the inset traffic lights. Linux and
// Windows use a native frame and need nothing here.
if (process.platform === 'darwin') {
  const addDragStrip = () => {
    if (document.getElementById('aria-mac-drag')) return;
    // Stamp the platform on the root so the frontend can gate styles (e.g.
    // wordmark headroom under the inset traffic lights, aria.fm-air). Only
    // the darwin Electron shell ever sets this; browser/linux/windows never
    // get the attribute, so their styles are untouched.
    document.documentElement.dataset.ariaShell = 'darwin';
    const strip = document.createElement('div');
    strip.id = 'aria-mac-drag';
    // z-index:0 (not a max-int overlay): an interactive control's
    // -webkit-app-region:no-drag only stays clickable if it PAINTS above the
    // strip, so keep the strip low and let top-bar controls raise over it
    // (z-index:1). Sits under the app's own overlays (command palette / modals
    // at z-50), which should never drag the window.
    strip.style.cssText = [
      'position:fixed',
      'top:0',
      'left:0',
      'right:0',
      'height:50px',
      'z-index:0',
      '-webkit-app-region:drag',
    ].join(';');
    // Insert FIRST, not append. Chromium builds the draggable region by walking
    // the DOM in order — each drag rect unions, each no-drag rect subtracts —
    // and the LAST element wins an overlap. Appended last, the strip re-added
    // the whole band as draggable AFTER a control's no-drag subtraction, so the
    // BackBar's clicks were swallowed on mac (aria.fm-bck). Injected first, the
    // strip unions the band, then interactive controls later in the DOM subtract
    // their holes and stay clickable. (z-index handles paint order for clicks;
    // DOM order handles the draggable-region hole — both are needed.)
    document.body.insertBefore(strip, document.body.firstChild);
  };

  if (document.readyState === 'loading') {
    window.addEventListener('DOMContentLoaded', addDragStrip);
  } else {
    addDragStrip();
  }
}
