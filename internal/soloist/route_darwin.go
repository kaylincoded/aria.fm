package soloist

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"aria.fm/internal/audio/eq"
)

// Core Audio lets a program tap another's audio, silence it at the speakers
// and play it itself (macOS 14.2, aria.fm-hlxw.9). The tap is on the Soloist
// aria.fm started and nothing else, and there is one only while the
// equalizer or mono audio is on: the system asks the listener's permission
// at the first, and somebody who uses neither is not asked. Until audio has
// come through the tap Soloist is not silenced, so a refused permission
// costs the equalizer and not the music.
//
// The order of these steps, the tap on the device's own stream and the
// checks that make it again are Spotifast's (src/soloist/native/macos.mm,
// MIT, Copyright (c) 2026 Carmine Paolino).

// Route is where the program's audio is shaped.
type Route struct {
	stop    context.CancelFunc
	done    chan struct{}
	changed chan struct{}
	blocked func(bool)
	quiet   func(bool)

	mu      sync.Mutex
	want    Sound
	pid     int
	playing bool
	// source is the program's own volume, and volume the listener's.
	source, volume int
}

type (
	audioID = uint32
	address struct{ selector, scope, element uint32 }
	// streamFormat is AudioStreamBasicDescription.
	streamFormat struct {
		rate                                             float64
		id, flags, packetBytes, packetFrames, frameBytes uint32
		channels, bits, _                                uint32
	}
	audioBuffer struct {
		channels, bytes uint32
		data            unsafe.Pointer
	}
	// bufferList is AudioBufferList with its first buffer.
	bufferList struct {
		count uint32
		first audioBuffer
	}
	// component is AudioComponentDescription.
	component struct{ kind, sub, maker, _, _ uint32 }
	// renderer is AURenderCallbackStruct.
	renderer struct{ proc, context uintptr }
)

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

const (
	audioSystem     audioID = 1
	muteNever               = 0
	muteWhileTapped         = 2
	formatFloat             = 1 << 0
	formatBigEndian         = 1 << 1
	formatSeparate          = 1 << 5
)

var ca struct {
	getSize          func(audioID, *address, uint32, unsafe.Pointer, *uint32) int32
	get              func(audioID, *address, uint32, unsafe.Pointer, *uint32, unsafe.Pointer) int32
	set              func(audioID, *address, uint32, unsafe.Pointer, uint32, unsafe.Pointer) int32
	createTap        func(objc.ID, *audioID) int32
	destroyTap       func(audioID) int32
	createAggregate  func(objc.ID, *audioID) int32
	destroyAggregate func(audioID) int32
	createIO         func(audioID, uintptr, uintptr, *uintptr) int32
	destroyIO        func(audioID, uintptr) int32
	start, stop      func(audioID, uintptr) int32

	findUnit    func(uintptr, *component) uintptr
	newUnit     func(uintptr, *uintptr) int32
	disposeUnit func(uintptr) int32
	setUnit     func(unit uintptr, property, scope, element uint32, data unsafe.Pointer, size uint32) int32
	initUnit    func(uintptr) int32
	startUnit   func(uintptr) int32
	stopUnit    func(uintptr) int32

	capture, render uintptr
}

