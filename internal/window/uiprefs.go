package window

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// uiPrefs is what the 0.8.x app kept in localStorage and the backend
// doesn't: App.tsx's aria.sidebarMode and lib/zoom's zoom. It lives in
// ui.json beside the backend's settings. aria.wasSignedIn has no port:
// in-process, IsSignedIn is a read of memory, and main asks it before the
// window exists (liveShell), so the first frame knows without a
// remembered guess (aria.fm-i24e.19.34). Neither has the API credential (no HTTP API). A
// default is stored as nothing at all.
type uiPrefs struct {
	path string
	file uiPrefsFile
}

type uiPrefsFile struct {
	SidebarMode string `json:"sidebarMode,omitempty"`
	// SidebarWidth is the labeled sidebar's width where the listener has
	// dragged it from the one it came with (aria.fm-0hrx.11).
	SidebarWidth float32 `json:"sidebarWidth,omitempty"`
	Zoom         float32 `json:"zoom,omitempty"`
	// OldInstallNoticed: the listener has been told that the 0.8.x install
	// is still on the machine (oldinstall.go), which is said once.
	OldInstallNoticed bool `json:"oldInstallNoticed,omitempty"`
	// The Now playing panel (aria.fm-0hrx.7): whether it was open, which
	// the next launch finds as it was left, and whether it opens when
	// playback starts, which is off unless asked for.
	NowPlayingOpen bool `json:"nowPlayingOpen,omitempty"`
	OpenNowPlaying bool `json:"openNowPlaying,omitempty"`
	// ArtistOwnOpen: the narrow artist header's Your listening was left
	// open (aria.fm-0hrx.30).
	ArtistOwnOpen bool `json:"artistOwnOpen,omitempty"`
}

// loadUIPrefs reads path; a missing or unreadable file is no preference.
func loadUIPrefs(path string) *uiPrefs {
	p := &uiPrefs{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &p.file)
	}
	return p
}

// sidebarMode is the stored mode, auto for none or one it doesn't know.
func (p *uiPrefs) sidebarMode() string {
	switch m := p.file.SidebarMode; m {
	case "rail", "expanded":
		return m
	}
	return "auto"
}

// applyUIPrefs is the boot read: the stored sidebar and zoom, the zoom
// applied silently, so the HUD doesn't flash at every launch for anyone
// whose scale isn't the default (aria.fm-js84).
func (s *Shell) applyUIPrefs() {
	if s.uiPrefs == nil {
		return
	}
	s.sidebarMode = s.uiPrefs.sidebarMode()
	// A width from outside the limits is a file edited by hand, or one
	// from a build with other limits: the sidebar comes as it came.
	if wide := s.uiPrefs.file.SidebarWidth; wide >= sidebarMin && wide <= sidebarMax {
		s.sidebarWide = wide
	}
	if z := s.uiPrefs.file.Zoom; z > 0 {
		s.zoom().factor = nearestZoomStep(z)
	}
	s.nowPlayingOpen, s.openNowOnPlay = s.uiPrefs.file.NowPlayingOpen, s.uiPrefs.file.OpenNowPlaying
	s.artistOwnOpen = s.uiPrefs.file.ArtistOwnOpen
	// Said at boot, so a panel that opens unasked can be traced to the
	// file or away from it (aria.fm-tjtm).
	uiLog.Info("ui prefs", "nowPlayingOpen", s.nowPlayingOpen, "openNowPlayingOnPlay", s.openNowOnPlay)
}

// saveUIPrefs writes the sidebar and zoom as they are now. Best-effort, as
// localStorage's: a failure still leaves the choice applied for this run.
func (s *Shell) saveUIPrefs() {
	p := s.uiPrefs
	if p == nil {
		return
	}
	// What isn't the shell's to restate is carried over as it was.
	p.file = uiPrefsFile{OldInstallNoticed: p.file.OldInstallNoticed}
	p.file.NowPlayingOpen, p.file.OpenNowPlaying = s.nowPlayingOpen, s.openNowOnPlay
	p.file.ArtistOwnOpen = s.artistOwnOpen
	if s.sidebarMode != "auto" {
		p.file.SidebarMode = s.sidebarMode
	}
	if s.sidebarWide != sidebarW {
		p.file.SidebarWidth = s.sidebarWide
	}
	if z := s.zoom().factor; z != defaultZoom {
		p.file.Zoom = z
	}
	raw, _ := json.Marshal(p.file)
	err := os.MkdirAll(filepath.Dir(p.path), 0o755)
	if err == nil {
		err = os.WriteFile(p.path, append(raw, '\n'), 0o644)
	}
	if err != nil {
		uiLog.Warn("save ui prefs", "path", p.path, "err", err)
	}
}
