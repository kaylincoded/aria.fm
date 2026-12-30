package app

import (
	"encoding/json"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/pkg/types"
)

// Presses on Next and Previous while this computer plays, ahead of the
// player (aria.fm-dpa4.1).
//
// A press shows the song it goes to at once, at 0:00 with the spinner, the
// way Spotifast does (its intent track): the next row of the queue, or the
// song played before within three seconds of a song's start, the player's
// own rule for Previous. The bar waited for the player or the Web API
// before, and the Web API's answers lag the player: in a burst of skips the
// bar walked back through songs already skipped.
//
// The first press of a burst goes to the player at once; the rest go as
// one run once the presses stop. The player starts a load for every skip,
// and every load that gets far enough asks the service for the song's audio
// key: a burst asked for one key per press, and the service refused them for
// half a minute. Sent together, the skips replace each other's loads
// before any reaches its key.
//
// While the presses are ahead of the player, polls naming another song are
// not published. The intent ends when a poll names the song it went to,
// when the player loads a song it did not ask for, when playback leaves
// this computer, or when nothing has been heard for skipHoldIdle with no
// load under way.

const (
	// skipBurstGap: a press this soon after the last one is part of its
	// burst.
	skipBurstGap = 450 * time.Millisecond
	// skipFlushAfter: the rest of a burst goes this long after its last
	// press.
	skipFlushAfter = 250 * time.Millisecond
	// skipHoldIdle: an intent ends after this long with no press, no word
	// from the player and no load under way.
	skipHoldIdle = 8 * time.Second
	// skipRestartAfterMs: Previous past this far into a song starts it again
	// (the player library's handle_prev).
	skipRestartAfterMs = 3000
	// playedKeep is how many songs the history Previous steps back through
	// keeps.
	playedKeep = 50
)

// played is a song that played here, for Previous to step back to.
type played struct {
	track types.Track
	// queued: it was queued by hand. The player steps back only through
	// the songs of the list it plays (the player pushes only context and
	// autoplay tracks to its previous tracks), so these are not stepped
	// back to.
	queued bool
}

// skipIntent is the presses ahead of the player. Guarded by App.mu.
type skipIntent struct {
	active bool
	// seq is the songs in the order the player moves through them: those
	// it steps back to, the song playing when the intent began, and the
	// queue after it. at is the song shown and sent the one the player was
	// last told to go to, both places in seq; known is false once a press
	// went where seq does not say.
	seq      []types.Track
	at, sent int
	// start is where in seq the song playing at the intent's start is, and
	// queued the places in seq of songs queued by hand.
	start      int
	queued     map[int]bool
	known      bool
	restarting bool // a Previous that starts the song again is still to go out
	// extra is presses past what seq knows, not yet sent: + Next, - Previous.
	extra int
	// blocked are places in seq the bar does not show: songs marked
	// explicit with explicit content off, which the app moves off as soon
	// as they start.
	blocked map[int]bool
	// heard: the player said it moved to the song shown (track-changed).
	// moved: a press moved the song or started it again, so until heard
	// the player is at its start.
	heard, moved bool
	lastPress    time.Time
	lastWord     time.Time
	flushGen     uint64
	flushing     bool
	// base is the state the intent began from: what its published states
	// are made of.
	base types.PlaybackState
	// gen tells this intent from a later one; ahead is whether the
	// player's songs past seq were read (skip_ahead.go): 0 not yet, 1
	// being read, 2 read. endAt is at when a press first went past seq,
	// and beyond the presses past it since, sent or not.
	gen           uint64
	ahead         int
	endAt, beyond int
}

// skipLocal is a press on Next (dir 1) or Previous (dir -1) with this
// computer playing. It reports false when the press is not one it handles,
// and the caller sends it as before.
func (a *App) skipLocal(dir int) (handled bool, err error) {
	// Soloist standing in is the service's own app playing, which loads songs
	// its own way: its presses go as they did.
	if a.librespot == nil || a.standIn() != nil || !a.localActive() {
		return false, nil
	}
	now := a.now()
	a.mu.Lock()
	in := &a.skip
	burst := in.active && now.Sub(in.lastPress) < skipBurstGap
	if !in.active {
		a.beginSkipLocked(now)
	}
	a.stepSkipLocked(dir, now)
	in.lastPress, in.lastWord = now, now
	shown := a.shownSkipLocked()
	// Starting the song again is a seek: nothing loads, and the player
	// says only "seeked", never playing, so a load shown here would spin
	// until it timed out.
	load := shown != nil && !in.restarting
	var gen uint64
	if burst {
		in.flushGen++
		gen = in.flushGen
		in.flushing = true
	}
	a.mu.Unlock()

	defer a.readSkipAhead()
	a.emitEvent(SkipPressed{})
	if shown != nil {
		// Loading first, so the bar takes the song as one loading, at its
		// start, and never runs its clock.
		if load {
			a.emitEvent(SkipShown{URI: shown.Item.URI})
		}
		a.emitEvent(PlaybackChanged{shown})
		a.pushMPRISState(shown)
	}
	if burst {
		after := a.skipAfter
		if after == nil {
			after = func(d time.Duration, f func()) { time.AfterFunc(d, f) }
		}
		after(skipFlushAfter, func() { a.flushSkips(gen) })
		return true, nil
	}
	if err := a.sendSkipsNow(); err != nil {
		a.endSkip("the player did not take the skip")
		return false, err
	}
	return true, nil
}