// CanRoute is whether this macOS has process taps.
var CanRoute = sync.OnceValue(func() bool {
	audio, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	if _, err := purego.Dlsym(audio, "AudioHardwareCreateProcessTap"); err != nil || objc.GetClass("CATapDescription") == 0 {
		return false
	}
	box, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	for name, fn := range map[string]any{
		"AudioObjectGetPropertyDataSize": &ca.getSize, "AudioObjectGetPropertyData": &ca.get, "AudioObjectSetPropertyData": &ca.set,
		"AudioHardwareCreateProcessTap": &ca.createTap, "AudioHardwareDestroyProcessTap": &ca.destroyTap,
		"AudioHardwareCreateAggregateDevice": &ca.createAggregate, "AudioHardwareDestroyAggregateDevice": &ca.destroyAggregate,
		"AudioDeviceCreateIOProcID": &ca.createIO, "AudioDeviceDestroyIOProcID": &ca.destroyIO,
		"AudioDeviceStart": &ca.start, "AudioDeviceStop": &ca.stop,
	} {
		purego.RegisterLibFunc(fn, audio, name)
	}
	for name, fn := range map[string]any{
		"AudioComponentFindNext": &ca.findUnit, "AudioComponentInstanceNew": &ca.newUnit, "AudioComponentInstanceDispose": &ca.disposeUnit,
		"AudioUnitSetProperty": &ca.setUnit, "AudioUnitInitialize": &ca.initUnit, "AudioOutputUnitStart": &ca.startUnit, "AudioOutputUnitStop": &ca.stopUnit,
	} {
		purego.RegisterLibFunc(fn, box, name)
	}
	// Callbacks are never freed, so there is one of each, for the tap there is.
	ca.capture = purego.NewCallback(func(_ uintptr, _ uintptr, in *bufferList, _, _, _, _ uintptr) uintptr {
		if t := live.Load(); t != nil && in != nil {
			t.capture(in)
		}
		return 0
	})
	ca.render = purego.NewCallback(func(_, _, _ uintptr, _, _ uint32, to *bufferList) uintptr {
		if to == nil || to.count != 1 || to.first.data == nil {
			return 0
		}
		out := unsafe.Slice((*float32)(to.first.data), to.first.bytes/4)
		if t := live.Load(); t != nil {
			t.out.fill(out)
		} else {
			clear(out)
		}
		return 0
	})
	return true
})

// live is the tap the callbacks serve.
var live atomic.Pointer[tap]

// OpenRoute shapes the program's audio as s until ctx ends or Close. blocked
// hears when the listener has not let aria.fm have it, and when it does.
// quiet hears when the program is to play at QuietVolume, as aria.fm is
// about to play its audio, and when at the listener's again. It is nil where
// there can be none.
func (h Home) OpenRoute(ctx context.Context, s Sound, blocked, quiet func(bool)) (*Route, error) {
	if !CanRoute() {
		return nil, nil
	}
	ctx, stop := context.WithCancel(ctx)
	r := &Route{stop: stop, done: make(chan struct{}), changed: make(chan struct{}, 1), want: s, blocked: blocked, quiet: quiet, source: 100, volume: 100}
	go r.keep(ctx)
	return r, nil
}

// Set shapes the audio as s from now on. It returns at once.
func (r *Route) Set(s Sound) { r.change(func() { r.want = s }) }

// Playing says whether the program has a song going, whose silence would
// mean that its audio is kept from aria.fm.
func (r *Route) Playing(on bool) { r.change(func() { r.playing = on }) }

// Volume says what the program's own volume is, and what the listener's.
func (r *Route) Volume(source, listeners int) {
	r.change(func() { r.source, r.volume = source, listeners })
}

// follow has r shape the process pid, or none with 0.
func (r *Route) follow(pid int) { r.change(func() { r.pid, r.playing = pid, false }) }

// take needs nothing of cmd before it runs.
func (r *Route) take(*exec.Cmd) {}

