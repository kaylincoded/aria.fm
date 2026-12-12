package window

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// Preferences ▸ History (aria.fm-wl67.10): the listener's say over the play
// log the Stats page reads. Whether plays are recorded, a copy of all of
// them to take away, and their removal. The words are the Elsewhere frame's
// of the Stats canvas, where they hold for everyone who reads them: the
// history is aria.fm's copy, and the music service keeps a record of its
// own that nothing here touches.

// chooseSaveFile asks the listener where a file named name should go, and
// returns "" when they back out. main sets it (EnableFileDialogs); without
// it there is nowhere to export to, and the row is not drawn.
var chooseSaveFile func(name string) (string, error)

// EnableFileDialogs lets the app ask the system where to save a file (main
// only).
func EnableFileDialogs() {
	chooseSaveFile = func(name string) (string, error) {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "Export listening history",
			DefaultPath: name,
			Filters: []mygo.FileFilter{
				{Name: "Spreadsheet (CSV)", Extensions: []string{"csv"}},
				{Name: "JSON Lines", Extensions: []string{"jsonl"}},
			},
			CreateDirectories: true,
		})
	}
}

// historyExportName is the name an export is offered under: a spreadsheet
// can open it, and the day tells one export from the next.
func historyExportName(now time.Time) string {
	return "aria.fm-history-" + now.Format(time.DateOnly) + ".csv"
}

func (s *Shell) historyTab(c *ui.Context, p *prefs) {
	k := &s.k
	ui.Column(c).Gap(16).Children(func() {
		keep := !p.settings.History.Off
		s.prefsRow(c, "keep-history", "Keep my listening history",
			"The history aria.fm gathers is stored on this computer only. Turning this off stops recording; what is already there stays until you delete it.", func() {
				if s.toggleSwitch(c, "keep-history-toggle", keep, "Keep my listening history") && p.loaded {
					p.settings.History.Off = keep
					s.prefsSave("SetKeepHistory", "Couldn't save setting",
						func() { p.settings.History.Off = !keep },
						func() error { return s.b.SetKeepHistory(!keep) })
				}
			})

		if chooseSaveFile != nil {
			s.prefsRow(c, "export-history", "Export",
				"Everything aria.fm has recorded, as one file you can open anywhere.", func() {
					if s.prefsButton(c, "history-export", "download", "Export", p.historyBusy).Clicked() && !p.historyBusy {
						s.exportHistory(p, historyExportName(c.Now()))
					}
				})
		}

		s.prefsRow(c, "delete-history", "Delete history",
			"All of it, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.", func() {
				off := p.historyBusy || p.confirmingDelete
				if s.prefsButton(c, "history-delete", "trash-2", "Delete", off).Clicked() && !off {
					p.confirmingDelete = true
					s.forget("history-count")
				}
			})
		if p.confirmingDelete {
			// How much goes, read when the question is put.
			n, counted, err := load(s, "history-count", func(b Backend) (int, error) { return b.HistoryCount() })
			// With nothing there, there is nothing to ask: it says so, and
			// offers only the way out.
			empty := counted && err == nil && n == 0
			ask, out := "Delete the whole listening history?", "Cancel"
			switch {
			case empty:
				ask, out = "The listening history is empty.", "Close"
			case counted && err == nil:
				ask = "Delete all " + plural(n, "play") + " from the listening history?"
			}
			ui.Row(c.Key("delete-history-confirm")).Gap(8).AlignItems(ui.Center).Children(func() {
				textXS.on(ui.Text(c, ask)).TextColor(theme.WithAlpha(k.Foreground, 0.8)).Grow(1).Basis(0).MinWidth(0)
				if !empty {
					confirm := ui.ButtonBase(c.Key("history-delete-confirm")).PaddingX(12).PaddingY(4).Radius(rounded).
						Label("Delete all").Disabled(p.historyBusy)
					bg := k.Destructive
					if confirm.Hovered() {
						bg = theme.WithAlpha(k.Destructive, 0.9)
					}
					if confirm.Clicked() && !p.historyBusy {
						s.deleteHistory(p)
					}
					confirm.Background(bg).Opacity(dim(p.historyBusy, 0.3)).Children(func() {
						textXS.on(ui.Text(c, "Delete all")).TextColor(k.DestructiveFg)
					})
				}
				cancel := ui.ButtonBase(c.Key("history-delete-cancel")).PaddingX(12).PaddingY(4).Label(out).
					Disabled(p.historyBusy)
				ink := theme.WithAlpha(k.MutedForeground, 0.8)
				if cancel.Hovered() {
					ink = k.Foreground
				}
				if cancel.Clicked() {
					p.confirmingDelete = false
				}
				cancel.Children(func() { textXS.on(ui.Text(c, out)).TextColor(ink) })
			})
		}
	})
}

// prefsButton is the outlined button of a Preferences row, as the Cache
// tab's Clear cache is: a glyph and a word.
func (s *Shell) prefsButton(c *ui.Context, key, glyph, label string, disabled bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).PaddingX(12).PaddingY(6).Radius(rounded).
		BorderWidth(1).BorderColor(k.Border).Label(label).Disabled(disabled)
	ink := theme.WithAlpha(k.MutedForeground, 0.9)
	if b.Hovered() && !disabled {
		ink = k.Foreground
		b.BorderColor(theme.WithAlpha(k.Border, 0.8))
	}
	b.Opacity(dim(disabled, 0.3)).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon(glyph)).FontSize(12).TextColor(ink)
			textXS.on(ui.Text(c, label)).TextColor(ink)
		})
	})
	return b
}

// exportHistory asks where the file goes and writes it there, beside the
// main thread: the system's dialog waits on the listener.
func (s *Shell) exportHistory(p *prefs, name string) {
	choose, epoch := chooseSaveFile, s.epoch
	p.historyBusy = true
	background(func() {
		path, err := choose(name)
		n := 0
		if err == nil && path != "" {
			n, err = s.b.ExportHistory(path)
		}
		s.update(func() {
			p.historyBusy = false
			if s.epoch != epoch {
				return
			}
			switch {
			case err != nil:
				s.toast(formatError(err, "Couldn't export the history"), toastError, "")
			case path != "":
				s.toast("Exported "+plural(n, "play"), toastInfo, "")
			}
		})
	})
}

// deleteHistory removes every play, and what the pages had read of them.
func (s *Shell) deleteHistory(p *prefs) {
	epoch := s.epoch
	p.historyBusy = true
	background(func() {
		err := s.b.DeleteHistory()
		s.update(func() {
			p.historyBusy = false
			if s.epoch != epoch {
				return
			}
			if err != nil {
				s.toast(formatError(err, "Couldn't delete the history"), toastError, "")
				return
			}
			p.confirmingDelete = false
			s.forgetUnder("stats:")
			s.forgetUnder("own:")
			s.forget("history-count")
			s.toast("Listening history deleted", toastInfo, "")
		})
	})
}
