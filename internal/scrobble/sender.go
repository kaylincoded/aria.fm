package scrobble

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Backoff bounds: the first wait after a failure, and the longest.
const (
	firstBackoff = 5 * time.Second
	maxBackoff   = 15 * time.Minute
)

// Status is where one service's sending stands, for Preferences.
type Status struct {
	// Waiting is how many listens are queued.
	Waiting int
	// Refused is how many the service would not take, and LastRefusal why
	// the latest was refused.
	Refused     int
	LastRefusal string
	// NeedsAuth is that the service stopped accepting the sign-in: nothing
	// is sent until the listener connects again.
	NeedsAuth bool
	// Retrying is that the last try failed and another is due at RetryAt;
	// LastError says why, in the listener's words.
	Retrying  bool
	RetryAt   time.Time
	LastError string
	// LastSentAt is when listens last reached the service.
	LastSentAt time.Time
	// Paused is that the listener turned sending off.
	Paused bool
}

// Sender drains one service's outbox, oldest first, and keeps trying
// through failures with a growing wait. Run it on its own goroutine.
type Sender struct {
	svc Service
	box *Outbox

	// Now and Wait are the clock and the pause between tries; tests
	// replace them. Wait returns false when ctx ends first.
	Now  func() time.Time
	Wait func(ctx context.Context, d time.Duration) bool
	// OnChange is called after the status changes, off any lock.
	OnChange func()
	// Log is told about what the listener does not need to see.
	Log func(msg string, args ...any)

	kick chan struct{}

	mu         sync.Mutex
	paused     bool
	needsAuth  bool
	retrying   bool
	retryAt    time.Time
	lastErr    string
	lastSentAt time.Time
	backoff    time.Duration
}

