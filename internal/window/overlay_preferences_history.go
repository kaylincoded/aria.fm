package window

import (
	"fmt"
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
			"All of it or a range of dates, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.", func() {
				off := p.historyBusy || p.confirmingDelete
				if s.prefsButton(c, "history-delete", "trash-2", "Delete", off).Clicked() && !off {
					// The question starts over each time it is put: all of
					// it, counted afresh.
					p.confirmingDelete = true
					p.deleteRange, p.deleteFrom, p.deleteTo = false, time.Time{}, time.Time{}
					s.forgetUnder("history-count")
				}
			})
		if p.confirmingDelete {
			s.historyDelete(c, p)
		}
	})
}

// historyDelete is the question under the Delete row: what goes, all of it
// or a range of dates (aria.fm-wl67.24, the Dates frame's panel D), how
// many plays that is, and the two ways out. A range is chosen in the
// calendar that chooses dates everywhere, both its days included, and the
// question waits for them. The red button says how many plays go.
func (s *Shell) historyDelete(c *ui.Context, p *prefs) {
	k := &s.k
	today := dayNoon(c.Now())
	ranged := p.deleteRange
	chosen := ranged && !p.deleteFrom.IsZero() && !p.deleteTo.IsZero()
	// How much goes, read when the question is put.
	var (
		n       int
		counted bool
		err     error
	)
	switch {
	case !ranged:
		n, counted, err = load(s, "history-count", func(b Backend) (int, error) { return b.HistoryCount() })
	case chosen:
		from, to := dayStart(p.deleteFrom), dayEnd(p.deleteTo)
		n, counted, err = load(s, fmt.Sprintf("history-count:%d:%d", from, to), func(b Backend) (int, error) {
			return b.HistoryCountBetween(from, to)
		})
	}
	known := counted && err == nil
	days := ""
	if chosen {
		days = "from " + dayWords(p.deleteFrom, today) + " to " + dayWords(p.deleteTo, today)
		if p.deleteFrom.Equal(p.deleteTo) {
			days = "on " + dayWords(p.deleteFrom, today)
		}
	}
	// With nothing there, there is nothing to ask: it says so, and offers
	// only the way out.
	empty := !ranged && known && n == 0
	// do is the red button, and none while there is nothing it could say.
	ask, do, out := "Delete the whole listening history?", "Delete all", "Cancel"
	switch {
	case empty:
		ask, do, out = "The listening history is empty.", "", "Close"
	case !ranged && known:
		ask, do = "Delete all "+plural(n, "play")+" from the listening history?", "Delete "+plural(n, "play")
	case !ranged:
	case !chosen:
		ask, do = "Choose the first and the last day to delete.", ""
	case !counted:
		ask, do = "Delete the plays "+days+" from the listening history?", ""
	case err != nil:
		ask, do = formatError(err, "Couldn't read the listening history"), ""
	case n == 0:
		ask, do = "Nothing was played "+days+".", ""
	default:
		ask, do = "Delete the "+plural(n, "play")+" "+days+" from the listening history?", "Delete "+plural(n, "play")
	}
	ui.Column(c.Key("delete-history-confirm")).Gap(8).Children(func() {
		if !empty {
			ui.Row(c.Key("delete-history-what")).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				s.statsGroup(c, "delete-what", func() {
					if s.statsChoice(c, bpSM, "delete-all", "All of it", !ranged) && !p.historyBusy {
						p.deleteRange = false
						s.forgetUnder("history-count")
					}
					if s.statsChoice(c, bpSM, "delete-range", "A range of dates", ranged) && !p.historyBusy {
						p.deleteRange = true
					}
				})
				if !ranged {
					return
				}
				// The range, as a button that opens the calendar on it.
				label := "Choose dates"
				if chosen {
					label = periodWords(p.deleteFrom, p.deleteTo, today)
				}
				if b := s.prefsButton(c, "history-delete-dates", "calendar", label, p.historyBusy); b.Clicked() && !p.historyBusy {
					s.openDates(b, "history-delete", true, p.deleteFrom, p.deleteTo, func(from, to time.Time) {
						p.deleteFrom, p.deleteTo = from, to
						s.forgetUnder("history-count")
					})
				}
			})
		}
		// Two lines high whether the question takes one or two, so its
		// buttons are where they were when the days change.
		ui.Row(c.Key("delete-history-ask")).MinHeight(2 * textXS.line).Gap(8).AlignItems(ui.Center).Children(func() {
			textXS.on(ui.Text(c, ask)).TextColor(theme.WithAlpha(k.Foreground, 0.8)).Grow(1).Basis(0).MinWidth(0)
			if do != "" {
				confirm := ui.ButtonBase(c.Key("history-delete-confirm")).Shrink(0).PaddingX(12).PaddingY(4).Radius(rounded).
					Label(do).Disabled(p.historyBusy)
				bg := k.Destructive
				if confirm.Hovered() {
					bg = theme.WithAlpha(k.Destructive, 0.9)
				}
				if confirm.Clicked() && !p.historyBusy {
					s.deleteHistory(p)
				}
				confirm.Background(bg).Opacity(dim(p.historyBusy, 0.3)).Children(func() {
					textXS.on(ui.Text(c, do)).FontFeatures("tnum").TextColor(k.DestructiveFg).NoWrap()
				})
			}
			cancel := ui.ButtonBase(c.Key("history-delete-cancel")).Shrink(0).PaddingX(12).PaddingY(4).Label(out).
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

// deleteHistory removes what the question named, every play or a range's,
// and what the pages had read of them.
func (s *Shell) deleteHistory(p *prefs) {
	epoch := s.epoch
	ranged := p.deleteRange
	var from, to int64
	if ranged {
		if p.deleteFrom.IsZero() || p.deleteTo.IsZero() {
			return
		}
		from, to = dayStart(p.deleteFrom), dayEnd(p.deleteTo)
	}
	p.historyBusy = true
	background(func() {
		var (
			n   int
			err error
		)
		if ranged {
			n, err = s.b.DeleteHistoryBetween(from, to)
		} else {
			err = s.b.DeleteHistory()
		}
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
			s.forgetUnder("history-count")
			if ranged {
				s.toast("Deleted "+plural(n, "play"), toastInfo, "")
				return
			}
			s.toast("Listening history deleted", toastInfo, "")
		})
	})
}
