package window

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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

func (s *Shell) historyTab(p *prefs) {
	c := ui.Current()
	ui.Column().Style(style.Gap(16)).Children(func() {
		keep := !p.settings.History.Off
		s.prefsRow("keep-history", "Keep my listening history",
			"The history aria.fm gathers is stored on this computer only. Turning this off stops recording; what is already there stays until you delete it.", func() {
				if s.toggleSwitch("keep-history-toggle", keep, "Keep my listening history") && p.loaded {
					p.settings.History.Off = keep
					s.prefsSave("SetKeepHistory", "Couldn't save setting",
						func() { p.settings.History.Off = !keep },
						func() error { return s.b.SetKeepHistory(!keep) })
				}
			})

		if chooseSaveFile != nil {
			s.prefsRow("export-history", "Export",
				"Everything aria.fm has recorded, as one file you can open anywhere.", func() {
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if s.prefsButton("history-export", "download", "Export", p.historyBusy).Clicked() && !p.historyBusy {
						s.exportHistory(p, historyExportName(c.Now()))
					}
				})
		}

		s.prefsRow("delete-history", "Delete history",
			"All of it or a range of dates, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.", func() {
				off := p.historyBusy || p.confirmingDelete
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if s.prefsButton("history-delete", "trash-2", "Delete", off).Clicked() && !off {
					// The question starts over each time it is put: all of
					// it, counted afresh.
					p.confirmingDelete = true
					p.deleteRange, p.deleteFrom, p.deleteTo = false, time.Time{}, time.Time{}
					s.forgetUnder("history-count")
				}
			})
		if p.confirmingDelete {
			s.historyDelete(p)
		}
	})
}

// historyDelete is the question under the Delete row: what goes, all of it
// or a range of dates (aria.fm-wl67.24, the Dates frame's panel D), how
// many plays that is, and the two ways out. A range is chosen in the
// calendar that chooses dates everywhere, both its days included, and the
// question waits for them. The red button says how many plays go.
func (s *Shell) historyDelete(p *prefs) {
	c := ui.Current()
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
	ui.Column().Key("delete-history-confirm").Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !empty {
			ui.Row().Key("delete-history-what").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				s.statsGroup("delete-what", func() {
					if s.statsChoice(bpSM, "delete-all", "All of it", !ranged) && !p.historyBusy {
						p.deleteRange = false
						s.forgetUnder("history-count")
					}
					if s.statsChoice(bpSM, "delete-range", "A range of dates", ranged) && !p.historyBusy {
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
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if b := s.prefsButton("history-delete-dates", "calendar", label, p.historyBusy); b.Clicked() && !p.historyBusy {
					s.openDates(b, "history-delete", true, p.deleteFrom, p.deleteTo, func(from, to time.Time) {
						p.deleteFrom, p.deleteTo = from, to
						s.forgetUnder("history-count")
					})
				}
			})
		}
		// Two lines high whether the question takes one or two, so its
		// buttons are where they were when the days change.
		ui.Row().Key("delete-history-ask").Style(style.MinHeight(2*textXS.line), style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(ask)).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.8)), style.Grow(1), style.Basis(0), style.MinWidth(0))
			if do != "" {
				confirm := ui.ButtonBase().Key("history-delete-confirm").Style(style.NoShrink(true), style.Padding(4, 12, 4, 12), style.Radius(rounded)).
					Label(do).Disabled(p.historyBusy)
				bg := k.Destructive
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if confirm.Hovered() {
					bg = theme.WithAlpha(k.Destructive, 0.9)
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if confirm.Clicked() && !p.historyBusy {
					s.deleteHistory(p)
				}
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				confirm.Background(bg).Style(ui.LiveOpacity(dim(p.historyBusy, 0.3))).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.DestructiveFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text(do)).Style(style.FontFeatures("tnum"), style.TextColor(k.DestructiveFg), style.NoWrap(true))
				})
			}
			cancel := ui.ButtonBase().Key("history-delete-cancel").Style(style.NoShrink(true), style.Padding(4, 12, 4, 12)).Label(out).
				Disabled(p.historyBusy)
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if cancel.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes p.confirmingDelete, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			cancel.OnClick(func() {
				p.confirmingDelete = false
			})
			cancel.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(out)).Style(style.TextColor(ink))
			})
		})
	})
}

// prefsButton is the outlined button of a Preferences row, as the Cache
// tab's Clear cache is: a glyph and a word.
func (s *Shell) prefsButton(key, glyph, label string, disabled bool) ui.Element {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Padding(6, 12, 6, 12), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border)).Label(label).Disabled(disabled)
	ink := theme.WithAlpha(k.MutedForeground, 0.9)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !disabled {
		ink = k.Foreground
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.BorderColor(theme.WithAlpha(k.Border, 0.8))
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	b.Style(ui.LiveOpacity(dim(disabled, 0.3))).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon(glyph)).Style(style.FontSize(12), style.TextColor(ink))
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(label)).Style(style.TextColor(ink))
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
