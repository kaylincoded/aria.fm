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