func (r *Route) change(f func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	f()
	r.mu.Unlock()
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// Close gives the program its own way to the speakers back. While the system
// asks the listener's permission, starting the tap does not return; nothing
// waits for that, and the tap goes once they have answered.
func (r *Route) Close() {
	if r == nil {
		return
	}
	r.stop()
	select {
	case <-r.done:
	case <-time.After(time.Second):
	}
}

const (
	// routeLook is how often the tap is looked after.
	routeLook = 100 * time.Millisecond
	// routeSilent is how long a song sounds like nothing before that counts
	// as the listener's no: longer than songs begin with.
	routeSilent = 6 * time.Second
	// routeRest is how long after the program closed its output the tap
	// rests. One that runs keeps the Mac awake.
	routeRest = 5 * time.Second
	// routeQuiet is how long the program is given to turn itself down before
	// its audio is taken as it is, and how long it may stay down with nobody
	// playing its audio for it.
	routeQuiet = 2 * time.Second
	// routeFrames is how much audio is taken and played at a time.
	routeFrames = 256
)

// keep makes, looks after and ends the tap.
func (r *Route) keep(ctx context.Context) {
	defer close(r.done)
	// The pool below is the thread's.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var t *tap
	var quietAt, unheardSince time.Time
	hush := func(on bool) {
		if on == !quietAt.IsZero() {
			return
		}
		if quietAt = (time.Time{}); on {
			quietAt = time.Now()
		}
		if r.quiet != nil {
			r.quiet(on)
		}
	}
	defer func() { t.close(); hush(false) }()
	look := time.NewTicker(routeLook)
	defer look.Stop()
	var retry, silentSince time.Time
	failed, proven, told := 0, false, false
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.changed:
		case <-look.C:
		}
		r.mu.Lock()
		want, pid, playing, source, volume := r.want, r.pid, r.playing, r.source, r.volume
		r.mu.Unlock()
		// Silence at 0 says nothing about the listener's permission.
		playing = playing && source > 0
		now := time.Now()
		if pid == 0 || want.plain() {
			t.close()
			t, silentSince = nil, time.Time{}
			hush(false)
			if told {
				told = false
				r.blocked(false)
			}
			continue
		}
		if t != nil {
			if err := t.check(pid); err != nil {
				log.Info("the equalizer's tap is made again", "why", err)
				t.close()
				t = nil
			}
		}
		if t == nil {
			if now.Before(retry) {
				continue
			}
			next, err := openTap(pid, want)
			if err != nil {
				if !errors.Is(err, errNoAudioYet) && !errors.Is(err, errTapBusy) {
					log.Warn("the equalizer's tap", "err", err)
					retry = now.Add(routeWaits[min(failed, len(routeWaits)-1)])
					failed++
					hush(false)
				}
				continue
			}
			t, failed = next, 0
		}
		t.shape(want)
		t.level.set(source, volume)
		if t.heard.Load() {
			hush(true)
		}
		down := r.quiet == nil || source <= QuietVolume || !quietAt.IsZero() && now.Sub(quietAt) > routeQuiet
		if err := t.tend(now, down); err != nil {
			log.Warn("the equalizer's tap", "err", err)
			t.close()
			t = nil
			hush(false)
			continue
		}
		switch {
		case !playing || t.through.Load():
			unheardSince = time.Time{}
		case unheardSince.IsZero():
			unheardSince = now
		case !t.heard.Load() && now.Sub(unheardSince) > routeQuiet:
			hush(false)
		}
		switch {
		case t.through.Load():
			proven = true
		case proven || !playing:
			silentSince = time.Time{}
		case silentSince.IsZero():
			silentSince = now
		}
		no := !proven && !silentSince.IsZero() && now.Sub(silentSince) > routeSilent
		if no != told {
			told = no
			r.blocked(no)
		}
		if no {
			// A tap made before the yes stays silent after it.
			t.close()
			t, retry = nil, now.Add(routeRest)
		}
	}
}

// routeWaits is how long to wait before each new try after one that failed.
var routeWaits = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

// plain is nothing to do.
func (s Sound) plain() bool {
	return !s.Mono && !slices.ContainsFunc(s.Gains, func(g float64) bool { return g != 0 })
}

// tap is one Soloist's audio, taken and played.
type tap struct {
	pid             int
	process, output audioID
	format          streamFormat
	at              pair
	description     objc.ID
	id, device      audioID
	io, unit        uintptr
	running         bool
	idleSince       time.Time
	checked         time.Time

	eq      *eq.Equalizer
	gains   [eq.BandCount]float64
	mono    atomic.Bool
	heard   atomic.Bool // audio came through
	through atomic.Bool // it is we who play it
	scratch [2048]float32
	level   level
	out     playout
}

// pair is where a device plays stereo: the stream with its preferred two
// channels, and which of the stream's they are. mixdown is where that cannot
// be told, or they are not in one stream.
type pair struct {
	mixdown             bool
	stream, left, right uint32
}

var (
	errNoAudioYet = errors.New("soloist: no audio opened yet")
	// errTapBusy is a tap from before that still waits for the listener.
	errTapBusy = errors.New("soloist: another tap is still going")
)

