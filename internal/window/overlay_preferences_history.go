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

// EnableFileDialogs lets the app ask the system where to save a file, and
// which to read (main only).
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
	chooseImportFiles = func() ([]string, error) {
		return mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "Import listening history",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Listening history", Extensions: []string{"zip", "json", "jsonl"}},
			},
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
		s.prefsRow("keep-history", "Keep my listening history",
			"The history aria.fm gathers is stored on this computer only. Turning this off stops recording; what is already there stays until you delete it.", func() {
				s.toggleSwitch("keep-history-toggle", func() bool { return !p.settings.History.Off }, "Keep my listening history", func() {
					if !p.loaded {
						return
					}
					keep := !p.settings.History.Off
					p.settings.History.Off = keep
					s.prefsSave("SetKeepHistory", "Couldn't save setting",
						func() { p.settings.History.Off = !keep },
						func() error { return s.b.SetKeepHistory(!keep) })
				})
			})

		s.historyImportRow()

		if chooseSaveFile != nil {
			s.prefsRow("export-history", "Export",
				"Everything aria.fm has recorded, as one file you can open anywhere.", func() {
					s.prefsButton("history-export", "download", "Export", func() bool { return p.historyBusy }).OnClick(s.act(func() {
						if !p.historyBusy {
							s.exportHistory(p, historyExportName(c.Now()))
						}
					}))
				})
		}

		s.prefsRow("delete-history", "Delete history",
			"All of it or a range of dates, from aria.fm's copy. The record your music service keeps is not affected. This cannot be undone.", func() {
				off := func() bool { return p.historyBusy || p.confirmingDelete }
				s.prefsButton("history-delete", "trash-2", "Delete", off).OnClick(s.act(func() {
					if off() {
						return
					}
					// The question starts over each time it is put: all of
					// it, counted afresh.
					p.confirmingDelete = true
					p.deleteRange, p.deleteFrom, p.deleteTo = false, time.Time{}, time.Time{}
					s.forgetUnder("history-count")
				}))
			})
		ui.Show(s.when(func() bool { return p.confirmingDelete }), func() { s.historyDelete(p) })
	})
}

// deleteQuestion is what the question under the Delete row says, as the
// state stands: whether a range is asked about and chosen, what the range
// button reads, the question, the red button (none while there is nothing
// it could say) and the way out.
type deleteQuestion struct {
	ranged, chosen, empty bool
	dates, ask, do, out   string
}

// deleteQuestionNow reads the question from the state, asking for the
// count it needs: how much goes, read when the question is put.
func (s *Shell) deleteQuestionNow(p *prefs) deleteQuestion {
	today := dayNoon(s.now)
	q := deleteQuestion{ranged: p.deleteRange}
	q.chosen = q.ranged && !p.deleteFrom.IsZero() && !p.deleteTo.IsZero()
	var (
		n       int
		counted bool
		err     error
	)
	switch {
	case !q.ranged:
		n, counted, err = load(s, "history-count", func(b Backend) (int, error) { return b.HistoryCount() })
	case q.chosen:
		from, to := dayStart(p.deleteFrom), dayEnd(p.deleteTo)
		n, counted, err = load(s, fmt.Sprintf("history-count:%d:%d", from, to), func(b Backend) (int, error) {
			return b.HistoryCountBetween(from, to)
		})
	}
	known := counted && err == nil
	days := ""
	q.dates = "Choose dates"
	if q.chosen {
		q.dates = periodWords(p.deleteFrom, p.deleteTo, today)
		days = "from " + dayWords(p.deleteFrom, today) + " to " + dayWords(p.deleteTo, today)
		if p.deleteFrom.Equal(p.deleteTo) {
			days = "on " + dayWords(p.deleteFrom, today)
		}
	}
	// With nothing there, there is nothing to ask: it says so, and offers
	// only the way out.
	q.empty = !q.ranged && known && n == 0
	q.ask, q.do, q.out = "Delete the whole listening history?", "Delete all", "Cancel"
	switch {
	case q.empty:
		q.ask, q.do, q.out = "The listening history is empty.", "", "Close"
	case !q.ranged && known:
		q.ask, q.do = "Delete all "+plural(n, "play")+" from the listening history?", "Delete "+plural(n, "play")
	case !q.ranged:
	case !q.chosen:
		q.ask, q.do = "Choose the first and the last day to delete.", ""
	case !counted:
		q.ask, q.do = "Delete the plays "+days+" from the listening history?", ""
	case err != nil:
		q.ask, q.do = formatError(err, "Couldn't read the listening history"), ""
	case n == 0:
		q.ask, q.do = "Nothing was played "+days+".", ""
	default:
		q.ask, q.do = "Delete the "+plural(n, "play")+" "+days+" from the listening history?", "Delete "+plural(n, "play")
	}
	return q
}

