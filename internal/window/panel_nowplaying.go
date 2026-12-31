package window

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPanel(panelNowPlaying, (*Shell).nowPlayingPanel) }

// The panel about the song that is playing (aria.fm-0hrx.7): its artwork,
// name and heart, then a card for each thing there is to say about it: the
// lyrics' current lines, its artist, its credits, and what plays next. It
// stands in the queue panel's place (panels.go) and is built from that
// panel's parts. The cards stand from track to track: while a song's lyrics
// and credits are read they hold their places as skeletons, and a song with
// none says so in the card, its link grayed (aria.fm-tuis,
// reported in-app: the cards vanished and flashed back at every track).

const (
	// nowLyricLines is how many lines of the lyrics the card holds: the one
	// being sung and the three after it.
	nowLyricLines = 4
	// nowCredits is how many people the credits card names before "Show
	// all".
	nowCredits = 3
)

// nowLyricSize is a line of the lyrics card: 15px in a line 1.7 of that.
var nowLyricSize = textSize{15, 25.5}

// nowPanel is what the panel keeps while it stands.
type nowPanel struct {
	// lyricRoom is the width the lyrics card's lines were laid out at,
	// 0 before the first layout (aria.fm-f9em).
	lyricRoom float32
	// fetched is whether the queue has been read for this opening, as the
	// queue panel reads it once when it opens: the last card is its first
	// row.
	fetched bool
	// pressedIn is whether the last press was in the panel: a move of the
	// page that follows one closes it (nowPlayingOpened).
	pressedIn bool
	// uri is the song the rest was read for. lyDone and crDone are
	// whether its lyrics and its credits are known; until then their cards
	// are skeletons, and a failed read is known as none. What was read
	// stands while it is read again: closing the credits dialog forgets
	// the credits.
	uri    string
	lyDone bool
	crDone bool
	// lyFailed and crFailed: the last read of each failed, which is not
	// the song having none; housekeeping reads it again (retryReads,
	// aria.fm-dpa4.14).
	lyFailed, crFailed bool
	ly                 *types.Lyrics
	credits            *types.TrackCredits
	// startMs is when each line of ly starts, and synced whether they are
	// times a line can be followed by.
	startMs []int
	synced  bool
	// aboutH is the height the artist card's second part had when it last
	// showed an answer (nowAbout), kept from song to song.
	aboutH float32
}

func nowPanelState(s *Shell) *nowPanel {
	return featureState(s, "now-playing", func() *nowPanel { return &nowPanel{} })
}

func (s *Shell) nowPlayingPanel() {
	st := nowPanelState(s)
	open := s.when(func() bool { return s.nowPlayingOpen })
	// The panel is found at the next launch as it was left: open or shut,
	// whoever opened or shut it.
	ui.Watch(open, func(on, _ bool) {
		if p := s.uiPrefs; p != nil && p.file.NowPlayingOpen != on {
			s.saveUIPrefs()
		}
	})
	// The panel mounts as it opens and unmounts as it closes.
	ui.Show(open, func() { s.nowPlayingOpened(st) })
}

