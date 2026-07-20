//go:build darwin

package nowplaying

import (
	"io"
	"log"
	"net/http"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// macOS MPNowPlayingInfoCenter + MPRemoteCommandCenter via purego/objc — no
// CGo, so the CGO_ENABLED=0 universal cross-build is unaffected.
//
// THREADING: MediaPlayer and TransformProcessType require the MAIN thread and
// a running CFRunLoop (validated in the aria.fm-npm spike — a secondary-thread
// run loop neither claims Now Playing nor delivers remote commands). So Run()
// must be called on the process's main thread (cmd/aria-server hands it over
// after starting the HTTP server in a goroutine), performs all setup there,
// and pumps the run loop. Update() runs on other goroutines, so it never
// touches Objective-C directly — it stashes the snapshot and wakes the run
// loop, which applies it on the main thread (Objective-C + autorelease pools
// are thread-bound; the first cut crashed doing objc off the main thread).

// MPNowPlayingPlaybackState values.
const (
	mpPlaybackPlaying = 1
	mpPlaybackPaused  = 2
	mpPlaybackStopped = 3
)

// TransformProcessType target + current-process serial number.
const kProcessTransformToUIElement = 4
const kCurrentProcess = 2

type processSerialNumber struct {
	highLongOfPSN uint32
	lowLongOfPSN  uint32
}

var (
	cfRunLoopGetCurrent   func() uintptr
	cfRunLoopRunInMode    func(mode uintptr, seconds float64, returnAfterSourceHandled bool) int32
	cfRunLoopStop         func(rl uintptr)
	cfRunLoopWakeUp       func(rl uintptr)
	transformProcessType  func(psn *processSerialNumber, state uint32) int32
	kCFRunLoopDefaultMode uintptr
	loadOnce              sync.Once
	loadErr               error
)

func loadFrameworks() error {
	loadOnce.Do(func() {
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				loadErr = err
			}
			return h
		}
		open("/System/Library/Frameworks/Foundation.framework/Foundation")
		open("/System/Library/Frameworks/AppKit.framework/AppKit")
		open("/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer")
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		as := open("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices")
		if loadErr != nil {
			return
		}
		purego.RegisterLibFunc(&cfRunLoopGetCurrent, cf, "CFRunLoopGetCurrent")
		purego.RegisterLibFunc(&cfRunLoopRunInMode, cf, "CFRunLoopRunInMode")
		purego.RegisterLibFunc(&cfRunLoopStop, cf, "CFRunLoopStop")
		purego.RegisterLibFunc(&cfRunLoopWakeUp, cf, "CFRunLoopWakeUp")
		purego.RegisterLibFunc(&transformProcessType, as, "TransformProcessType")
		if sym, err := purego.Dlsym(cf, "kCFRunLoopDefaultMode"); err == nil && sym != 0 {
			kCFRunLoopDefaultMode = *(*uintptr)(unsafe.Pointer(sym))
		}
	})
	return loadErr
}

// nowPlayingKeys holds the MPMediaItem/MPNowPlayingInfo property NSString
// constants, resolved from the MediaPlayer framework's exported symbols.
type nowPlayingKeys struct {
	title, artist, album, duration, elapsed, rate, artwork objc.ID
}

func loadKeys() (nowPlayingKeys, error) {
	mp, err := purego.Dlopen("/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nowPlayingKeys{}, err
	}
	key := func(name string) objc.ID {
		sym, err := purego.Dlsym(mp, name)
		if err != nil || sym == 0 {
			return 0
		}
		return *(*objc.ID)(unsafe.Pointer(sym))
	}
	return nowPlayingKeys{
		title:    key("MPMediaItemPropertyTitle"),
		artist:   key("MPMediaItemPropertyArtist"),
		album:    key("MPMediaItemPropertyAlbumTitle"),
		duration: key("MPMediaItemPropertyPlaybackDuration"),
		elapsed:  key("MPNowPlayingInfoPropertyElapsedPlaybackTime"),
		rate:     key("MPNowPlayingInfoPropertyPlaybackRate"),
		artwork:  key("MPMediaItemPropertyArtwork"),
	}, nil
}

// --- objc convenience ---

var selCache sync.Map // string -> objc.SEL

func sel(name string) objc.SEL {
	if v, ok := selCache.Load(name); ok {
		return v.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selCache.Store(name, s)
	return s
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func nsstr(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), s)
}

func nsnum(d float64) objc.ID {
	return class("NSNumber").Send(sel("numberWithDouble:"), d)
}

