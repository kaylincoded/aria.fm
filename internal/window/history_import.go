package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
)

// Bringing in the listening history the music service keeps
// (aria.fm-wl67.5): the row in Preferences ▸ History, and the card a Stats
// page with nothing to show opens on. Both take the files dropped on them.

// historyRequestURL is where an account's owner asks for their data.
const historyRequestURL = "https://www.spotify.com/account/privacy/"

// How long the wait is depends on the package asked for. The quick one,
// "Account data", is no use here: it covers a year and has no track ids.
const (
	historyAskFor  = `Ask for "Extended streaming history" on your Spotify privacy page.`
	historyWait    = "It can take up to 30 days to arrive; Spotify emails you when it's ready."
	historyNotThis = `"Account data" takes about 5 days, but it covers only the past year and can't be imported.`
)

// chooseImportFiles asks the listener which files to import, and returns
// none when they back out. main sets it (EnableFileDialogs); without it
// files can still be dropped.
var chooseImportFiles func() ([]string, error)

// historyImportRow is the row in Preferences. Once something has been
// imported it says what, and otherwise which file it takes. Under it is the
// way to come by that file.
func (s *Shell) historyImportRow() {
	if chooseImportFiles == nil {
		return
	}
	about := bind(s, func() string {
		im, done, err := load(s, "history-imported", func(b Backend) (history.Imported, error) { return b.HistoryImported() })
		if !done || err != nil || im.Plays == 0 {
			return `Choose the "Extended streaming history" zip Spotify sent you, or drop it here.`
		}
		return "Last import " + time.UnixMilli(im.AtMs).Format("Jan 2, 2006") + " · " + plural(im.Plays, "play") +
			" back to " + time.UnixMilli(im.FirstMs).Format("Jan 2006") + ". A newer download adds only what is missing."
	})
	over := ui.NewSignal(false)
	drop := ui.Column().Key("import-history-drop").Style(style.Radius(rounded),
		style.Background(s.color(func() style.Color {
			if over.Get() {
				return theme.WithAlpha(s.k.Primary, 0.12)
			}
			return theme.WithAlpha(s.k.Primary, 0)
		})))
	s.takesHistory(drop, over)
	drop.Children(func() {
		ui.DynamicOn(about, func(desc string) {
			s.prefsRow("import-history", "Import from Spotify", desc, func() {
				s.prefsButtonOf("history-import", "upload", s.importLabel("Import"), func() bool { return s.importing }).
					OnClick(s.act(s.chooseHistory))
			})
		})
	})
	s.prefsRow("request-history", "Request your data", historyAskFor+" "+historyWait+" "+historyNotThis, func() {
		s.prefsButton("history-request", "external-link", "Request", func() bool { return false }).
			OnClick(s.act(func() { openLink(historyRequestURL) }))
	})
}

// importLabel is what a button that imports reads: label, or that an
// import is under way.
func (s *Shell) importLabel(label string) func() string {
	return bind(s, func() string {
		if s.importing {
			return "Importing…"
		}
		return label
	})
}

// takesHistory makes el take dropped files as a history to import. over is
// set while files are held over it.
func (s *Shell) takesHistory(el ui.Element, over *ui.Signal[bool]) {
	el.OnFileDragOver(func(on bool) { over.Set(on) })
	el.OnFileDrop(func(files []string) {
		over.Set(false)
		s.importHistory(files)
		s.touch()
	})
}

// chooseHistory asks which files to import and imports them, beside the
// main thread: the system's dialog waits on the listener.
func (s *Shell) chooseHistory() {
	choose := chooseImportFiles
	if s.importing || choose == nil {
		return
	}
	s.importing = true
	background(func() {
		paths, err := choose()
		s.update(func() {
			s.importing = false
			if err != nil {
				s.toast(formatError(err, "Couldn't open the file dialog"), toastError, "")
				return
			}
			s.importHistory(paths)
		})
	})
}