// nowPlayingOpened is the panel while it is open.
func (s *Shell) nowPlayingOpened(st *nowPanel) {
	k := &s.k
	ui.OnCleanup(func() { st.fetched, st.pressedIn = false, false })
	if !st.fetched {
		st.fetched = true
		// Read as the launch reads it, without a word if it can't be: a
		// queue that can't be read is a card with nothing to say.
		s.seedQueue()
	}
	// A link in the panel that opens a page closes the panel where it lies
	// over the page it opened: a move of the page after a press in the
	// panel, or while the keyboard is in it (v0.11 compared the moves
	// before and after drawing the panel, its handlers run as it drew).
	// Docked beside the page it stays, as the queue does (aria.fm-hscg).
	var panel ui.Element
	started := false
	ui.Watch(bind(s, func() int { return s.nav.gen }), func(gen, prev int) {
		if !started {
			started = true
			return
		}
		if gen != prev && !s.docked() && (st.pressedIn || panel.FocusWithin()) {
			s.showPanel("")
			s.touch()
		}
	})
	s.sidePanel("now-playing-panel", func() {
		panel = ui.Column().Key("now-playing-in").Style(style.Grow(1), style.MinHeight(0)).
			OnPressInside(func() { st.pressedIn = true }).OnPressOutside(func() { st.pressedIn = false })
		panel.Children(func() {
			ui.Row().Style(style.NoShrink(true), style.Padding(12, 16, 12, 16), style.Justify(style.SpaceBetween), style.Align(style.Center),
				style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					head := s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })
					ui.Icon(icon("panel-right")).Style(style.FontSize(14), style.TextColor(head))
					textSM.on(ui.Text("Now playing")).Style(style.FontWeight(500), style.TextColor(head))
				})
				s.panelClose("close-now-playing", "Close now playing", func() { s.showPanel("") })
			})
			// The body takes no room for the scroll bar, which floats in
			// its right padding: the artwork is square across the body's
			// width, and room taken only while the cards scroll made a
			// song with a long artist card draw its artwork 10 smaller,
			// and everything under it 10 higher, than the song before.
			// Room kept all the time left the column off center
			// (aria.fm-89i0).
			body := ui.ScrollView().Key("now-playing-body")
			body.Style(style.Grow(1), style.MinHeight(0), style.Padding(16))
			body.Children(func() {
				ui.DynamicOn(s.text(func() string {
					if t := s.st.track; t != nil {
						return t.URI
					}
					return ""
				}), func(uri string) {
					t := s.st.track
					if uri == "" || t == nil {
						s.emptyState("now-playing-empty", nil, 0, "Nothing playing.", "", func() {
							s.findSomething("find", func() {
								s.lyricsOpen = false
								s.nav.reset("search")
							})
						})
						return
					}
					s.nowPlayingSong(st, t)
				})
			})
		})
	})
}

// nowRead takes what has been read about t into st: its lyrics and its
// credits, each known once its read is done. The panel's bindings call it
// before they read st, as the v0.11 panel did once a frame.
func (s *Shell) nowRead(st *nowPanel, t *types.Track) {
	if st.uri != t.URI {
		*st = nowPanel{fetched: st.fetched, pressedIn: st.pressedIn, uri: t.URI, lyricRoom: st.lyricRoom, aboutH: st.aboutH}
	}
	if s.readsWait() {
		return
	}
	ly, lyDone, lyErr := load(s, "lyrics:"+t.URI, func(b Backend) (*types.Lyrics, error) { return b.GetLyrics(t.URI) })
	credits, crDone, crErr := load(s, "credits:"+t.URI, func(b Backend) (*types.TrackCredits, error) {
		return b.GetTrackCredits(t.URI)
	})
	if lyDone {
		st.lyFailed = lyErr != nil
		if lyErr != nil {
			ly = nil
		}
		if !st.lyDone || st.ly != ly {
			st.ly, st.lyDone = ly, true
			st.startMs, st.synced = lyricTimes(ly)
		}
	}
	if crDone {
		st.crFailed = crErr != nil
		if crErr != nil {
			credits = nil
		}
		st.credits, st.crDone = credits, true
	}
}