// Server owns the macOS Now Playing surface for one aria-server process.
type Server struct {
	cbs  Callbacks
	keys nowPlayingKeys

	mu        sync.Mutex
	center    objc.ID // set on the main thread in Run
	runLoop   uintptr
	stopped   bool
	pending State
	dirty   bool
	// Artwork bytes fetched off-thread; guarded by mu, consumed on the main
	// thread. artBytesURL tags which track they belong to so a slow fetch for
	// a previous track is dropped.
	artBytes    []byte
	artBytesURL string
	// Retain the command handler blocks for the process lifetime — the
	// command center only weakly holds the underlying Go closures.
	blocks []objc.Block

	// Main-thread-only artwork state.
	artURL  string   // URL the current artwork is for (or being fetched)
	artwork objc.ID  // retained MPMediaItemArtwork, or 0
}

// NewServer loads the frameworks and wires callbacks. It does NOT touch
// MediaPlayer yet — that happens in Run on the main thread.
func NewServer(identity string, cbs Callbacks) (*Server, error) {
	if err := loadFrameworks(); err != nil {
		return nil, err
	}
	keys, err := loadKeys()
	if err != nil {
		return nil, err
	}
	return &Server{cbs: cbs, keys: keys}, nil
}

// Run performs all Objective-C setup and then pumps the run loop. It MUST be
// called on the process's main thread and blocks until Close.
func (s *Server) Run() {
	// TransformProcessType is main-thread-only; promoting a non-bundled helper
	// lets it own Now Playing.
	psn := processSerialNumber{highLongOfPSN: 0, lowLongOfPSN: kCurrentProcess}
	transformProcessType(&psn, kProcessTransformToUIElement)

	center := class("MPNowPlayingInfoCenter").Send(sel("defaultCenter"))
	rc := class("MPRemoteCommandCenter").Send(sel("sharedCommandCenter"))
	if center == 0 || rc == 0 {
		log.Printf("nowplaying: MediaPlayer centers unavailable (center=%d rc=%d)", center, rc)
		return
	}

	mkHandler := func(fn func()) objc.Block {
		return objc.NewBlock(func(_ objc.Block, _ objc.ID) int {
			if fn != nil {
				fn()
			}
			return 0 // MPRemoteCommandHandlerStatusSuccess
		})
	}
	enable := func(cmdSel string, h objc.Block) {
		cmd := rc.Send(sel(cmdSel))
		cmd.Send(sel("setEnabled:"), true)
		cmd.Send(sel("addTargetWithHandler:"), h)
		s.blocks = append(s.blocks, h)
	}
	enable("playCommand", mkHandler(s.cbs.Play))
	enable("pauseCommand", mkHandler(s.cbs.Pause))
	enable("togglePlayPauseCommand", mkHandler(s.cbs.TogglePlay))
	enable("nextTrackCommand", mkHandler(s.cbs.Next))
	enable("previousTrackCommand", mkHandler(s.cbs.Previous))

	seekBlock := objc.NewBlock(func(_ objc.Block, event objc.ID) int {
		if s.cbs.Seek != nil {
			secs := objc.Send[float64](event, sel("positionTime"))
			s.cbs.Seek(int64(secs * 1e6))
		}
		return 0
	})
	seekCmd := rc.Send(sel("changePlaybackPositionCommand"))
	seekCmd.Send(sel("setEnabled:"), true)
	seekCmd.Send(sel("addTargetWithHandler:"), seekBlock)
	s.blocks = append(s.blocks, seekBlock)

	s.mu.Lock()
	s.center = center
	s.runLoop = cfRunLoopGetCurrent()
	s.mu.Unlock()

	for {
		s.mu.Lock()
		if s.stopped {
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()

		if kCFRunLoopDefaultMode != 0 {
			// Wakes early when a remote command fires or Update signals; the
			// timeout bounds latency if it ever misses a wake.
			cfRunLoopRunInMode(kCFRunLoopDefaultMode, 0.5, false)
		}
		s.applyPending()
	}

	// Clear the Now Playing entry on the way out — still on the main thread.
	if center != 0 {
		center.Send(sel("setNowPlayingInfo:"), 0)
		center.Send(sel("setPlaybackState:"), mpPlaybackStopped)
	}
}

// applyPending applies the latest snapshot on the run-loop (main) thread.
func (s *Server) applyPending() {
	s.mu.Lock()
	if !s.dirty && s.artBytes == nil {
		s.mu.Unlock()
		return
	}
	st := s.pending
	s.dirty = false
	center := s.center
	artBytes := s.artBytes
	artBytesURL := s.artBytesURL
	s.artBytes = nil
	s.mu.Unlock()
	if center == 0 {
		return
	}

	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))

	// Artwork: on a track change, drop the stale image and kick an async
	// fetch; when its bytes arrive (tagged with the URL) build the artwork
	// here on the main thread. Skip bytes that arrived for a since-changed
	// track.
	if st.ArtURL != s.artURL {
		s.artURL = st.ArtURL
		if s.artwork != 0 {
			s.artwork.Send(sel("release"))
			s.artwork = 0
		}
		if st.ArtURL != "" {
			go s.fetchArt(st.ArtURL)
		}
	}
	if artBytes != nil && artBytesURL == s.artURL && s.artwork == 0 {
		if aw := s.buildArtwork(artBytes); aw != 0 {
			s.artwork = aw
		}
	}

	dict := class("NSMutableDictionary").Send(sel("dictionary"))
	set := func(key, val objc.ID) {
		if key != 0 && val != 0 {
			dict.Send(sel("setObject:forKey:"), val, key)
		}
	}
	if st.Title != "" {
		set(s.keys.title, nsstr(st.Title))
	}
	if st.Artist != "" {
		set(s.keys.artist, nsstr(st.Artist))
	}
	if st.Album != "" {
		set(s.keys.album, nsstr(st.Album))
	}
	set(s.keys.duration, nsnum(float64(st.DurationMicros)/1e6))
	set(s.keys.elapsed, nsnum(float64(st.PositionMicros)/1e6))
	rate := 0.0
	if st.Status == StatusPlaying {
		rate = 1.0
	}
	set(s.keys.rate, nsnum(rate))
	if s.artwork != 0 {
		set(s.keys.artwork, s.artwork)
	}

	center.Send(sel("setNowPlayingInfo:"), dict)

	var pb uint
	switch st.Status {
	case StatusPlaying:
		pb = mpPlaybackPlaying
	case StatusPaused:
		pb = mpPlaybackPaused
	default:
		pb = mpPlaybackStopped
	}
	center.Send(sel("setPlaybackState:"), pb)
}

