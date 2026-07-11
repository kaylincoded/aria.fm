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
    strip.style.cssText = [
      'position:fixed',
      'top:0',
      'left:0',
      'right:0',
      'height:50px',
      'z-index:2147483647',
      '-webkit-app-region:drag',
    ].join(';');
    document.body.appendChild(strip);
  };

  if (document.readyState === 'loading') {
    window.addEventListener('DOMContentLoaded', addDragStrip);
  } else {
    addDragStrip();
  }
}
