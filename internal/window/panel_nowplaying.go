package window

import (
	"math"
	"strconv"
	"strings"
	"time"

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

func (s *Shell) nowPlayingPanel(c *ui.Context, w float32) {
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
	s.sidePanel(c, "now-playing-panel", func() {
		ui.Row(c).Shrink(0).PaddingX(16).PaddingY(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("panel-right")).FontSize(14).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				textSM.on(ui.Text(c, "Now playing")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			})
			b := ui.ButtonBase(c.Key("close-now-playing")).Padding(4).Radius(rounded).Label("Close now playing")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() {
				s.showPanel("")
			}
			b.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		})
		body := ui.Scroll(c.Key("now-playing-body")).Grow(1).MinHeight(0).Padding(16, 16, 16, 16)
		body.PaddingEnd(16 + s.gutterWhileOverflowing(c, "now-playing-body", body))
		t := s.st.track
		if t == nil {
			body.Children(func() {
				s.emptyState(c, "now-playing-empty", nil, 0, "Nothing playing.", "", func() {
					b := ui.ButtonBase(c.Key("find")).PaddingX(16).PaddingY(8).Radius(roundFull).
						Background(k.Card).BorderWidth(1).Label("Find something to play")
					border := k.Border
					if b.Hovered() {
						border = theme.WithAlpha(k.MutedForeground, 0.4)
					}
					if b.Clicked() {
						s.lyricsOpen = false
						s.nav.reset("search")
					}
					b.BorderColor(border).Children(func() {
						textSM.on(ui.Text(c, "Find something to play")).TextColor(k.Foreground)
					})
				})
			})
			return
		}
		body.Children(func() { s.nowPlayingSong(c, st, t, w) })
	})
	if s.nav.gen != moves {
		s.showPanel("")
	}
}

// nowPlayingSong is the panel with a song in it.
func (s *Shell) nowPlayingSong(c *ui.Context, st *nowPanel, t *types.Track, w float32) {
	k := &s.k
	ui.Column(c.Key("now-song")).Children(func() {
		art := ui.Box(c.Key("now-art")).FillWidth().AspectRatio(1).Radius(roundSM).Clip().Background(k.Secondary)
		bmp := s.art.get(artURL(t.Album.Images, "large"))
		o := imgFade(c, art, bmp != nil)
		art.Children(func() {
			if bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Opacity(o)
			}
		})
		ui.Row(c.Key("now-title")).Margin(14, 0, 0, 0).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				textLG.on(ui.Text(c, t.Name)).TextColor(k.Foreground).SingleLine().MinWidth(0)
				s.artistLinks(c, "now-artists", t.Artists, k.MutedForeground, "", s.openArtistMenu)
				s.nowAutoplay(c)
			})
			s.likeButton(c, "now-like", t.ID, 16, 4)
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
		s.nowLyrics(c, st)
		if len(t.Artists) > 0 {
			s.nowArtist(c, &t.Artists[0])
		}
		s.nowCredits(c, st, t)
		q := queueState(s).q
		s.nowCard(c, "now-next", "Next in queue", "Open queue", "Open queue", false, func() { s.showPanel(panelQueue) }, func() {
			if q == nil || len(q.Queue) == 0 {
				textSM.on(ui.Text(c, "Nothing is queued after this song.")).TextColor(k.MutedForeground)
				return
			}
			textSM.on(ui.Column(c)).Children(func() {
				s.trackRow(c, "next-row", &q.Queue[0], trackRowOpts{dense: true, onPlay: s.playQueueAt}, w)
			})
		})
	})
}