// buildArtwork turns raw image bytes into a retained MPMediaItemArtwork.
// Main thread only. Returns 0 on failure.
func (s *Server) buildArtwork(b []byte) objc.ID {
	if len(b) == 0 {
		return 0
	}
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&b[0]), uint(len(b)))
	if data == 0 {
		return 0
	}
	img := class("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), data)
	if img == 0 {
		return 0
	}
	img.Send(sel("autorelease")) // MPMediaItemArtwork retains it below
	aw := class("MPMediaItemArtwork").Send(sel("alloc")).Send(sel("initWithImage:"), img)
	runtime.KeepAlive(b)
	return aw
}

// fetchArt downloads artwork bytes off the main thread, then hands them back
// to the run loop to build the image on the main thread.
func (s *Server) fetchArt(url string) {
	b, err := fetchImage(url)
	if err != nil {
		log.Printf("nowplaying: artwork fetch failed: %v", err)
		return
	}
	s.mu.Lock()
	s.artBytes = b
	s.artBytesURL = url
	rl := s.runLoop
	s.mu.Unlock()
	if rl != 0 && cfRunLoopWakeUp != nil {
		cfRunLoopWakeUp(rl)
	}
}

var artClient = &http.Client{Timeout: 10 * time.Second}

func fetchImage(url string) ([]byte, error) {
	resp, err := artClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// Cap the read — Spotify covers are well under this.
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// Update stashes a snapshot and wakes the run loop to apply it on the main
// thread. Safe from any goroutine; never touches Objective-C itself.
func (s *Server) Update(st State) {
	s.mu.Lock()
	s.pending = st
	s.dirty = true
	rl := s.runLoop
	s.mu.Unlock()
	if rl != 0 && cfRunLoopWakeUp != nil {
		cfRunLoopWakeUp(rl)
	}
}

// Close stops the run loop; Run clears the Now Playing entry as it exits.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	rl := s.runLoop
	s.mu.Unlock()
	if rl != 0 {
		if cfRunLoopStop != nil {
			cfRunLoopStop(rl)
		}
		if cfRunLoopWakeUp != nil {
			cfRunLoopWakeUp(rl)
		}
	}
	return nil
}
