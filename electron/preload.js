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
  // Display scale (aria.fm-js84): real shell zoom, not a CSS transform, so
  // vh-sized surfaces stay window-sized. The renderer owns the value. Its
  // presence tells the frontend zoom is its to drive; in a browser the
  // platform's own Ctrl +/- is left alone.
  setZoom: (factor) => ipcRenderer.invoke('win:zoom', factor),

  // Restart to finish an applied update (aria.fm-qcdr); on macOS it is the
  // only way the new bundle takes effect. Its presence tells the frontend it
  // can offer the button.
  restart: () => ipcRenderer.invoke('app:restart'),

  // This launch's API credential (aria.fm-hl3n.6), for the Authorization
  // header on /api and the event socket's subprotocol. Resolves to null on
  // any page that isn't the sidecar's own origin; main.js decides.
  apiCredential: () => ipcRenderer.invoke('api:credential'),
});

// macOS: the window uses titleBarStyle 'hiddenInset' (main.js), so inject an
// invisible 50px drag strip at the top of the content. It lives in the shell
// so the Go-served UI stays the same in a browser. Linux and Windows use a
// native frame and need nothing here.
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
    // Insert FIRST, not append: Chromium builds the drag region in DOM order
    // (drag unions, no-drag subtracts, the last element wins an overlap), so
    // an appended strip swallows later controls' clicks (aria.fm-bck). z-index
    // handles paint order; DOM order handles the hole. Both are needed.
    document.body.insertBefore(strip, document.body.firstChild);
  };

  if (document.readyState === 'loading') {
    window.addEventListener('DOMContentLoaded', addDragStrip);
  } else {
    addDragStrip();
  }
}