// nowAutoplay is the line under the artists while the songs are ones picked
// to follow a list that ran out: that they are, and what the picks are
// based on where that has a name (aria.fm-0hrx.20). Nothing is drawn
// otherwise.
func (s *Shell) nowAutoplay(c *ui.Context) {
	k := &s.k
	if !s.autoplayOn {
		return
	}
	ui.Row(c.Key("now-autoplay")).Margin(4, 0, 0, 0).MinWidth(0).Children(func() {
		if s.autoplayName == "" {
			textXS.on(ui.Text(c, "Autoplay")).TextColor(k.MutedForeground)
			return
		}
		// The space before the name is a margin of a space's width: a
		// text's own trailing space takes none (artistLinks).
		textXS.on(ui.Text(c, "Autoplay · based on")).TextColor(k.MutedForeground).Shrink(0).
			Margin(0, spaceWidth(c, textXS.px), 0, 0)
		textXS.on(ui.Text(c.Key("based-on"), s.autoplayName)).TextColor(k.Foreground).SingleLine().MinWidth(0)
	})
}

// nowCard is one card of the panel: what it is about, in the small capitals
// the panels head their sections with, the link to the whole of it, and the
// card's own lines.
//
// linkOff grays the link out, for a card with nothing to open.
func (s *Shell) nowCard(c *ui.Context, key, title, link, linkLabel string, linkOff bool, onLink func(), body func()) {
	k := &s.k
	ui.Column(c.Key(key)).Margin(12, 0, 0, 0).Padding(14).Radius(roundMD).BorderWidth(1).BorderColor(k.Border).Children(func() {
		ui.Row(c.Key("head")).Margin(0, 0, 10, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			text10.on(ui.Text(c, strings.ToUpper(title))).LetterSpacing(1).TextColor(theme.WithAlpha(k.MutedForeground, 0.8))
			b := ui.ButtonBase(c.Key("link")).Shrink(0).Label(linkLabel).Disabled(linkOff)
			ink := k.MutedForeground
			if linkOff {
				b.Cursor(ui.CursorNotAllowed).Opacity(0.4)
			} else if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() && !linkOff {
				onLink()
			}
			b.Children(func() {
				l := textXS.on(ui.Text(c, link)).TextColor(ink)
				if b.Hovered() && !linkOff {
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
func (s *Shell) nowLyrics(c *ui.Context, st *nowPanel) {
	k := &s.k
	ly := st.ly
	if ly == nil || len(ly.Lines) == 0 {
		// Still being read, or there are none: the card keeps its four
		// lines' height either way, so nothing under it moves when the
		// answer comes.
		s.nowCard(c, "now-lyrics", "Lyrics", "Show lyrics", "Show lyrics", true, func() {}, func() {
			ui.Column(c.Key("lines")).Height(nowLyricLines * nowLyricSize.line).Children(func() {
				if !st.lyDone {
					s.nowSkeletonLines(c, "line", nowLyricLines, nowLyricSize.line, 14, []float32{70, 85, 60, 75})
					return
				}
				nowLyricSize.on(ui.Text(c, "Lyrics aren't available for this song.")).TextColor(k.MutedForeground)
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
	lines = nowLyricFit(lines, func(line string) int { return nowLyricRows(c, line, room) })
	s.nowCard(c, "now-lyrics", "Lyrics", "Show lyrics", "Show lyrics", false, func() {
		s.openLyrics()
	}, func() {
		col := ui.Column(c.Key("lines")).Height(nowLyricLines * nowLyricSize.line)
		if b := col.Bounds(); b.W > 0 && b.W != st.lyricRoom {
			st.lyricRoom = b.W
			c.Invalidate()
		}
		col.Children(func() {
			for i, line := range lines {
				ink := k.MutedForeground
				if sung && i == 0 {
					ink = k.Foreground
				}
				nowLyricSize.on(ui.Text(c.Key(i), line)).TextColor(ink).MinWidth(0).MaxLines(nowLyricLines)
			}
		})
	})
}

// nowLyricRows is how many rows line wraps to in the lyrics card, room
// wide: its height wrapped over its height on one row, both measured as
// the line is drawn, in the body's tracking. A row is the line's own, not
// a Latin "Ag"'s: a fallback font's (Hangul, say) is taller, and over the
// Latin one it counted a line in two rows as three (aria.fm-f9em).
func nowLyricRows(c *ui.Context, line string, room float32) int {
	span := ui.Span{Text: line, Font: fontSans, Size: nowLyricSize.px, LetterSpacing: bodyTracking}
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
func (s *Shell) nowArtist(c *ui.Context, a *types.Artist) {
	k := &s.k
	if a.ID == "" {
		return
	}
	id := a.ID
	full, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	listeners, _, _ := load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
	s.nowCard(c, "now-artist", "About the artist", "Open artist", "Open artist "+a.Name, false, func() {
		s.hintArtist(a)
		s.navArtist(id)
	}, func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			pic := ui.Box(c.Key("pic")).Size(48, 48).Shrink(0).Radius(roundFull).Clip().Background(k.Secondary)
			var bmp *ui.Bitmap
			if full != nil {
				bmp = s.art.get(artURL(full.Images, "small"))
			}
			o := imgFade(c, pic, bmp != nil)
			pic.Children(func() {
				if bmp != nil {
					ui.Image(c, bmp).Size(48, 48).Fit(ui.Cover).Opacity(o)
				}
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				textSM.on(ui.Text(c, a.Name)).TextColor(k.Foreground).SingleLine().MinWidth(0)
				said := ""
				if listeners > 0 {
					said = comma(int(listeners)) + " monthly listeners"
				}
				text11.on(ui.Text(c.Key("listeners"), said)).Font(fontMono).FontFeatures("tnum").LineHeight(16 / text11.px).
					TextColor(k.MutedForeground).SingleLine().MinWidth(0).Height(16)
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
func (s *Shell) nowCredits(c *ui.Context, st *nowPanel, t *types.Track) {
	k := &s.k
	var people []nowCredit
	if st.credits != nil {
		people = nowCreditsOf(st.credits)
	}
	s.nowCard(c, "now-credits", "Credits", "Show all", "Show all credits", len(people) == 0, func() { s.requestCredits(t) }, func() {
		ui.Column(c).Gap(8).Children(func() {
			switch {
			case !st.crDone:
				for i := range nowCredits {
					ui.Column(c.Key(i)).Gap(2).Children(func() {
						s.nowSkeletonLines(c, "name", 1, text13.line, 11, []float32{[]float32{45, 55, 38}[i]})
						s.nowSkeletonLines(c, "did", 1, textXS.line, 9, []float32{25})
					})
				}
			case len(people) == 0:
				textSM.on(ui.Text(c, "No credits for this song.")).TextColor(k.MutedForeground)
			default:
				for i, p := range people {
					ui.Column(c.Key(i)).Gap(2).Children(func() {
						text13.on(ui.Text(c, p.name)).TextColor(k.Foreground).SingleLine().MinWidth(0)
						if p.did != "" {
							textXS.on(ui.Text(c, p.did)).TextColor(k.MutedForeground).SingleLine().MinWidth(0)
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
func (s *Shell) nowSkeletonLines(c *ui.Context, key string, n int, line, thick float32, widths []float32) {
	for i := range n {
		ui.Row(c.Key(key + itoa(i))).Height(line).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Height(thick).WidthPercent(widths[i%len(widths)]).Radius(roundFull).
				Background(theme.WithAlpha(s.k.Secondary, 0.6))
		})
	}
}

// nowPlayingButton opens and closes the panel: the last of the bar's panel
// buttons.
func (s *Shell) nowPlayingButton(c *ui.Context, key string, size, pad float32) {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Radius(rounded).Shrink(0).Label("Toggle now playing").Tooltip("Now playing")
	ink := k.MutedForeground
	if b.Hovered() {
		ink = k.Foreground
	}
	if b.Clicked() {
		s.togglePanel(panelNowPlaying)
		s.moreOpen = false
	}
	b.Children(func() { ui.Icon(c, icon("panel-right")).FontSize(size).TextColor(ink) })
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
func (s *Shell) openNowPlayingRow(c *ui.Context) {
	s.prefsRow(c, "open-now-playing", "Open Now playing when playback starts",
		"Off by default. The panel also opens from its button in the bar, and stays as you left it.", func() {
			if s.toggleSwitch(c, "open-now-playing-toggle", s.openNowOnPlay, "Open Now playing when playback starts") {
				s.openNowOnPlay = !s.openNowOnPlay
				s.saveUIPrefs()
			}
		})
}