// beginSkipLocked starts an intent from the song published as playing.
// Caller holds mu.
func (a *App) beginSkipLocked(now time.Time) {
	in := &a.skip
	a.skipSerial++
	*in = skipIntent{active: true, lastPress: now, lastWord: now, gen: a.skipSerial}
	if a.lastState == nil || a.lastState.Item == nil {
		return
	}
	in.base = *a.lastState
	cur := *a.lastState.Item
	for _, p := range a.played {
		if !p.queued {
			in.seq = append(in.seq, p.track)
		}
	}
	in.at = len(in.seq)
	in.sent, in.start = in.at, in.at
	in.seq = append(in.seq, cur)
	in.known = true
	ahead, queuedAt := aheadOf(a.queueSnap, cur)
	off := a.explicitOff()
	for i, t := range ahead {
		at := len(in.seq)
		if off && t.Explicit {
			if in.blocked == nil {
				in.blocked = map[int]bool{}
			}
			in.blocked[at] = true
		}
		if queuedAt[i] {
			if in.queued == nil {
				in.queued = map[int]bool{}
			}
			in.queued[at] = true
		}
		in.seq = append(in.seq, t)
	}
}

// aheadOf is the songs q has after cur, and which of them were queued by
// hand, by their place in the result. A snapshot read for cur has them all;
// one read for a song before cur still has those after cur in it, which
// is what lets a press soon after a burst see ahead before the queue has
// been read again. A snapshot without cur says nothing.
func aheadOf(q *types.Queue, cur types.Track) ([]types.Track, map[int]bool) {
	if q == nil {
		return nil, nil
	}
	from := -1
	if q.CurrentlyPlaying != nil && sameSong(*q.CurrentlyPlaying, cur.URI, cur.Name) {
		from = 0
	} else {
		for i, t := range q.Queue {
			if sameSong(t, cur.URI, cur.Name) {
				from = i + 1
				break
			}
		}
	}
	if from < 0 {
		return nil, nil
	}
	queued := map[int]bool{}
	for _, i := range q.QueuedAt {
		if i >= from && i < len(q.Queue) {
			queued[i-from] = true
		}
	}
	return q.Queue[from:], queued
}

// stepSkipLocked moves the song shown one press in dir. Caller holds mu.
func (a *App) stepSkipLocked(dir int, now time.Time) {
	in := &a.skip
	if !in.known {
		in.extra += dir
		in.beyond += dir
		return
	}
	if dir < 0 && a.shownPositionLocked() >= skipRestartAfterMs {
		// The player starts the song again; the next Previous steps back.
		in.restarting, in.moved = true, true
		in.heard = false
		in.base.ProgressMs = 0
		return
	}
	i := in.at + dir
	for i >= 0 && i < len(in.seq) && in.blocked[i] {
		i += dir
	}
	if i < 0 || i >= len(in.seq) {
		in.known = false // past what is known: the player decides
		in.extra += dir
		in.endAt, in.beyond = in.at, dir
		return
	}
	in.at = i
	in.heard, in.moved = false, true
}

// shownPositionLocked is how far into the song shown the player is: the
// player's own position once it plays the song an intent went to, and the
// start of it before. Caller holds mu.
func (a *App) shownPositionLocked() int {
	in := &a.skip
	if in.at == in.sent && !in.restarting && (in.heard || !in.moved) {
		if in.at < len(in.seq) {
			if ms, ok := a.localPositionForLocked(a.localPos.uri, in.seq[in.at].DurationMs); ok && a.isShownLocked(a.localPos.uri) {
				return ms
			}
		}
	}
	return 0
}

// isShownLocked reports whether uri is the song shown. Caller holds mu.
func (a *App) isShownLocked(uri string) bool {
	in := &a.skip
	if !in.known || in.at >= len(in.seq) {
		return false
	}
	return sameSong(in.seq[in.at], uri, "")
}

// shownSkipLocked is the state the bar shows for the intent: the song it
// went to, at its start. Nil when the song is not known. Caller holds mu.
func (a *App) shownSkipLocked() *types.PlaybackState {
	in := &a.skip
	if !in.known || in.at >= len(in.seq) || in.base.Item == nil {
		return nil
	}
	ps := in.base
	t := in.seq[in.at]
	ps.Item = &t
	ps.ProgressMs = 0
	return &ps
}

