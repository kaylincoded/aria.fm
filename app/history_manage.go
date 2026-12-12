package app

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"aria.fm/internal/settings"
)

// The listener's say over the play log, from Preferences (aria.fm-wl67.10):
// whether plays are recorded, a copy of all of them to take away, and
// their removal.

// SetKeepHistory turns the recording of plays on or off. Off records
// nothing from then on and leaves what is already there, which the Stats
// page goes on reading.
func (a *App) SetKeepHistory(on bool) error {
	return a.updateSettings(func(s *settings.Settings) {
		s.History.Off = !on
	})
}

// HistoryCount is how many plays the log holds, counted or not: what an
// export writes and a delete removes.
func (a *App) HistoryCount() (int, error) {
	h, err := a.playLog()
	if err != nil {
		return 0, err
	}
	return h.Count()
}

// ExportHistory writes every play to a file at path and returns how many:
// CSV for a spreadsheet when the name ends in .csv, and JSON Lines, which
// Import reads back, under any other name. An export that fails leaves no
// file behind.
func (a *App) ExportHistory(path string) (n int, err error) {
	h, err := a.playLog()
	if err != nil {
		return 0, err
	}
	f, err := os.Create(path)
	if err != nil {
		return 0, fmt.Errorf("export history: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("export history: %w", cerr)
		}
		if err != nil {
			n = 0
			_ = os.Remove(path)
		}
	}()
	w := bufio.NewWriter(f)
	if strings.EqualFold(pathExt(path), ".csv") {
		n, err = h.ExportCSV(w)
	} else {
		n, err = h.Export(w)
	}
	if err != nil {
		return 0, err
	}
	if err := w.Flush(); err != nil {
		return 0, fmt.Errorf("export history: %w", err)
	}
	return n, nil
}

// pathExt is the extension of path's last element, dot included.
func pathExt(path string) string {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	if i := strings.LastIndex(name, "."); i > 0 {
		return name[i:]
	}
	return ""
}

// DeleteHistory removes every play from aria.fm's copy of the history, and
// from its file. The provider's own record is not touched.
func (a *App) DeleteHistory() error {
	h, err := a.playLog()
	if err != nil {
		return err
	}
	return h.DeleteAll()
}