// NewSender returns a sender for svc's outbox.
func NewSender(svc Service, box *Outbox) *Sender {
	return &Sender{
		svc:  svc,
		box:  box,
		Now:  time.Now,
		Wait: sleep,
		kick: make(chan struct{}, 1),
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Queue adds a listen to the outbox and wakes the sender.
//
// A listen the outbox could not save is still queued, in memory: the error
// says it would not survive a restart.
func (s *Sender) Queue(ls ...Listen) error {
	err := s.box.Add(ls...)
	s.changed()
	s.Kick()
	return err
}

// Kick wakes the sender to look at the outbox again.
func (s *Sender) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Announce sends a now-playing update beside the caller. A failure is
// logged, except a refused sign-in, which stops the sender as a failed
// submit would.
func (s *Sender) Announce(l Listen) {
	s.mu.Lock()
	skip := s.paused || s.needsAuth
	s.mu.Unlock()
	if skip {
		return
	}
	go func() {
		err := s.svc.NowPlaying(l)
		if errors.Is(err, ErrAuth) {
			s.mu.Lock()
			s.needsAuth, s.lastErr = true, describe(err)
			s.mu.Unlock()
			s.changed()
			return
		}
		if err != nil {
			s.log("now playing was not sent", "service", s.svc.Name(), "err", err)
		}
	}()
}

// SetPaused stops or resumes sending. Listens keep queuing while paused.
func (s *Sender) SetPaused(p bool) {
	s.mu.Lock()
	s.paused = p
	s.mu.Unlock()
	s.changed()
	if !p {
		s.Kick()
	}
}

// Authorized clears a refused sign-in, after the listener connected again.
func (s *Sender) Authorized() {
	s.mu.Lock()
	s.needsAuth, s.lastErr, s.retrying, s.backoff = false, "", false, 0
	s.mu.Unlock()
	s.changed()
	s.Kick()
}

// Status is where sending stands now.
func (s *Sender) Status() Status {
	refused, why := s.box.Refused()
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{
		Waiting:     s.box.Len(),
		Refused:     refused,
		LastRefusal: why,
		NeedsAuth:   s.needsAuth,
		Retrying:    s.retrying,
		RetryAt:     s.retryAt,
		LastError:   s.lastErr,
		LastSentAt:  s.lastSentAt,
		Paused:      s.paused,
	}
}

// Run drains the outbox until ctx ends.
func (s *Sender) Run(ctx context.Context) {
	for {
		if wait := s.drain(); wait > 0 {
			if !s.Wait(ctx, wait) {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		}
	}
}

// drain sends batches until the outbox is empty, sending stops, or a try
// fails; then it returns how long to wait before the next try, zero for
// "until kicked".
func (s *Sender) drain() time.Duration {
	for {
		s.mu.Lock()
		stopped := s.paused || s.needsAuth
		s.mu.Unlock()
		if stopped {
			return 0
		}
		s.dropTooOld()
		batch := s.box.Peek(max(1, s.svc.Batch()))
		if len(batch) == 0 {
			return 0
		}
		refused, err := s.svc.Submit(batch)
		if wait, stop := s.settle(batch, refused, err); stop {
			return wait
		}
	}
}

// settle books the answer to one submit, and says whether to stop draining
// and how long to wait.
func (s *Sender) settle(batch []Listen, refused []Refusal, err error) (wait time.Duration, stop bool) {
	defer s.changed()
	var retry *RetryError
	var refusal *RefusedError
	switch {
	case err == nil:
		if len(refused) > 0 {
			_ = s.box.Refuse(len(refused), refused[len(refused)-1].Reason)
		}
		if derr := s.box.Drop(keys(batch)...); derr != nil {
			s.log("the outbox could not be saved", "service", s.svc.Name(), "err", derr)
		}
		s.mu.Lock()
		s.retrying, s.lastErr, s.backoff = false, "", 0
		s.lastSentAt = s.Now()
		s.mu.Unlock()
		return 0, false
	case errors.Is(err, ErrAuth):
		s.mu.Lock()
		s.needsAuth, s.retrying, s.lastErr = true, false, describe(err)
		s.mu.Unlock()
		return 0, true
	case errors.As(err, &refusal):
		// Refused as a whole, for good: sending it again would only be
		// refused again, and it would hold up everything behind it.
		_ = s.box.Refuse(len(batch), refusal.Reason)
		_ = s.box.Drop(keys(batch)...)
		return 0, false
	default:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.backoff == 0 {
			s.backoff = firstBackoff
		} else {
			s.backoff = min(s.backoff*2, maxBackoff)
		}
		wait = s.backoff
		if errors.As(err, &retry) && retry.After > wait {
			wait = min(retry.After, maxBackoff)
		}
		s.retrying, s.lastErr = true, describe(&RetryError{Err: err})
		s.retryAt = s.Now().Add(wait)
		s.log("listens were not sent; trying again", "service", s.svc.Name(), "wait", wait, "err", err)
		return wait, true
	}
}

// dropTooOld refuses the queued listens older than the service accepts.
func (s *Sender) dropTooOld() {
	limit := s.svc.Oldest()
	if limit <= 0 {
		return
	}
	cut := s.Now().Add(-limit).UnixMilli()
	var old []string
	for _, l := range s.box.Peek(s.box.Len()) {
		if l.StartedAtMs < cut {
			old = append(old, l.Key)
		}
	}
	if len(old) == 0 {
		return
	}
	_ = s.box.Refuse(len(old), s.svc.Name()+" only takes plays from the last "+days(limit)+".")
	_ = s.box.Drop(old...)
}

func days(d time.Duration) string {
	n := int(d / (24 * time.Hour))
	if n == 1 {
		return "day"
	}
	return itoa(n) + " days"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func keys(ls []Listen) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.Key
	}
	return out
}

func (s *Sender) changed() {
	if s.OnChange != nil {
		s.OnChange()
	}
}

func (s *Sender) log(msg string, args ...any) {
	if s.Log != nil {
		s.Log(msg, args...)
	}
}