// sendSkipsNow tells the player to go where the intent shows. One skip
// after another, with nothing between, so that each load is replaced
// before it asks for a key.
func (a *App) sendSkipsNow() error {
	a.mu.Lock()
	in := &a.skip
	restart := in.restarting
	in.restarting = false
	n := in.at - in.sent + in.extra
	in.sent, in.extra = in.at, 0
	a.mu.Unlock()
	if restart {
		if err := a.librespot.Prev(); err != nil {
			return err
		}
	}
	if n > 0 {
		// A Next off the end of the list stops the player: that stop is
		// the list running out (listRanOut), not the silent stop.
		a.noteAdvance()
	}
	for ; n > 0; n-- {
		if err := a.librespot.Next(); err != nil {
			return err
		}
	}
	for ; n < 0; n++ {
		if err := a.librespot.Prev(); err != nil {
			return err
		}
	}
	return nil
}

// flushSkips sends the rest of a burst, unless a later press put it off.
func (a *App) flushSkips(gen uint64) {
	a.mu.Lock()
	in := &a.skip
	if !in.active || !in.flushing || in.flushGen != gen {
		a.mu.Unlock()
		return
	}
	in.flushing = false
	in.lastWord = a.now()
	a.mu.Unlock()
	if err := a.sendSkipsNow(); err != nil {
		playbackLog.Warn("the rest of a burst of skips did not go out", "err", err)
		a.endSkip("the player did not take the skips")
	}
}

// endSkip ends the intent; the polls and the player have the bar again.
func (a *App) endSkip(why string) {
	a.mu.Lock()
	was := a.skip.active
	a.skip = skipIntent{}
	a.mu.Unlock()
	if was {
		playbackLog.Debug("skip intent ended", "why", why)
		a.reconcilePlayback()
	}
}

// skipHolds reports whether a poll answering ps is kept from the bar: the
// presses are ahead of it. A poll naming the song shown ends the intent.
func (a *App) skipHolds(ps *types.PlaybackState) bool {
	a.mu.Lock()
	in := &a.skip
	if !in.active {
		a.mu.Unlock()
		return false
	}
	now := a.now()
	switch {
	case ps == nil || ps.Item == nil:
		a.mu.Unlock()
		return true // nothing to say about the song yet
	case a.ariaDeviceID != "" && ps.Device.ID != "" && ps.Device.ID != a.ariaDeviceID:
		a.mu.Unlock()
		a.endSkip("playback moved to another device")
		return false
	case !in.flushing && in.at == in.sent && !in.restarting && in.known && in.at < len(in.seq) &&
		sameSong(in.seq[in.at], ps.Item.URI, ps.Item.Name):
		a.landSkipLocked()
		a.mu.Unlock()
		a.endSkip("the service caught up")
		return false
	case !in.known && !in.flushing && in.heard && sameSong(*ps.Item, a.loadedTrack, a.loadedName):
		a.mu.Unlock()
		a.endSkip("the service names the song the player went to")
		return false
	case a.loadingURI == "" && !in.flushing && now.Sub(in.lastWord) >= skipHoldIdle:
		a.mu.Unlock()
		a.endSkip("nothing heard")
		return false
	}
	a.mu.Unlock()
	return true
}

// skipHeard takes the player's word that it moved to a song
// (player:track-changed).
func (a *App) skipHeard(payload string) {
	var p struct{ Track, Name string }
	if json.Unmarshal([]byte(payload), &p) != nil || p.Track == "" {
		return
	}
	a.mu.Lock()
	in := &a.skip
	if !in.active {
		a.mu.Unlock()
		return
	}
	in.lastWord = a.now()
	settled := !in.flushing && in.at == in.sent && !in.restarting
	switch {
	case !in.known:
		in.heard = settled
		a.mu.Unlock()
		return
	case in.at < len(in.seq) && sameSong(in.seq[in.at], p.Track, p.Name):
		in.heard = true
		a.mu.Unlock()
		return
	case !settled || a.passedLocked(p.Track, p.Name):
		a.mu.Unlock()
		return // a song on the way: the skips after it are still going out
	}
	a.mu.Unlock()
	// The player went somewhere the intent did not: it knows better.
	a.endSkip("the player went to another song")
}

// passedLocked reports whether a song the player moved to lies between
// where the intent began and the song shown: one of the loads a burst
// replaces. Caller holds mu.
func (a *App) passedLocked(uri, name string) bool {
	in := &a.skip
	lo, hi := in.start, in.at
	if lo > hi {
		lo, hi = hi, lo
	}
	for i := lo; i <= hi && i < len(in.seq); i++ {
		if sameSong(in.seq[i], uri, name) {
			return true
		}
	}
	return false
}

