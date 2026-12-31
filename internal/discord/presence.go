package discord

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"
	"unicode/utf8"
)

// clientID is the Discord application aria.fm shows as, linked in by the
// release build:
//
//	-ldflags "-X aria.fm/internal/discord.clientID=…"
//
// ARIA_DISCORD_CLIENT_ID overrides it, for testing.
var clientID string

// ClientID is the application this build shows as, and whether it has one.
func ClientID() (string, bool) {
	id := clientID
	if v := os.Getenv("ARIA_DISCORD_CLIENT_ID"); v != "" {
		id = v
	}
	return id, id != ""
}

// Activity is a Rich Presence activity, as SET_ACTIVITY takes it.
type Activity struct {
	Type       int         `json:"type"`
	Details    string      `json:"details,omitempty"`
	State      string      `json:"state,omitempty"`
	Timestamps *Timestamps `json:"timestamps,omitempty"`
	Assets     *Assets     `json:"assets,omitempty"`
}

// Timestamps are unix milliseconds; with both, Discord draws a progress bar.
type Timestamps struct {
	Start int64 `json:"start,omitempty"`
	End   int64 `json:"end,omitempty"`
}

// Assets are the activity's picture: an https address works as an image key.
type Assets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
}

// ActivityListening is the "Listening to" activity type.
const ActivityListening = 2

// Listening is the activity for a track playing now: title as details,
// artists as state, the cover with the album under it, and start and end
// times placed so Discord's bar shows progressMs of durationMs at now.
func Listening(title, artists, album, coverURL string, durationMs, progressMs int64, now time.Time) *Activity {
	a := &Activity{Type: ActivityListening, Details: field(title), State: field(artists)}
	if durationMs > 0 {
		start := now.UnixMilli() - max(progressMs, 0)
		a.Timestamps = &Timestamps{Start: start, End: start + durationMs}
	}
	if coverURL != "" || album != "" {
		a.Assets = &Assets{LargeImage: coverURL, LargeText: field(album)}
		if coverURL == "" {
			a.Assets = nil
		}
	}
	return a
}

// field fits a string to Discord's limits: 2 to 128 characters. A
// one-character title is padded; an empty one stays empty (omitted).
func field(s string) string {
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) < 2 {
		return s + " "
	}
	if utf8.RuneCountInString(s) > 128 {
		r := []rune(s)
		return string(r[:127]) + "…"
	}
	return s
}

// same reports whether b would show as a: the same words and picture, and
// a bar that moved less than slack (the clock between polls).
func same(a, b *Activity) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Type != b.Type || a.Details != b.Details || a.State != b.State {
		return false
	}
	if (a.Assets == nil) != (b.Assets == nil) || (a.Assets != nil && *a.Assets != *b.Assets) {
		return false
	}
	if (a.Timestamps == nil) != (b.Timestamps == nil) {
		return false
	}
	if a.Timestamps != nil {
		const slack = 2500
		d := a.Timestamps.Start - b.Timestamps.Start
		if d > slack || d < -slack || a.Timestamps.End-a.Timestamps.Start != b.Timestamps.End-b.Timestamps.Start {
			return false
		}
	}
	return true
}

// State is where the presence stands, for Preferences.
type State int

const (
	// Off: the listener has not turned it on.
	Off State = iota
	// Waiting: on, but Discord is not running (or not reachable).
	Waiting
	// Showing: connected; User says as whom.
	Showing
	// Refused: Discord refused this build's application.
	Refused
)

// Status is the presence's state and the account it shows on.
type Status struct {
	State State
	User  string
}

// Presence keeps Discord showing the activity it is given. Run it on its
// own goroutine; the other methods may be called from any.
type Presence struct {
	ClientID string
	// PID is the process the activity belongs to; Discord clears it when
	// that process exits.
	PID int
	// Dial opens the IPC connection; tests replace it.
	Dial func() (io.ReadWriteCloser, error)
	// MinInterval spaces updates: Discord takes about five every twenty
	// seconds and drops the rest, so updates in between are coalesced and
	// the latest is sent.
	MinInterval time.Duration
	// RetryEvery is how often to look for Discord while it is not running.
	RetryEvery time.Duration
	// RefreshEvery is how often an unchanged activity is set again.
	RefreshEvery time.Duration
	// OnChange is called after Status changes.
	OnChange func()
	// Log hears what the listener does not need to see.
	Log func(msg string, args ...any)

	wake chan struct{}
	done chan struct{}

	mu      sync.Mutex
	enabled bool
	want    *Activity
	status  Status
	stop    context.CancelFunc
}