type osStatus int32

func (s osStatus) Error() string {
	b := []byte{byte(s >> 24), byte(s >> 16), byte(s >> 8), byte(s)}
	for _, c := range b {
		if c < ' ' || c > '~' {
			return fmt.Sprintf("Core Audio %d", int32(s))
		}
	}
	return fmt.Sprintf("Core Audio %q", b)
}

func caErr(what string, status int32) error {
	if status == 0 {
		return nil
	}
	return fmt.Errorf("%s: %w", what, osStatus(status))
}

func property[T any](id audioID, selector string) (T, error) {
	var v T
	size := uint32(unsafe.Sizeof(v))
	at := address{fourCC(selector), fourCC("glob"), 0}
	return v, caErr(selector, ca.get(id, &at, 0, nil, &size, unsafe.Pointer(&v)))
}

// processOf is the audio system's own id for pid.
func processOf(pid int) (audioID, error) {
	var id audioID
	size, p := uint32(4), int32(pid)
	at := address{fourCC("id2p"), fourCC("glob"), 0}
	if ca.get(audioSystem, &at, 4, unsafe.Pointer(&p), &size, unsafe.Pointer(&id)) != 0 || id == 0 {
		return 0, errNoAudioYet
	}
	return id, nil
}

func stereoOf(output audioID) pair {
	two, size := [2]uint32{1, 2}, uint32(8)
	at := address{fourCC("dch2"), fourCC("outp"), 0}
	ca.get(output, &at, 0, nil, &size, unsafe.Pointer(&two))
	at.selector = fourCC("slay")
	if ca.getSize(output, &at, 0, nil, &size) != 0 || size < uint32(unsafe.Sizeof(bufferList{})) {
		return pair{mixdown: true}
	}
	raw := make([]uint64, (size+7)/8)
	if ca.get(output, &at, 0, nil, &size, unsafe.Pointer(&raw[0])) != 0 {
		return pair{mixdown: true}
	}
	list := (*bufferList)(unsafe.Pointer(&raw[0]))
	var counts []uint32
	for _, b := range unsafe.Slice(&list.first, list.count) {
		counts = append(counts, b.channels)
	}
	return pairIn(two, counts)
}

// pairIn finds the device's channels two, counted from 1 across its streams.
func pairIn(two [2]uint32, streams []uint32) pair {
	first := uint32(1)
	for i, n := range streams {
		in := func(c uint32) bool { return c >= first && c < first+n }
		if two[0] != two[1] && in(two[0]) && in(two[1]) {
			return pair{stream: uint32(i), left: two[0] - first, right: two[1] - first}
		}
		first += n
	}
	return pair{mixdown: true}
}

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

func nsNumber(n uint32) objc.ID {
	return objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithUnsignedInt:"), n)
}

func nsArray(v objc.ID) objc.ID {
	return objc.ID(objc.GetClass("NSArray")).Send(objc.RegisterName("arrayWithObject:"), v)
}

func nsDictionary(values map[string]objc.ID) objc.ID {
	d := objc.ID(objc.GetClass("NSMutableDictionary")).Send(objc.RegisterName("dictionary"))
	for k, v := range values {
		d.Send(objc.RegisterName("setObject:forKey:"), v, nsString(k))
	}
	return d
}

// pooled runs f and lets go of the objects it was lent.
func pooled(f func() error) error {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	return f()
}

func openTap(pid int, s Sound) (*tap, error) {
	t := &tap{pid: pid}
	if err := pooled(func() error { return t.open(s) }); err != nil {
		t.close()
		return nil, err
	}
	return t, nil
}