// importHistory reads the history in the files at paths into the log, and
// has the pages that had read the log read it again.
func (s *Shell) importHistory(paths []string) {
	if s.importing || len(paths) == 0 {
		return
	}
	s.importing = true
	epoch := s.epoch
	background(func() {
		res, err := s.b.ImportHistory(paths)
		s.update(func() {
			s.importing = false
			if s.epoch != epoch {
				return
			}
			// A failed import can have stored a part of it.
			for _, read := range []string{"stats:", "own:", "history-count", "history-imported"} {
				s.forgetUnder(read)
			}
			if err != nil {
				s.toast(formatError(err, "Couldn't import the history"), toastError, "")
				return
			}
			s.toast(importedWords(res), toastInfo, "")
		})
	})
}

// importedWords says what an import came to.
func importedWords(res history.ImportResult) string {
	var said []string
	switch {
	case res.Read == 0:
		said = append(said, "There were no plays in it to import")
	case res.Added == 0:
		said = append(said, "Nothing new: the history already has "+plural(res.Read, "play")+" from it")
	case res.FirstMs > 0:
		said = append(said, "Imported "+plural(res.Added, "play")+", back to "+time.UnixMilli(res.FirstMs).Format("Jan 2006"))
	default:
		said = append(said, "Imported "+plural(res.Added, "play"))
	}
	if res.Unread > 0 {
		said = append(said, plural(res.Unread, "entry", "entries")+" couldn't be read")
	}
	return strings.Join(said, ". ")
}

// statsFirstDay is the Overview before there is anything to show: the
// Empty frame of the Stats canvas. The way to bring years of listening in,
// beside what happens without it.
func (s *Shell) statsFirstDay() {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	ink := s.color(func() style.Color { return k.Foreground })
	cols := bind(s, func() int {
		if s.statsInner() >= 720 {
			return 2
		}
		return 1
	})
	pad := bind(s, func() style.Edges {
		p := at(s.winW >= bpSM, 32, 20)
		return style.Pad(p, p, p, p)
	})
	eyebrow := func(t string) {
		text10.on(ui.Text(t)).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(muted))
	}
	heading := func(t string) {
		text2XL.on(ui.Text(t)).Style(style.FontWeight(300), style.TextColor(ink))
	}
	words := func(t string, color func() style.Color) {
		textSM.on(ui.Text(t)).Style(style.LineHeight(1.6), style.MaxWidth(460), style.TextColor(color))
	}
	card := func(key string) ui.Element {
		return ui.Column().Key(key).Style(style.MinWidth(0), style.Padding(pad), style.Gap(16), style.Radius(16), style.BorderWidth(1))
	}
	ui.Column().Key("stats-first-day").Style(style.Columns(func() style.TrackList { return style.Repeat(cols(), style.Fr(1)) }), style.Gap(12)).Children(func() {
		over := ui.NewSignal(false)
		drop := card("stats-import").Style(style.BorderStyle(style.Dashed), style.BorderColor(s.color(func() style.Color {
			if over.Get() {
				return k.Primary
			}
			return theme.WithAlpha(k.MutedForeground, 0.5)
		})))
		s.takesHistory(drop, over)
		drop.Children(func() {
			eyebrow("IMPORT")
			heading("Drop your Spotify listening history here")
			words("Have your Spotify data already? Drop the zip here, or the folder it unpacks to.", ink)
			words("Don't have it yet? "+historyAskFor+" "+historyWait, muted)
			words(historyNotThis, muted)
			ui.Row().Style(style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
				if chooseImportFiles != nil {
					s.prefsButtonOf("stats-import-choose", "upload", s.importLabel("Choose files"), func() bool { return s.importing }).
						OnClick(s.act(s.chooseHistory))
				}
				s.prefsButton("stats-import-request", "external-link", "Request it from Spotify", func() bool { return false }).
					OnClick(s.act(func() { openLink(historyRequestURL) }))
			})
		})
		here := card("stats-already-here").Style(style.BorderColor(s.color(func() style.Color { return k.Border })))
		here.Children(func() {
			eyebrow("ALREADY HERE")
			heading("Nothing here yet.")
			words("Play a song and it appears when it ends.", ink)
			words("The history aria.fm gathers is stored on this computer and nowhere else. Spotify keeps its own record, which aria.fm does not change. You can export aria.fm's copy, delete any part of it, or turn recording off in Preferences.", muted)
		})
	})
}