// nowPlayingSong is the panel with a song in it, made again when the song
// changes.
func (s *Shell) nowPlayingSong(st *nowPanel, t *types.Track) {
	k := &s.k
	ui.Column().Key("now-song").Children(func() {
		art := ui.Box().Key("now-art").Style(style.Width(style.Fill), style.AspectRatio(1), style.Radius(roundSM), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })))
		s.art.onScreen(artURL(t.Album.Images, "large"))
		bmp := bind(s, func() *ui.Bitmap { return s.art.get(artURL(t.Album.Images, "large")) })
		art.Children(func() {
			o := imgFade(func() bool { return bmp() != nil })
			ui.DynamicOn(bmp, func(b *ui.Bitmap) {
				if b != nil {
					ui.Image(b).Fit(ui.Cover).Style(barFill, ui.LiveOpacity(o))
				}
			})
		})
		ui.Row().Key("now-title").Style(style.Margin(14, 0, 0, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				textLG.on(ui.Text(t.Name)).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.SingleLine(true), style.MinWidth(0),
					style.AlignSelf(style.Start), style.MaxWidth(style.Percent(100))).Tooltip(t.Name)
				s.artistLinks("now-artists", t.Artists, s.tokenOf(&k.MutedForeground), "", true, s.openArtistMenu)
				s.nowAutoplay()
			})
			s.trackHeart("now-like", t, 16, 4)
		})
		// Each card stands from the start, in its place and at its height,
		// and fills in as what it says is read: none of them comes and goes
		// with the track, which pushed the rest about.
		next, none := "Next in queue", "Nothing is queued after this song."
		if t.IsEpisode() {
			s.nowEpisode(t)
			next, none = "Next", "Nothing is queued after this episode."
		} else {
			s.nowLyrics(st, t)
			if len(t.Artists) > 0 {
				s.nowArtist(st, &t.Artists[0])
			}
			s.nowCredits(st, t)
		}
		never := func() bool { return false }
		s.nowCard("now-next", next, "Open queue", "Open queue", never, func() { s.showPanel(panelQueue) }, func() {
			ui.DynamicOn(s.text(func() string {
				if q := queueState(s).q; q != nil && len(q.Queue) > 0 {
					return q.Queue[0].URI
				}
				return ""
			}), func(uri string) {
				q := queueState(s).q
				if uri == "" || q == nil || len(q.Queue) == 0 {
					textSM.on(ui.Text(none)).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					return
				}
				textSM.on(ui.Column()).Children(func() {
					s.trackRow("next-row", &q.Queue[0], trackRowOpts{dense: true, onPlay: s.playQueueAt})
				})
			})
		})
	})
}

// nowAutoplay is the line under the artists while the songs are ones picked
// to follow a list that ran out: that they are, and what the picks are
// based on where that has a name (aria.fm-0hrx.20). Nothing is drawn
// otherwise.
func (s *Shell) nowAutoplay() {
	k := &s.k
	ui.Show(s.when(func() bool { return s.autoplayOn }), func() {
		ui.Row().Key("now-autoplay").Style(style.Margin(4, 0, 0, 0), style.MinWidth(0)).Children(func() {
			muted := s.color(func() style.Color { return k.MutedForeground })
			ui.DynamicOn(s.text(func() string { return s.autoplayName }), func(name string) {
				if name == "" {
					textXS.on(ui.Text("Autoplay")).Style(style.TextColor(muted))
					return
				}
				// The space before the name is a margin of a space's width:
				// a text's own trailing space takes none (artistLinks).
				textXS.on(ui.Text("Autoplay · based on")).Style(style.TextColor(muted), style.NoShrink(true), style.Margin(0, spaceWidth(textXS.px), 0, 0))
				textXS.on(ui.Text(name).Key("based-on")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.SingleLine(true), style.MinWidth(0))
			})
		})
	})
}

// nowCard is one card of the panel: what it is about, in the small capitals
// the panels head their sections with, the link to the whole of it, and the
// card's own lines.
//
// linkOff grays the link out, for a card with nothing to open; it follows
// the state.
func (s *Shell) nowCard(key, title, link, linkLabel string, linkOff func() bool, onLink func(), body func()) {
	k := &s.k
	ui.Column().Key(key).Style(style.Margin(12, 0, 0, 0), style.Padding(14), style.Radius(roundMD), style.BorderWidth(1), s.raised(),
		style.BorderColor(s.color(func() style.Color { return k.Border }))).Children(func() {
		ui.Row().Key("head").Style(style.Margin(0, 0, 10, 0), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			text10.on(ui.Text(strings.ToUpper(title))).Style(style.LetterSpacing(1), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
			b := ui.ButtonBase().Key("link").Group().Label(linkLabel).Disabled(bind(s, linkOff)).DimDisabled(false)
			b.Style(style.NoShrink(true), s.themed(func() style.Attr {
				if linkOff() {
					return style.Of(style.Cursor(style.CursorNotAllowed), style.Opacity(0.4))
				}
				return style.Of()
			}))
			b.OnClick(s.act(func() {
				if !linkOff() {
					onLink()
				}
			}))
			b.Children(func() {
				textXS.on(ui.Text(link)).Style(s.themed(func() style.Attr {
					if linkOff() {
						return style.TextColor(k.MutedForeground)
					}
					return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
				}))
			})
		})
		body()
	})
}