func (t *tap) open(s Sound) (err error) {
	if t.process, err = processOf(t.pid); err != nil {
		return err
	}
	if !live.CompareAndSwap(nil, t) {
		return errTapBusy
	}
	if t.output, err = property[audioID](audioSystem, "dOut"); err != nil {
		return err
	}
	uid, err := property[objc.ID](t.output, "uid ")
	if err != nil {
		return err
	}
	defer uid.Send(objc.RegisterName("release"))
	t.at = stereoOf(t.output)
	d := objc.ID(objc.GetClass("CATapDescription")).Send(objc.RegisterName("alloc"))
	of := nsArray(nsNumber(t.process))
	if t.at.mixdown {
		t.at.left, t.at.right = 0, 1
		d = d.Send(objc.RegisterName("initStereoMixdownOfProcesses:"), of)
	} else {
		d = d.Send(objc.RegisterName("initWithProcesses:andDeviceUID:withStream:"), of, uid, int(t.at.stream))
	}
	if d == 0 {
		return errors.New("soloist: no tap description")
	}
	t.description = d
	d.Send(objc.RegisterName("setName:"), nsString("aria.fm"))
	d.Send(objc.RegisterName("setPrivate:"), true)
	d.Send(objc.RegisterName("setMuteBehavior:"), muteNever)
	if err := caErr("tap", ca.createTap(d, &t.id)); err != nil {
		return err
	}
	if t.format, err = property[streamFormat](t.id, "tfmt"); err != nil {
		return err
	}
	if f := t.format; f.id != fourCC("lpcm") || f.flags&formatFloat == 0 || f.flags&(formatBigEndian|formatSeparate) != 0 ||
		f.bits != 32 || f.channels <= max(t.at.left, t.at.right) || f.rate < 8000 || f.rate > 400000 {
		return fmt.Errorf("soloist: audio in a form that is not known: %+v", f)
	}
	t.eq = eq.New(int(t.format.rate))
	t.shape(s)

	tapUID := d.Send(objc.RegisterName("UUID")).Send(objc.RegisterName("UUIDString"))
	own := objc.ID(objc.GetClass("NSUUID")).Send(objc.RegisterName("UUID")).Send(objc.RegisterName("UUIDString"))
	if err := caErr("device", ca.createAggregate(nsDictionary(map[string]objc.ID{
		"name": nsString("aria.fm"), "uid": own, "private": nsNumber(1),
		"taps": nsArray(nsDictionary(map[string]objc.ID{"uid": tapUID, "drift": nsNumber(1)})),
	}), &t.device)); err != nil {
		return err
	}
	if err := caErr("read", ca.createIO(t.device, ca.capture, 0, &t.io)); err != nil {
		return err
	}

	// Whoever records the whole computer gets the original too, very quiet
	// and this much earlier: close enough, the two are one sound and not an
	// echo. The sizes are this program's alone.
	frames := uint32(routeFrames)
	at := address{fourCC("fsiz"), fourCC("glob"), 0}
	ca.set(t.device, &at, 0, nil, 4, unsafe.Pointer(&frames))

	// The default output, whichever that is.
	found := ca.findUnit(0, &component{kind: fourCC("auou"), sub: fourCC("def "), maker: fourCC("appl")})
	if found == 0 {
		return errors.New("soloist: no output to play to")
	}
	if err := caErr("play", ca.newUnit(found, &t.unit)); err != nil {
		return err
	}
	out := streamFormat{rate: t.format.rate, id: t.format.id, flags: t.format.flags, packetBytes: 8, packetFrames: 1, frameBytes: 8, channels: 2, bits: 32}
	from := renderer{proc: ca.render}
	const global, input, unitFormat, unitRender = 0, 1, 8, 23
	ca.setUnit(t.unit, fourCC("fsiz"), global, 0, unsafe.Pointer(&frames), 4)
	if err := errors.Join(
		caErr("play", ca.setUnit(t.unit, unitFormat, input, 0, unsafe.Pointer(&out), uint32(unsafe.Sizeof(out)))),
		caErr("play", ca.setUnit(t.unit, unitRender, input, 0, unsafe.Pointer(&from), uint32(unsafe.Sizeof(from)))),
		caErr("play", ca.initUnit(t.unit))); err != nil {
		return err
	}
	return t.run()
}

func (t *tap) run() error {
	t.running, t.idleSince = true, time.Time{}
	return errors.Join(caErr("read", ca.start(t.device, t.io)), caErr("play", ca.startUnit(t.unit)))
}

func (t *tap) rest() {
	t.running = false
	ca.stop(t.device, t.io)
	ca.stopUnit(t.unit)
}

