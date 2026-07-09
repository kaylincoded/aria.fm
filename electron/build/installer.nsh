; Custom NSIS macros for the aria.fm installer/uninstaller.
; electron-builder auto-includes build/installer.nsh (relative to the electron
; app dir) and expands these macros into its default install/uninstall scripts.

; Pull the installer window to the foreground so it doesn't open behind other
; windows.
!macro customInit
  BringToFront
!macroend

; Same for the uninstaller — it otherwise tends to launch behind the active
; window.
!macro customUnInit
  BringToFront
!macroend