// nowLyrics is the lyrics card: the line being sung and the ones after it,
// or the song's first lines where the lyrics are not timed. The card keeps
// the height of its four lines whatever it holds, so what is under it
// never moves. A long line wraps, and the card holds the whole lines that
// fit in it, never one cut short (aria.fm-0hrx.29).
//
// The lines are made again when what they say changes: as the next line
// starts, which a timer wakes the card for, as the song is sought or
// paused, and as the card's width changes.
func (s *Shell) nowLyrics(st *nowPanel, t *types.Track) {
	c := ui.Current()
	k := &s.k
	none := bind(s, func() bool {
		s.nowRead(st, t)
		return st.ly == nil || len(st.ly.Lines) == 0
	})
	s.nowCard("now-lyrics", "Lyrics", "Show lyrics", "Show lyrics", none, s.openLyrics, func() {
		col := ui.Column().Key("lines").Style(style.Height(nowLyricLines * nowLyricSize.line))
		size := col.Size()
		wake := ui.NewSignal(0)
		// active is the line being sung, -1 before the first or for lyrics
		// that are not timed, and the next line's index.
		active := func() (int, int) {
			if !st.synced {
				return -1, -1
			}
			a := findActiveLine(st.startMs, s.st.positionMs(c.Now()))
			return a, a + 1
		}
		// The card changes when the next line starts, and not before.
		var cancel func()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
		ui.Watch(bind(s, func() nowLyricWake {
			wake.Get()
			s.nowRead(st, t)
			_, next := active()
			if !s.st.playing || next < 0 || next >= len(st.startMs) {
				return nowLyricWake{}
			}
			return nowLyricWake{next: next, taken: s.st.clk.takenAt, on: true}
		}), func(v, _ nowLyricWake) {
			if cancel != nil {
				cancel()
				cancel = nil
			}
			if !v.on {
				return
			}
			pos := s.st.positionMs(c.Now())
			cancel = c.After(max(time.Duration(st.startMs[v.next]-pos)*time.Millisecond, lyricsTick), func() { wake.Set(wake.Peek() + 1) })
		})
		shown := bind(s, func() string {
			wake.Get()
			s.nowRead(st, t)
			// The width the lines were given last: more than nowLyricRoom
			// when the panel has no scroll bar (aria.fm-f9em).
			if w := size.Get().Width; w > 0 {
				st.lyricRoom = w
			}
			ly := st.ly
			if ly == nil || len(ly.Lines) == 0 {
				switch {
				case !st.lyDone:
					return nowLyricsReading
				case st.lyFailed:
					return nowLyricsFailed
				}
				return nowLyricsNone
			}
			a, _ := active()
			lines, sung := nowLyricWindow(ly.Lines, a)
			room := st.lyricRoom
			if room <= 0 {
				room = nowLyricRoom
			}
			lines = nowLyricFit(lines, func(line string) int { return nowLyricRows(line, room) })
			flag := "0"
			if sung {
				flag = "1"
			}
			return flag + strings.Join(lines, "\x00")
		})
		col.Children(func() {
			ui.DynamicOn(shown, func(key string) {
				switch key {
				case nowLyricsReading:
					// Still being read, or there are none: the card keeps
					// its four lines' height either way, so nothing under it
					// moves when the answer comes.
					s.nowSkeletonLines("line", nowLyricLines, nowLyricSize.line, 14, []float32{70, 85, 60, 75})
					return
				case nowLyricsNone:
					nowLyricSize.on(ui.Text("Lyrics aren't available for this song.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					return
				case nowLyricsFailed:
					nowLyricSize.on(ui.Text(nowLyricsFailedLine)).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					return
				}
				sung := key[0] == '1'
				for i, line := range strings.Split(key[1:], "\x00") {
					tok := func() style.Color { return k.MutedForeground }
					if sung && i == 0 {
						tok = func() style.Color { return k.Foreground }
					}
					nowLyricSize.on(ui.Text(line).Key(i)).Style(style.TextColor(s.color(tok)), style.MinWidth(0), style.MaxLines(nowLyricLines))
				}
			})
		})
	})
}

// The lyrics card's keys for what it holds when it holds no lines: they
// start with neither "0" nor "1", as the keys of lines do.
const (
	nowLyricsReading = "\x01"
	nowLyricsNone    = "\x02"
	nowLyricsFailed  = "\x03"
)

// nowLyricsFailedLine and nowCreditsFailedLine are what the cards say while
// their song's read fails: it is read again, and the song may well have
// them (aria.fm-dpa4.14).
const (
	nowLyricsFailedLine  = "Lyrics couldn't load. Trying again…"
	nowCreditsFailedLine = "Credits couldn't load. Trying again…"
)

// nowLyricWake is the next line the lyrics card waits for, from the clock
// taken when: on is false when it waits for none.
type nowLyricWake struct {
	next  int
	taken time.Time
	on    bool
}

// nowLyricRows is how many rows line wraps to in the lyrics card, room
// wide: its height wrapped over its height on one row, both measured as
// the line is drawn, in the body's tracking. A row is the line's own, not
// a Latin "Ag"'s: a fallback font's (Hangul, say) is taller, and over the
// Latin one it counted a line in two rows as three (aria.fm-f9em).
func nowLyricRows(line string, room float32) int {
	attrs := style.Of(style.Font(fontFor(nowLyricSize.px)), style.FontSize(nowLyricSize.px), style.LetterSpacing(bodyTracking))
	row := ui.ShapeText(line, attrs, 0).Height
	h := ui.ShapeText(line, attrs, room).Height
	return max(1, int(math.Round(float64(h/max(row, 1)))))
}

// lyricTimes is when each of ly's lines starts, and whether those are times
// a line can be followed by: the lyrics say they are timed by the line and
// a line after the first has one, as the lyrics view asks (page_lyrics.go).
func lyricTimes(ly *types.Lyrics) (startMs []int, synced bool) {
	if ly == nil {
		return nil, false
	}
	startMs = make([]int, len(ly.Lines))
	for i := range ly.Lines {
		ms, _ := strconv.Atoi(ly.Lines[i].StartTimeMs)
		startMs[i] = ms
		synced = synced || i > 0 && ms > 0
	}
	return startMs, synced && ly.SyncType == "LINE_SYNCED"
}

// nowLyricRoom is the width a line of the lyrics card has: the panel's,
// less its border and the body's padding, and the card's padding and
// border.
const nowLyricRoom = panelW - 1 - 2*16 - 2*14 - 2

// nowLyricFit is the first of lines, in order, whose wrapped rows (as rows
// counts them) fill the card's nowLyricLines and no more. The first line
// is always kept: a line longer than the card shows as much as fits.
func nowLyricFit(lines []string, rows func(string) int) []string {
	used := 0
	for i, line := range lines {
		used += rows(line)
		if used > nowLyricLines && i > 0 {
			return lines[:i]
		}
	}
	return lines
}

// nowLyricWindow is the lines the lyrics card shows: from the active line
// on, leaving out the blank ones, four at most. sung says the first of
// them is the line being sung. Before the first line starts, and for lyrics
// with no times, they are the song's first lines and none is being sung.
func nowLyricWindow(all []types.LyricsLine, active int) (lines []string, sung bool) {
	for i := max(active, 0); i < len(all) && len(lines) < nowLyricLines; i++ {
		words := strings.TrimSpace(all[i].Words)
		if words == "" {
			continue
		}
		if len(lines) == 0 {
			sung = i == active
		}
		lines = append(lines, words)
	}
	return lines, sung
}

// nowArtist is the card about the song's first artist: the picture, the
// name, and how many listen in a month once that is known. The line for
// the number keeps its room while it is not. Under them is what is said of
// the artist (nowAbout).
func (s *Shell) nowArtist(st *nowPanel, a *types.Artist) {
	k := &s.k
	if a.ID == "" {
		return
	}
	id := a.ID
	never := func() bool { return false }
	s.nowCard("now-artist", "About the artist", "Open artist", "Open artist "+a.Name, never, func() {
		s.hintArtist(a)
		s.navArtist(id)
	}, func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			pic := ui.Box().Key("pic").Style(style.Width(48), style.Height(48), style.NoShrink(true), style.Radius(roundFull), style.Overflow(style.Clip),
				style.Background(s.color(func() style.Color { return k.Secondary })))
			picURL := s.text(func() string {
				if s.readsWait() {
					return ""
				}
				full, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
				if full == nil {
					return ""
				}
				return artURL(full.Images, "small")
			})
			s.art.onScreenAt(picURL)
			bmp := bind(s, func() *ui.Bitmap {
				if u := picURL(); u != "" {
					return s.art.get(u)
				}
				return nil
			})
			pic.Children(func() {
				o := imgFade(func() bool { return bmp() != nil })
				ui.DynamicOn(bmp, func(b *ui.Bitmap) {
					if b != nil {
						ui.Image(b).Fit(ui.Cover).Style(style.Width(48), style.Height(48), ui.LiveOpacity(o))
					}
				})
			})
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				textSM.on(ui.Text(a.Name)).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.SingleLine(true), style.MinWidth(0))
				said := s.text(func() string {
					if s.readsWait() {
						return ""
					}
					listeners, _, _ := load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
					if listeners > 0 {
						return comma(int(listeners)) + " monthly listeners"
					}
					return ""
				})
				text11.on(ui.Text(said).Key("listeners")).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.LineHeight(16/text11.px),
					style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0), style.Height(16))
			})
		})
		s.nowAbout(st, a)
	})
}

