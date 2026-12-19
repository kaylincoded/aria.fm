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

// nowPanel is what the panel keeps between frames.
type nowPanel struct {
	// lyricRoom is the width the lyrics card's lines were laid out at,
	// 0 before the first layout (aria.fm-f9em).
	lyricRoom float32
	// fetched is whether the queue has been read for this opening, as the
	// queue panel reads it once when it opens: the last card is its first
	// row.
	fetched bool
	// uri is the song the rest was read for. lyDone and crDone are
	// whether its lyrics and its credits are known; until then their cards
	// are skeletons, and a failed read is known as none. What was read
	// stands while it is read again: closing the credits dialog forgets
	// the credits.
	uri     string
	lyDone  bool
	crDone  bool
	ly      *types.Lyrics
	credits *types.TrackCredits
	// startMs is when each line of ly starts, and synced whether they are
	// times a line can be followed by.
	startMs []int
	synced  bool
}

func nowPanelState(s *Shell) *nowPanel {
	return featureState(s, "now-playing", func() *nowPanel { return &nowPanel{} })
}

func (s *Shell) nowPlayingPanel(w float32) {
	k := &s.k
	st := nowPanelState(s)
	// The panel is found at the next launch as it was left: open or shut,
	// whoever opened or shut it.
	if p := s.uiPrefs; p != nil && p.file.NowPlayingOpen != s.nowPlayingOpen {
		s.saveUIPrefs()
	}
	if !s.nowPlayingOpen {
		st.fetched = false
		return
	}
	if !st.fetched {
		st.fetched = true
		// Read as the launch reads it, without a word if it can't be: a
		// queue that can't be read is a card with nothing to say.
		s.seedQueue()
	}
	// A link in the panel that opens a page closes the panel, which lies
	// over the page it opened.
	moves := s.nav.gen
	s.sidePanel("now-playing-panel", func() {
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.NoShrink(true), style.Padding(12, 16, 12, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("panel-right")).Style(style.FontSize(14), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Now playing")).Style(style.FontWeight(500), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			})
			b := ui.ButtonBase().Key("close-now-playing").Style(style.Padding(4), style.Radius(rounded)).Label("Close now playing")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			b.OnClick(func() {
				s.showPanel("")
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("x")).Style(style.FontSize(16), style.TextColor(ink))
			})
		})
		body := ui.ScrollView().Key("now-playing-body").Style(style.Grow(1), style.MinHeight(0), style.Padding(16, 16, 16, 16))
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		body.PaddingEnd(16 + s.gutterWhileOverflowing("now-playing-body", body))
		t := s.st.track
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t == nil {
			body.Children(func() {
				s.emptyState("now-playing-empty", nil, 0, "Nothing playing.", "", func() {
					// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					b := ui.ButtonBase().Key("find").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull), style.Background(k.Card), style.BorderWidth(1)).Label("Find something to play")
					border := k.Border
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						border = theme.WithAlpha(k.MutedForeground, 0.4)
					}
					// TODO(mygo 1.0): this handler changes s.lyricsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						s.lyricsOpen = false
						s.nav.reset("search")
					})
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					b.BorderColor(border).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						textSM.on(ui.Text("Find something to play")).Style(style.TextColor(k.Foreground))
					})
				})
			})
			return
		}
		body.Children(func() { s.nowPlayingSong(st, t, w) })
	})
	if s.nav.gen != moves {
		s.showPanel("")
	}
}

