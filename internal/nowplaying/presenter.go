package nowplaying

import (
	"context"
	"log"
	"sync"
	"time"
)

// jump is how far a reported position may sit from where playback would
// be by the clock before it is a seek the system has to be told about.
// The app's snapshots come from a 2s poll and are that stale at worst.
const jump = 1500 * time.Millisecond

// artTimeout bounds one cover download.
const artTimeout = 15 * time.Second

// Fetch downloads the cover at url.
type Fetch func(ctx context.Context, url string) ([]byte, error)

// track is what makes two snapshots the same entry.
type track struct {
	title, artist, album, artURL string
	duration                     time.Duration
}

// Presenter turns playback snapshots into the fewest calls on a Center:
// one Set per track, a second when its cover arrives, and a SetPlayback
// when the status changes or playback jumps. Safe for concurrent use.
type Presenter struct {
	center Center
	fetch  Fetch
	now    func() time.Time
	// artLoaded, when set, is called as each cover load ends, whatever
	// came of it: the tests wait on it.
	artLoaded func()

	mu     sync.Mutex
	closed bool
	shown  bool
	cur    track
	// art is the cover for artFor, kept across tracks: an album's tracks
	// share one.
	art    []byte
	artFor string
	// status and pos are as the center was last told, at at.
	status Status
	pos    time.Duration
	at     time.Time
}

// New makes a Presenter on center. fetch may be nil: no covers.
func New(center Center, fetch Fetch) *Presenter {
	return &Presenter{center: center, fetch: fetch, now: time.Now}
}

// Update takes the latest snapshot.
func (p *Presenter) Update(st State) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if st.Title == "" {
		// Nothing loaded here: stopped, signed out, or playing on another
		// device.
		if p.shown {
			p.center.Clear()
			p.shown = false
		}
		return
	}
	status := st.Status
	if status == StatusStopped {
		status = StatusPaused // a loaded track that isn't playing
	}
	pos := time.Duration(st.PositionMicros) * time.Microsecond
	t := track{st.Title, st.Artist, st.Album, st.ArtURL, time.Duration(st.DurationMicros) * time.Microsecond}

	if !p.shown || t != p.cur {
		p.cur, p.shown = t, true
		if p.artFor != t.artURL {
			p.art, p.artFor = nil, ""
			if t.artURL != "" && p.fetch != nil {
				go p.loadArt(t.artURL)
			}
		}
		p.set(status, pos)
		return
	}

	expected := p.expected()
	moved := pos - expected
	if moved < 0 {
		moved = -moved
	}
	switch {
	case moved > jump:
		// A seek, or the track restarted.
	case status != p.status:
		// Play or pause. The snapshot's position may be the last poll's;
		// the clock's is where the listener heard it stop.
		pos = expected
	default:
		return
	}
	p.status, p.pos, p.at = status, pos, p.now()
	p.center.SetPlayback(status, pos)
}

// expected is where playback is now by the clock, from what the center was
// last told. p.mu is held.
func (p *Presenter) expected() time.Duration {
	pos := p.pos
	if p.status == StatusPlaying {
		pos += p.now().Sub(p.at)
	}
	if d := p.cur.duration; d > 0 && pos > d {
		pos = d
	}
	return pos
}

// set shows the current track. p.mu is held.
func (p *Presenter) set(status Status, pos time.Duration) {
	p.status, p.pos, p.at = status, pos, p.now()
	p.center.Set(Info{
		Title: p.cur.title, Artist: p.cur.artist, Album: p.cur.album,
		Artwork:  p.art,
		Duration: p.cur.duration, Position: pos, Status: status,
	})
}

// loadArt fetches a cover beside the caller and shows it if its track is
// still the one showing; a cover that arrives for a track already gone is
// dropped.
func (p *Presenter) loadArt(url string) {
	if p.artLoaded != nil {
		defer p.artLoaded()
	}
	ctx, cancel := context.WithTimeout(context.Background(), artTimeout)
	data, err := p.fetch(ctx, url)
	cancel()
	if err != nil || len(data) == 0 {
		log.Printf("nowplaying: no cover for the system's Now Playing: %v", err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || !p.shown || p.cur.artURL != url {
		return
	}
	p.art, p.artFor = data, url
	p.set(p.status, p.expected())
}

// Close removes the entry; later updates are ignored.
func (p *Presenter) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	if p.shown {
		p.center.Clear()
		p.shown = false
	}
	return nil
}
