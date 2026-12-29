package app

import (
	"strings"
	"time"

	"aria.fm/pkg/types"
)

// What a queue goes on from, and adding a whole album or playlist to it
// (aria.fm-0hrx.15).

// queueAllMax is the most tracks one "Add to queue" sends. Each is a
// request of its own, made in turn so they land in order, and a playlist
// of thousands would be minutes of them.
const queueAllMax = 100

// queueContextRetryAfter is how long a name that could not be read is left
// alone. The queue is read every few seconds while something plays.
const queueContextRetryAfter = time.Minute

// likedSongsName is the name the queue gives the listener's saved tracks
// as a context, which have none of their own.
const likedSongsName = "Liked Songs"

// withContext names what the tracks behind the hand-queued ones come from:
// the album, playlist or artist that is playing. A snapshot with nothing
// behind them, or playback with no context (a bare list of tracks, as
// after autoplay took over), has none.
func (a *App) withContext(q *types.Queue) *types.Queue {
	if q == nil || len(q.Queue) <= len(q.QueuedAt) {
		return q
	}
	a.mu.RLock()
	var playing types.PlaybackContext
	if a.lastState != nil && a.lastState.Context != nil {
		playing = *a.lastState.Context
	}
	known, retry := a.queueContext, a.queueContextRetry
	a.mu.RUnlock()
	if playing.URI == "" {
		return q
	}
	if known.URI != playing.URI || (known.Name == "" && !a.now().Before(retry)) {
		known = types.QueueContext{Type: playing.Type, URI: playing.URI, Name: a.contextName(playing, q.CurrentlyPlaying)}
		a.mu.Lock()
		a.queueContext, a.queueContextRetry = known, a.now().Add(queueContextRetryAfter)
		a.mu.Unlock()
	}
	if known.Name == "" {
		// Not known: the heading goes without.
		return q
	}
	q.Context = &known
	return q
}

// contextName reads the name of a playing context. An album the playing
// track is on is named by the track; the rest are asked for. "" is a kind
// with no name to give, or a name that could not be read.
func (a *App) contextName(ctx types.PlaybackContext, playing *types.Track) string {
	id := ctx.URI[strings.LastIndexByte(ctx.URI, ':')+1:]
	switch ctx.Type {
	case "album":
		if playing != nil && playing.Album.URI == ctx.URI && playing.Album.Name != "" {
			return playing.Album.Name
		}
		if al, err := a.GetAlbum(id); err == nil && al != nil {
			return al.Name
		}
	case "playlist":
		if p, err := a.GetPlaylist(id); err == nil && p != nil {
			return p.Name
		}
	case "show":
		if playing != nil && playing.Album.URI == ctx.URI && playing.Album.Name != "" {
			return playing.Album.Name
		}
		if sh, err := a.GetShow(id); err == nil && sh != nil {
			return sh.Name
		}
	case "artist":
		if ar, err := a.GetArtist(id); err == nil && ar != nil {
			return ar.Name
		}
	case "collection":
		return likedSongsName
	}
	return ""
}

// QueueTracks adds tracks to the queue in order, as AddToQueue adds one,
// and reports how many went: the first queueAllMax of a longer list, and
// fewer when an add fails, which ends it with the error.
//
// With no live session they are parked as AddToQueue parks one. The
// tracks are already in hand, so nothing is asked for.
func (a *App) QueueTracks(tracks []types.Track) (int, error) {
	if len(tracks) > queueAllMax {
		tracks = tracks[:queueAllMax]
	}
	if len(tracks) == 0 {
		return 0, nil
	}
	a.mu.RLock()
	live := a.cloudActive
	a.mu.RUnlock()
	if !live {
		a.mu.Lock()
		a.pendingQueue = append(a.pendingQueue, tracks...)
		a.queueRetired = false
		for _, t := range tracks {
			a.noteUserQueuedLocked(t.URI)
		}
		waiting := len(a.pendingQueue)
		a.mu.Unlock()
		queueLog.Info("QueueTracks: nothing playing, parked", "tracks", len(tracks), "waiting", waiting)
		a.refreshQueue()
		return len(tracks), nil
	}
	device := a.deviceID()
	sent := 0
	var err error
	for _, t := range tracks {
		if err = a.api.AddToQueue(a.ctx, t.URI, device); err != nil {
			break
		}
		a.mu.Lock()
		a.queueRetired = false
		a.noteUserQueuedLocked(t.URI)
		a.mu.Unlock()
		sent++
	}
	if sent > 0 {
		a.refreshQueueSoon()
	}
	return sent, err
}