// nowPlayingSong is the panel with a song in it.
func (s *Shell) nowPlayingSong(st *nowPanel, t *types.Track, w float32) {
	k := &s.k
	ui.Column().Key("now-song").Children(func() {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		art := ui.Box().Key("now-art").Style(style.Width(style.Fill), style.AspectRatio(1), style.Radius(roundSM), style.Overflow(style.Clip), style.Background(k.Secondary))
		bmp := s.art.get(artURL(t.Album.Images, "large"))
		o := imgFade(art, bmp != nil)
		art.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp != nil {
				// TODO(mygo 1.0): .Opacity(o) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(o))
			}
		})
		ui.Row().Key("now-title").Style(style.Margin(14, 0, 0, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textLG.on(ui.Text(t.Name)).Style(style.TextColor(k.Foreground), style.SingleLine(true), style.MinWidth(0))
				s.artistLinks("now-artists", t.Artists, k.MutedForeground, "", s.openArtistMenu)
				s.nowAutoplay()
			})
			s.likeButton("now-like", t.ID, 16, 4)
		})
		// Each card stands from the first frame, in its place and at its
		// height, and fills in as what it says is read: none of them comes
		// and goes with the track, which pushed the rest about.
		ly, lyDone, lyErr := load(s, "lyrics:"+t.URI, func(b Backend) (*types.Lyrics, error) { return b.GetLyrics(t.URI) })
		credits, crDone, crErr := load(s, "credits:"+t.URI, func(b Backend) (*types.TrackCredits, error) {
			return b.GetTrackCredits(t.URI)
		})
		if st.uri != t.URI {
			*st = nowPanel{fetched: st.fetched, uri: t.URI, lyricRoom: st.lyricRoom}
		}
		if lyDone {
			if lyErr != nil {
				ly = nil
			}
			if !st.lyDone || st.ly != ly {
				st.ly, st.lyDone = ly, true
				st.startMs, st.synced = lyricTimes(ly)
			}
		}
		if crDone {
			if crErr != nil {
				credits = nil
			}
			st.credits, st.crDone = credits, true
		}
		s.nowLyrics(st)
		if len(t.Artists) > 0 {
			s.nowArtist(&t.Artists[0])
		}
		s.nowCredits(st, t)
		q := queueState(s).q
		s.nowCard("now-next", "Next in queue", "Open queue", "Open queue", false, func() { s.showPanel(panelQueue) }, func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q == nil || len(q.Queue) == 0 {
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Nothing is queued after this song.")).Style(style.TextColor(k.MutedForeground))
				return
			}
			textSM.on(ui.Column()).Children(func() {
				s.trackRow("next-row", &q.Queue[0], trackRowOpts{dense: true, onPlay: s.playQueueAt}, w)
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
	if !s.autoplayOn {
		return
	}
	ui.Row().Key("now-autoplay").Style(style.Margin(4, 0, 0, 0), style.MinWidth(0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.autoplayName == "" {
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Autoplay")).Style(style.TextColor(k.MutedForeground))
			return
		}
		// The space before the name is a margin of a space's width: a
		// text's own trailing space takes none (artistLinks).
		// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text("Autoplay · based on")).Style(style.TextColor(k.MutedForeground), style.NoShrink(true), style.Margin(0, spaceWidth(textXS.px), 0, 0))
		// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(s.autoplayName).Key("based-on")).Style(style.TextColor(k.Foreground), style.SingleLine(true), style.MinWidth(0))
	})
}

// nowCard is one card of the panel: what it is about, in the small capitals
// the panels head their sections with, the link to the whole of it, and the
// card's own lines.
//
// linkOff grays the link out, for a card with nothing to open.
func (s *Shell) nowCard(key, title, link, linkLabel string, linkOff bool, onLink func(), body func()) {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(key).Style(style.Margin(12, 0, 0, 0), style.Padding(14), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border)).Children(func() {
		ui.Row().Key("head").Style(style.Margin(0, 0, 10, 0), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(title))).Style(style.LetterSpacing(1), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)))
			b := ui.ButtonBase().Key("link").Style(style.NoShrink(true)).Label(linkLabel).Disabled(linkOff)
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if linkOff {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				b.Cursor(style.CursorNotAllowed).Style(ui.LiveOpacity(0.4))
			} else if b.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && !linkOff {
				onLink()
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				l := textXS.on(ui.Text(link)).Style(style.TextColor(ink))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() && !linkOff {
					// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
					l.Underline()
				}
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
func (s *Shell) nowLyrics(st *nowPanel) {
	c := ui.Current()
	k := &s.k
	ly := st.ly
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if ly == nil || len(ly.Lines) == 0 {
		// Still being read, or there are none: the card keeps its four
		// lines' height either way, so nothing under it moves when the
		// answer comes.
		s.nowCard("now-lyrics", "Lyrics", "Show lyrics", "Show lyrics", true, func() {}, func() {
			// TODO(mygo 1.0): .Height(nowLyricLines * nowLyricSize.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("lines").Style(style.Height(nowLyricLines * nowLyricSize.line)).Children(func() {
				if !st.lyDone {
					s.nowSkeletonLines("line", nowLyricLines, nowLyricSize.line, 14, []float32{70, 85, 60, 75})
					return
				}
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				nowLyricSize.on(ui.Text("Lyrics aren't available for this song.")).Style(style.TextColor(k.MutedForeground))
			})
		})
		return
	}
	now := c.Now()
	active := -1
	if st.synced {
		pos := s.st.positionMs(now)
		active = findActiveLine(st.startMs, pos)
		// The card changes when the next line starts, and not before.
		if next := active + 1; s.st.playing && next < len(st.startMs) {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(max(time.Duration(st.startMs[next]-pos)*time.Millisecond, lyricsTick))
		}
	}
	lines, sung := nowLyricWindow(ly.Lines, active)
	// The width the lines were given last frame: more than nowLyricRoom
	// when the panel has no scroll bar (aria.fm-f9em).
	room := st.lyricRoom
	if room <= 0 {
		room = nowLyricRoom
	}
	lines = nowLyricFit(lines, func(line string) int { return nowLyricRows(line, room) })
	s.nowCard("now-lyrics", "Lyrics", "Show lyrics", "Show lyrics", false, func() {
		s.openLyrics()
	}, func() {
		// TODO(mygo 1.0): .Height(nowLyricLines * nowLyricSize.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		col := ui.Column().Key("lines").Style(style.Height(nowLyricLines * nowLyricSize.line))
		if b := col.Bounds(); b.W > 0 && b.W != st.lyricRoom {
			st.lyricRoom = b.W
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		col.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, line := range lines {
				ink := k.MutedForeground
				if sung && i == 0 {
					ink = k.Foreground
				}
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				nowLyricSize.on(ui.Text(line).Key(i)).Style(style.TextColor(ink), style.MinWidth(0), style.MaxLines(nowLyricLines))
			}
		})
	})
}

