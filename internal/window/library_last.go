package window

import (
	"encoding/json"
	"os"
	"path/filepath"

	"aria.fm/pkg/types"
)

// libraryLast is what the Library was last found to have, kept in
// library.json for the next launch: its first frame shows the tabs by it,
// ahead of the reads that say it again (aria.fm-f0mj). It is no choice of
// the listener's, so it is not in ui.json.
type libraryLast struct {
	path string
	// Podcasts is whether any podcast was followed.
	Podcasts bool `json:"podcasts"`
}

// openLibraryLast reads path before the first frame; a missing or
// unreadable file knows of nothing.
func (s *Shell) openLibraryLast(path string) {
	l := &libraryLast{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, l)
	}
	s.libLast = l
	s.libTabPrefs().podcasts = l.Podcasts
}

// noteLibrary keeps what the followed podcasts' last read said. housekeep
// runs it after every write. A list still loading, or one that failed to,
// says nothing.
func (s *Shell) noteLibrary() {
	if !s.acct.signedIn {
		return
	}
	if shows, in := peek[[]types.Show](s, savedShowsKey); in {
		s.keepPodcasts(len(shows) > 0)
	}
}

// keepPodcasts writes the file only when on is news. Best-effort, as
// saveUIPrefs is.
func (s *Shell) keepPodcasts(on bool) {
	l := s.libLast
	if l == nil || l.Podcasts == on {
		return
	}
	l.Podcasts = on
	raw, _ := json.Marshal(l)
	err := os.MkdirAll(filepath.Dir(l.path), 0o755)
	if err == nil {
		err = os.WriteFile(l.path, append(raw, '\n'), 0o644)
	}
	if err != nil {
		uiLog.Warn("save what the library had", "path", l.path, "err", err)
	}
}