// historyDelete is the question under the Delete row: what goes, all of it
// or a range of dates (aria.fm-wl67.24, the Dates frame's panel D), how
// many plays that is, and the two ways out. A range is chosen in the
// calendar that chooses dates everywhere, both its days included, and the
// question waits for them. The red button says how many plays go. Its
// parts follow the question as the choice, the days and the count change.
func (s *Shell) historyDelete(p *prefs) {
	k := &s.k
	q := bind(s, func() deleteQuestion { return s.deleteQuestionNow(p) })
	busy := s.when(func() bool { return p.historyBusy })
	// The range, as a button that opens the calendar on it.
	dates := func() {
		b := s.prefsButtonOf("history-delete-dates", "calendar", func() string { return q().dates }, busy)
		b.OnClick(s.act(func() {
			if p.historyBusy {
				return
			}
			s.openDates(b, "history-delete", true, p.deleteFrom, p.deleteTo, func(from, to time.Time) {
				p.deleteFrom, p.deleteTo = from, to
				s.forgetUnder("history-count")
			})
		}))
	}
	// Below md the dates have a line of their own under the choice, there
	// while a range is: beside it, a range whose dates both carry a year
	// ran past the dialog at 640 and wrapped, so the question and its
	// buttons dropped a line as the days were chosen (aria.fm-8vaj).
	wide := s.when(func() bool { return s.winW >= bpMD })
	ui.Column().Key("delete-history-confirm").Style(style.Gap(8)).Children(func() {
		ui.Show(func() bool { return !q().empty }, func() {
			ui.Row().Key("delete-history-what").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				s.statsGroup("delete-what", func() {
					s.statsChoice(true, "delete-all", "All of it", func() bool { return !q().ranged }, func() {
						if !p.historyBusy {
							p.deleteRange = false
							s.forgetUnder("history-count")
						}
					})
					s.statsChoice(true, "delete-range", "A range of dates", func() bool { return q().ranged }, func() {
						if !p.historyBusy {
							p.deleteRange = true
						}
					})
				})
				ui.Show(func() bool { return wide() && q().ranged }, dates)
			})
		})
		ui.Show(func() bool { return !wide() && !q().empty && q().ranged }, func() {
			ui.Row().Key("delete-history-dates").Style(style.Align(style.Center)).Children(dates)
		})
		// The buttons stand by the question's first line, so they are where
		// they were when the days change, however many lines it takes: how
		// long it is depends on the dates and the count (aria.fm-tk76). The
		// 4 above it is the buttons' own padding.
		ui.Row().Key("delete-history-ask").Style(style.MinHeight(4+2*textXS.line), style.Gap(8), style.Align(style.Start)).Children(func() {
			textXS.on(ui.Text(func() string { return q().ask })).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.8) })), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Margin(4, 0, 0, 0))
			do := func() string { return q().do }
			ui.Show(func() bool { return do() != "" }, func() {
				confirm := ui.ButtonBase().Key("history-delete-confirm").Style(style.NoShrink(true), style.Padding(4, 12, 4, 12), style.Radius(rounded)).
					Label(do).Disabled(busy).DimDisabled(false)
				confirm.Style(s.themed(func() style.Attr {
					return style.Of(style.Background(k.Destructive), style.TextColor(k.DestructiveFg),
						style.Hover(style.Background(theme.WithAlpha(k.Destructive, 0.9))))
				}))
				confirm.OnClick(s.act(func() {
					if !p.historyBusy {
						s.deleteHistory(p)
					}
				}))
				confirm.Style(ui.LiveOpacity(func() float32 { return dim(busy(), 0.3) })).Children(func() {
					textXS.on(ui.Text(do)).Style(style.FontFeatures("tnum"), style.NoWrap(true))
				})
			})
			out := func() string { return q().out }
			cancel := ui.ButtonBase().Key("history-delete-cancel").Style(style.NoShrink(true), style.Padding(4, 12, 4, 12)).Label(out).
				Disabled(busy)
			cancel.Style(s.inkHover(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
			cancel.OnClick(s.act(func() {
				p.confirmingDelete = false
			}))
			cancel.Children(func() {
				textXS.on(ui.Text(out))
			})
		})
	})
}

// prefsButton is the outlined button of a Preferences row, as the Cache
// tab's Clear cache is: a glyph and a word. disabled is read in bindings.
func (s *Shell) prefsButton(key, glyph, label string, disabled func() bool) ui.Element {
	return s.prefsButtonOf(key, glyph, func() string { return label }, disabled)
}

// prefsButtonOf is prefsButton with a word that changes, as the delete
// range's does as days are chosen.
func (s *Shell) prefsButtonOf(key, glyph string, label func() string, disabled func() bool) ui.Element {
	k := &s.k
	off := s.when(disabled)
	b := ui.ButtonBase().Key(key).Style(style.Padding(6, 12, 6, 12), style.Radius(rounded), style.BorderWidth(1)).Label(label).
		Disabled(off).DimDisabled(false)
	b.Style(s.themed(func() style.Attr {
		rest := theme.WithAlpha(k.MutedForeground, 0.9)
		return style.Of(style.TextColor(rest), style.BorderColor(k.Border),
			style.Hover(style.TextColor(k.Foreground), style.BorderColor(theme.WithAlpha(k.Border, 0.8))),
			style.Disabled(style.TextColor(rest), style.BorderColor(k.Border)))
	}))
	b.Style(ui.LiveOpacity(func() float32 { return dim(off(), 0.3) })).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(icon(glyph)).Style(style.FontSize(12))
			textXS.on(ui.Text(label))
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
			s.forgetUnder("history-imported")
			if ranged {
				s.toast("Deleted "+plural(n, "play"), toastInfo, "")
				return
			}
			s.toast("Listening history deleted", toastInfo, "")
		})
	})
}