// NewPresence returns a presence for the application clientID.
func NewPresence(clientID string) *Presence {
	return &Presence{
		ClientID:     clientID,
		PID:          os.Getpid(),
		Dial:         dial,
		MinInterval:  4 * time.Second,
		RetryEvery:   15 * time.Second,
		RefreshEvery: time.Minute,
		wake:         make(chan struct{}, 1),
	}
}

// Set is the activity to show, nil for none (paused, stopped).
func (p *Presence) Set(a *Activity) {
	p.mu.Lock()
	p.want = a
	p.mu.Unlock()
	p.poke()
}

// SetEnabled turns the presence on or off. Off clears it and lets go of
// the connection.
func (p *Presence) SetEnabled(on bool) {
	p.mu.Lock()
	p.enabled = on
	p.mu.Unlock()
	p.poke()
}

// Status is where the presence stands.
func (p *Presence) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *Presence) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Presence) setStatus(s Status) {
	p.mu.Lock()
	moved := p.status != s
	p.status = s
	p.mu.Unlock()
	if moved && p.OnChange != nil {
		p.OnChange()
	}
}

func (p *Presence) log(msg string, args ...any) {
	if p.Log != nil {
		p.Log(msg, args...)
	}
}

// Start runs the presence until Stop.
func (p *Presence) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.stop = cancel
	p.done = make(chan struct{})
	done := p.done
	p.mu.Unlock()
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
}

// Stop clears the activity, closes the connection and waits a moment for
// that to happen: it runs as aria.fm quits.
func (p *Presence) Stop() {
	p.mu.Lock()
	stop, done := p.stop, p.done
	p.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

// Run keeps Discord in step until ctx ends, then clears the activity.
func (p *Presence) Run(ctx context.Context) {
	var (
		c        *conn
		sent     *Activity
		sentOK   bool
		lastSend time.Time
	)
	hangUp := func() {
		if c != nil {
			c.close()
			c = nil
		}
		sentOK = false
	}
	defer func() {
		if c != nil {
			if sentOK && sent != nil {
				_ = c.setActivity(p.PID, nil)
			}
			c.close()
		}
	}()
	timedOut := false
	pause := func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		timedOut = false
		select {
		case <-ctx.Done():
			return false
		case <-p.wake:
			return true
		case <-t.C:
			timedOut = true
			return true
		}
	}
	for ctx.Err() == nil {
		p.mu.Lock()
		on, want := p.enabled, p.want
		p.mu.Unlock()

		if !on {
			if c != nil {
				if sentOK && sent != nil {
					_ = c.setActivity(p.PID, nil)
				}
				hangUp()
			}
			p.setStatus(Status{State: Off})
			if !pause(time.Hour) {
				return
			}
			continue
		}
		if c == nil {
			rw, err := p.Dial()
			if err == nil {
				c, err = handshake(rw, p.ClientID)
				if err != nil {
					_ = rw.Close()
				}
			}
			if err != nil {
				state := Waiting
				if errors.Is(err, ErrRejected) {
					state = Refused
				}
				if !errors.Is(err, errNoDiscord) {
					p.log("discord: not connected", "err", err)
				}
				p.setStatus(Status{State: state})
				if !pause(p.RetryEvery) {
					return
				}
				continue
			}
			sentOK = false
			p.setStatus(Status{State: Showing, User: c.user.Name()})
		}
		if !sentOK || !same(sent, want) {
			if wait := p.MinInterval - time.Since(lastSend); !lastSend.IsZero() && wait > 0 {
				if !pause(wait) {
					return
				}
				continue
			}
			if err := c.setActivity(p.PID, want); err != nil {
				p.log("discord: the activity was not set; reconnecting", "err", err)
				hangUp()
				p.setStatus(Status{State: Waiting})
				continue
			}
			lastSend, sent, sentOK = time.Now(), want, true
			continue
		}
		// Said again now and then: a Discord that restarted has forgotten
		// it, and the write is what finds a connection gone.
		if !pause(p.RefreshEvery) {
			return
		}
		if timedOut {
			sentOK = false
		}
	}
}
