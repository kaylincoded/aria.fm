package audio

// backend is the platform audio sink behind Player. It exists so the cgo-free
// requirement can be met per-platform: macOS/Windows go through oto (which is
// purego there — CoreAudio/WASAPI), while Linux uses a purego ALSA backend
// because oto's unix driver is `#cgo pkg-config: alsa` with no build-tag
// escape, and cgo would force a C cross-toolchain + foreign-arch ALSA sysroot
// into every linux/arm64 build.
//
// All methods must be safe to call from any goroutine and after close.
type backend interface {
	// start begins consuming the source. Non-blocking: it returns once
	// consumption is under way, never after the source is exhausted.
	start()

	// pause halts output without discarding what is already queued in the
	// device; resume continues from that point.
	pause()
	resume()

	// reset discards audio already handed to the device, so the next resume
	// starts from fresh source bytes rather than replaying the queue.
	//
	// "Already handed to the device" includes anything the backend has read
	// from the source and not yet emitted — its own staging buffer counts, not
	// just the device queue. A backend that drops the device ring but then
	// plays out a chunk it was already holding still replays pre-reset audio,
	// which is audible as a click at the head of the next track (aria.fm-27lt,
	// and aria.fm-zh8 before it). No byte read from the source before a reset
	// may reach the device after it.
	reset()

	// setVolume applies a 0..1 software gain at the sink.
	setVolume(gain float64)

	isPlaying() bool

	// err reports any error hit on the consuming goroutine (e.g. the audio
	// device disappearing).
	err() error

	close() error
}

// newBackend(r io.Reader) (backend, error) builds the platform backend reading
// PCM from r. Implemented in backend_oto.go (!linux) and
// backend_alsa_linux.go (linux).