// nowCredit is one person on the credits card and what they did.
type nowCredit struct{ name, did string }

// nowCreditsOf is the people the credits card names: the first under each
// heading, in the headings' order, then the rest in theirs, three in all.
// What one did is the narrower word where the credits have it ("vocal
// producer") and the heading where they do not.
func nowCreditsOf(credits *types.TrackCredits) []nowCredit {
	var first, rest []nowCredit
	for _, role := range credits.Roles {
		for i, a := range role.Artists {
			if a.Name == "" {
				continue
			}
			did := role.Title
			if len(a.Subroles) > 0 {
				did = strings.Join(a.Subroles, ", ")
			}
			if did != "" {
				did = strings.ToUpper(did[:1]) + did[1:]
			}
			if i == 0 {
				first = append(first, nowCredit{a.Name, did})
			} else {
				rest = append(rest, nowCredit{a.Name, did})
			}
		}
	}
	all := append(first, rest...)
	return all[:min(len(all), nowCredits)]
}

// nowCredits is the credits card. "Show all" opens the credits dialog.
// While the credits are read it holds three people's places as skeletons;
// a song with none says so, and "Show all" is grayed.
func (s *Shell) nowCredits(st *nowPanel, t *types.Track) {
	k := &s.k
	read := bind(s, func() nowCreditsShown {
		s.nowRead(st, t)
		return nowCreditsShown{done: st.crDone, failed: st.crFailed, credits: st.credits}
	})
	people := func(v nowCreditsShown) []nowCredit {
		if v.credits == nil {
			return nil
		}
		return nowCreditsOf(v.credits)
	}
	none := func() bool { return len(people(read())) == 0 }
	s.nowCard("now-credits", "Credits", "Show all", "Show all credits", none, func() { s.requestCredits(t) }, func() {
		ui.Column().Style(style.Gap(8)).Children(func() {
			ui.DynamicOn(read, func(v nowCreditsShown) {
				all := people(v)
				switch {
				case !v.done:
					for i := range nowCredits {
						ui.Column().Key(i).Style(style.Gap(2)).Children(func() {
							s.nowSkeletonLines("name", 1, text13.line, 11, []float32{[]float32{45, 55, 38}[i]})
							s.nowSkeletonLines("did", 1, textXS.line, 9, []float32{25})
						})
					}
				case len(all) == 0 && v.failed:
					textSM.on(ui.Text(nowCreditsFailedLine)).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
				case len(all) == 0:
					textSM.on(ui.Text("No credits for this song.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
				default:
					for i, p := range all {
						ui.Column().Key(i).Style(style.Gap(2)).Children(func() {
							text13.on(ui.Text(p.name)).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.SingleLine(true), style.MinWidth(0))
							if p.did != "" {
								textXS.on(ui.Text(p.did)).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0))
							}
						})
					}
				}
			})
		})
	})
}