func (t *tap) close() {
	if t == nil {
		return
	}
	if t.device != 0 && t.io != 0 {
		ca.stop(t.device, t.io)
		ca.destroyIO(t.device, t.io)
	}
	if t.unit != 0 {
		ca.stopUnit(t.unit)
		ca.disposeUnit(t.unit)
	}
	if t.through.Load() {
		log.Info("the equalizer lets go of the audio", "gaps", t.out.gaps.Load())
	}
	live.CompareAndSwap(t, nil)
	if t.device != 0 {
		ca.destroyAggregate(t.device)
	}
	if t.id != 0 {
		ca.destroyTap(t.id)
	}
	if t.description != 0 {
		t.description.Send(objc.RegisterName("release"))
	}
}

// check is why the tap is no longer right, looked into twice a second.
func (t *tap) check(pid int) error {
	if pid != t.pid {
		return errors.New("another Soloist")
	}
	if time.Since(t.checked) < 500*time.Millisecond {
		return nil
	}
	t.checked = time.Now()
	output, err := property[audioID](audioSystem, "dOut")
	if err != nil {
		return err
	}
	format, err := property[streamFormat](t.id, "tfmt")
	if err != nil {
		return err
	}
	at := stereoOf(output)
	if at.mixdown {
		at.right = 1
	}
	if output != t.output || format != t.format || at != t.at {
		return errors.New("the speakers changed")
	}
	return nil
}

// shape is what is done to the audio from now on.
func (t *tap) shape(s Sound) {
	var gains [eq.BandCount]float64
	copy(gains[:], s.Gains)
	if gains != t.gains {
		t.gains = gains
		t.eq.SetGains(gains)
	}
	t.mono.Store(s.Mono)
}

// tend silences the program once its audio is in hand and it is down, and
// rests while it has none to give.
func (t *tap) tend(now time.Time, down bool) error {
	if t.heard.Load() && down && !t.through.Load() {
		t.description.Send(objc.RegisterName("setMuteBehavior:"), muteWhileTapped)
		at := address{fourCC("tdsc"), fourCC("glob"), 0}
		if err := caErr("mute", ca.set(t.id, &at, 0, nil, 8, unsafe.Pointer(&t.description))); err != nil {
			return err
		}
		t.through.Store(true)
		log.Info("the equalizer has the audio", "rate", t.format.rate, "channels", t.format.channels, "mixdown", t.at.mixdown, "source", t.level.source.Load())
	}
	open, err := property[uint32](t.process, "piro")
	if err != nil {
		return err
	}
	switch {
	case open != 0:
		t.idleSince = time.Time{}
		if !t.running {
			return t.run()
		}
	case t.idleSince.IsZero():
		t.idleSince = now
	case t.running && now.Sub(t.idleSince) > routeRest:
		t.rest()
	}
	return nil
}

// capture takes what the program played. It runs on the system's audio
// thread, and neither waits nor allocates.
func (t *tap) capture(in *bufferList) {
	b := in.first
	n := int(t.format.channels)
	if in.count != 1 || int(b.channels) != n || b.data == nil {
		return
	}
	data := unsafe.Slice((*float32)(b.data), b.bytes/4)
	if !t.through.Load() {
		if !t.heard.Load() && slices.ContainsFunc(data, func(v float32) bool { return v != 0 }) {
			t.heard.Store(true)
		}
		return
	}
	left, right := int(t.at.left), int(t.at.right)
	for len(data) >= n {
		frames := min(len(data)/n, len(t.scratch)/2)
		for i := range frames {
			t.scratch[2*i], t.scratch[2*i+1] = data[i*n+left], data[i*n+right]
		}
		some := t.scratch[:2*frames]
		t.level.full(some)
		t.eq.ProcessFloat32(some)
		if t.mono.Load() {
			for i := 0; i < len(some); i += 2 {
				m := (some[i] + some[i+1]) / 2
				some[i], some[i+1] = m, m
			}
		}
		t.level.out(some)
		t.out.push(some)
		data = data[frames*n:]
	}
}