// nowLyricRows is how many rows line wraps to in the lyrics card, room
// wide: its height wrapped over its height on one row, both measured as
// the line is drawn, in the body's tracking. A row is the line's own, not
// a Latin "Ag"'s: a fallback font's (Hangul, say) is taller, and over the
// Latin one it counted a line in two rows as three (aria.fm-f9em).
func nowLyricRows(line string, room float32) int {
	c := ui.Current()
	span := ui.Span{Text: line, Style: style.Of(style.Font(fontSans), style.FontSize(nowLyricSize.px), style.LetterSpacing(bodyTracking))}
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	_, row := c.MeasureText(0, span)
	_, h := c.MeasureText(room, span)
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
// less its border, the body's padding and the scroll bar's room, and the
// card's padding and border.
const nowLyricRoom = panelW - 1 - 2*16 - scrollGutter - 2*14 - 2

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
// the number keeps its room while it is not.
func (s *Shell) nowArtist(a *types.Artist) {
	k := &s.k
	if a.ID == "" {
		return
	}
	id := a.ID
	full, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	listeners, _, _ := load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
	s.nowCard("now-artist", "About the artist", "Open artist", "Open artist "+a.Name, false, func() {
		s.hintArtist(a)
		s.navArtist(id)
	}, func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			pic := ui.Box().Key("pic").Style(style.Width(48), style.Height(48), style.NoShrink(true), style.Radius(roundFull), style.Overflow(style.Clip), style.Background(k.Secondary))
			var bmp *ui.Bitmap
			if full != nil {
				bmp = s.art.get(artURL(full.Images, "small"))
			}
			o := imgFade(pic, bmp != nil)
			pic.Children(func() {
				if bmp != nil {
					// TODO(mygo 1.0): .Opacity(o) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Image(bmp).Fit(ui.Cover).Style(style.Width(48), style.Height(48), style.Opacity(o))
				}
			})
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text(a.Name)).Style(style.TextColor(k.Foreground), style.SingleLine(true), style.MinWidth(0))
				said := ""
				if listeners > 0 {
					said = comma(int(listeners)) + " monthly listeners"
				}
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text11.on(ui.Text(said).Key("listeners")).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.LineHeight(16/text11.px), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0), style.Height(16))
			})
		})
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
	var people []nowCredit
	if st.credits != nil {
		people = nowCreditsOf(st.credits)
	}
	s.nowCard("now-credits", "Credits", "Show all", "Show all credits", len(people) == 0, func() { s.requestCredits(t) }, func() {
		ui.Column().Style(style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case !st.crDone:
				for i := range nowCredits {
					ui.Column().Key(i).Style(style.Gap(2)).Children(func() {
						s.nowSkeletonLines("name", 1, text13.line, 11, []float32{[]float32{45, 55, 38}[i]})
						s.nowSkeletonLines("did", 1, textXS.line, 9, []float32{25})
					})
				}
			case len(people) == 0:
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("No credits for this song.")).Style(style.TextColor(k.MutedForeground))
			default:
				for i, p := range people {
					ui.Column().Key(i).Style(style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						text13.on(ui.Text(p.name)).Style(style.TextColor(k.Foreground), style.SingleLine(true), style.MinWidth(0))
						if p.did != "" {
							// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textXS.on(ui.Text(p.did)).Style(style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
						}
					})
				}
			}
		})
	})
}

// nowSkeletonLines is n rows of text yet to come, each a line tall with a
// bar thick wide, at widths percent of the card (the skeletons' Secondary,
// as skeletonRows draws them).
func (s *Shell) nowSkeletonLines(key string, n int, line, thick float32, widths []float32) {
	for i := range n {
		ui.Row().Key(key+itoa(i)).Style(style.Height(line), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .WidthPercent(widths[i%len(widths)]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.WithAlpha(s.k.Secondary, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(thick), style.Width(style.Percent(widths[i%len(widths)])), style.Radius(roundFull), style.Background(theme.WithAlpha(s.k.Secondary, 0.6)))
		})
	}
}

// nowPlayingButton opens and closes the panel: the last of the bar's panel
// buttons.
func (s *Shell) nowPlayingButton(key string, size, pad float32) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Style(style.Padding(pad), style.Radius(rounded), style.NoShrink(true)).Label("Toggle now playing").Tooltip("Now playing")
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		ink = k.Foreground
	}
	// TODO(mygo 1.0): this handler changes s.moreOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.togglePanel(panelNowPlaying)
		s.moreOpen = false
	})
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("panel-right")).Style(style.FontSize(size), style.TextColor(ink))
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
			if s.toggleSwitch("open-now-playing-toggle", s.openNowOnPlay, "Open Now playing when playback starts") {
				s.openNowOnPlay = !s.openNowOnPlay
				s.saveUIPrefs()
			}
		})
}