// notePlayed adds the song that was playing to the history Previous steps
// back through, as the bar moves on to another. Caller holds mu.
func (a *App) notePlayedLocked(prev *types.Track) {
	if prev == nil {
		return
	}
	if a.skipLanded {
		// landSkipLocked has written the history up to the new song.
		a.skipLanded = false
		return
	}
	queued := false
	if q := a.queueSnap; q != nil {
		for _, i := range q.QueuedAt {
			if i >= 0 && i < len(q.Queue) && q.Queue[i].URI == prev.URI {
				queued = true
			}
		}
	}
	a.played = append(a.played, played{track: *prev, queued: queued})
	if len(a.played) > playedKeep {
		a.played = a.played[len(a.played)-playedKeep:]
	}
}

// noteQueueSnap keeps the queue last read, which the next press walks.
func (a *App) noteQueueSnap(q *types.Queue) {
	a.mu.Lock()
	a.queueSnap = q
	a.mu.Unlock()
}

// noteLoading keeps which song the player is loading, from its own word,
// until it plays it, pauses, stops or gives up.
func (a *App) noteLoading(payload string) {
	var p struct{ Kind, Track string }
	if json.Unmarshal([]byte(payload), &p) != nil || p.Kind != "loading" {
		return
	}
	a.mu.Lock()
	if a.loadingURI != p.Track {
		a.noteLeftLocked(a.loadingURI, "")
	}
	a.loadingURI = p.Track
	if a.skip.active {
		a.skip.lastWord = a.now()
	}
	a.mu.Unlock()
	a.watchKeysHeld()
}

// loadSettled is the player's word that a load is over.
func (a *App) loadSettled() {
	a.mu.Lock()
	a.loadingURI = ""
	if a.skip.active {
		a.skip.lastWord = a.now()
	}
	a.mu.Unlock()
}

// sameSong reports whether t is the song the player names by uri, or by
// name where the service names it by another id (isLoadedLocked).
func sameSong(t types.Track, uri, name string) bool {
	if uri != "" && (t.URI == uri || trackID(t.URI) == trackID(uri)) {
		return true
	}
	return name != "" && t.Name == name
}

// skipKnown reports whether presses are ahead of the player with the song
// they go to known: the songs between are not the bar's to act on.
func (a *App) skipKnown() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.skip.active && a.skip.known
}

// skipExpire ends an intent nothing has been heard of for skipHoldIdle,
// with no load under way, between polls.
func (a *App) skipExpire() {
	a.mu.RLock()
	in := a.skip
	idle := in.active && !in.flushing && a.loadingURI == "" && a.now().Sub(in.lastWord) >= skipHoldIdle
	a.mu.RUnlock()
	if idle {
		a.endSkip("nothing heard")
	}
}

// skipLeftHere ends the intent when an answer finds playback on another
// device: the presses were this computer's.
func (a *App) skipLeftHere(ps *types.PlaybackState) {
	a.mu.RLock()
	gone := a.skip.active && ps != nil && ps.Device.ID != "" && a.ariaDeviceID != "" && ps.Device.ID != a.ariaDeviceID
	a.mu.RUnlock()
	if gone {
		a.endSkip("playback moved to another device")
	}
}

// landSkipLocked writes the history Previous steps back through as the
// player has it once an intent lands: every song it moved past on the way
// is one it steps back to, and a step back took one off. The bar's move to
// the new song, which comes next, adds nothing more. Caller holds mu.
func (a *App) landSkipLocked() {
	in := &a.skip
	if !in.known || in.at >= len(in.seq) {
		return
	}
	var out []played
	for i := 0; i < in.at; i++ {
		out = append(out, played{track: in.seq[i], queued: in.queued[i]})
	}
	if len(out) > playedKeep {
		out = out[len(out)-playedKeep:]
	}
	a.played = out
	a.skipLanded = true
}

// skipMuffles reports whether a player event is of a song a burst is on
// its way past: one of the loads the later skips replace. Passed on, its
// playing would start the bar's clock on the song shown, which is not the
// one sounding. Spotifast drops such events by their play request; the
// intent knows them by their song. Unknown targets muffle nothing.
func (a *App) skipMuffles(eventType int, payload string) bool {
	switch eventType {
	case librespot.EventPlayerPlaying, librespot.EventPlayerPaused, librespot.EventPlayerTrackChanged, librespot.EventPlayerOther:
	default:
		return false
	}
	var p struct{ Track, Name string }
	if json.Unmarshal([]byte(payload), &p) != nil || p.Track == "" {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	in := &a.skip
	if !in.active || !in.known || in.at >= len(in.seq) {
		return false
	}
	t := in.seq[in.at]
	if sameSong(t, p.Track, p.Name) || in.heard && p.Track == a.loadedTrack {
		return false
	}
	return true
}
