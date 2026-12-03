package window

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	ariafm "aria.fm"

	"aria.fm/internal/theme"
)

// openNotices shows the third-party notices outside the app; main sets it
// through enableNotices. Tests leave it nil, so nothing opens a viewer.
// It is nil where nothing may be opened (the tests), and the row then does
// nothing.
var openNotices func() error

// EnableNotices lets the app open the notices file (main only).
func EnableNotices() { openNotices = openNoticesFile }

// openNoticesFile writes the notices the executable carries into the cache
// directory and hands the file to the system's viewer. The text is embedded
// rather than read from beside the executable, so it is there whatever the
// package laid out (notices.go at the repository's root).
func openNoticesFile() error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	path, err := ariafm.WriteNotices(filepath.Join(cache, "aria.fm"))
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(path)
}

// noticesRow is About's "Third-party notices" (aria.fm-i24e.19.52): a row
// of the definition list like Repository and Privacy, whose value opens the
// licenses of everything the app is built with. The TSX had no such row;
// its packages carried Electron's notices as files, and the native ones
// carried none.
func (s *Shell) noticesRow(c *ui.Context) {
	k := &s.k
	ui.Row(c).Key("notices").PaddingY(8).Justify(ui.SpaceBetween).Gap(16).
		BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
		textSM.on(ui.Text(c, "Third-party notices")).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
		b := ui.ButtonBase(c.Key("open-notices")).Label("View third-party notices")
		if b.Clicked() {
			s.showNotices()
		}
		b.Children(func() {
			l := textSM.on(ui.Text(c, "View")).TextColor(k.Primary)
			if b.Hovered() {
				l.Underline()
			}
		})
	})
}

// showNotices opens the notices beside the main thread (a file write and
// the system's opener) and toasts a failure: a row that did nothing would
// leave no way to tell a missing viewer from a dead button.
func (s *Shell) showNotices() {
	open := openNotices
	if open == nil {
		return
	}
	s.do("open-notices", "Could not open the notices", open)
}