// nowCreditsShown is what the credits card is made for: whether the
// credits are known, and which they are.
type nowCreditsShown struct {
	done, failed bool
	credits      *types.TrackCredits
}

// nowSkeletonLines is n rows of text yet to come, each a line tall with a
// bar thick wide, at widths percent of the card (the skeletons' Secondary,
// as skeletonRows draws them).
func (s *Shell) nowSkeletonLines(key string, n int, line, thick float32, widths []float32) {
	bar := s.color(func() style.Color { return theme.WithAlpha(s.k.Secondary, 0.6) })
	for i := range n {
		ui.Row().Key(key+itoa(i)).Style(style.Height(line), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Height(thick), style.Width(style.Percent(widths[i%len(widths)])), style.Radius(roundFull), style.Background(bar))
		})
	}
}

// nowPlayingButton opens and closes the panel: the last of the bar's panel
// buttons.
func (s *Shell) nowPlayingButton(key string, size, pad float32) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.Radius(rounded), style.NoShrink(true)).Label("Toggle now playing").Tooltip("Now playing")
	b.OnClick(s.act(func() {
		s.togglePanel(panelNowPlaying)
		s.moreOpen = false
	}))
	b.Children(func() {
		ui.Icon(icon("panel-right")).Style(style.FontSize(size), s.inkOf(func() style.Color { return k.MutedForeground }, func() style.Color { return k.Foreground }))
	})
}

// playStarted is a play asked for in this window becoming the song that
// plays. With the preference on it opens the panel, unless another panel
// is open: the queue is not taken away from whoever is playing from it.
// Nothing else opens the panel but its button, so one shut by hand stays
// shut through a pause and through the songs that follow on their own.
func (s *Shell) playStarted() {
	if s.openNowOnPlay && s.openPanel() == "" {
		s.showPanel(panelNowPlaying)
	}
}

// openNowPlayingRow is the preference playStarted reads, in Preferences,
// General. It is the window's own, so it is kept with the sidebar and the
// zoom (uiprefs.go) and waits on no read of the backend's settings.
func (s *Shell) openNowPlayingRow() {
	s.prefsRow("open-now-playing", "Open Now playing when playback starts",
		"Off by default. The panel also opens from its button in the bar, and stays as you left it.", func() {
			s.toggleSwitch("open-now-playing-toggle", func() bool { return s.openNowOnPlay }, "Open Now playing when playback starts", s.act(func() {
				s.openNowOnPlay = !s.openNowOnPlay
				s.saveUIPrefs()
			}))
		})
}
