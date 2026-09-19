# Niceties: two playback defects the user can hear and see

Both are regressions in the ordinary sense — behaviour that was acceptable once
and is not now. Neither is exotic, and both were found by using the app rather
than by reading it.

## N-1: a click on pause -> play-a-different-track

Reported: pausing a track and then starting playback on a DIFFERENT track plays
a fraction of a second of the old audio buffer first. It reads as a crackle or
pop because it is so brief.

This is `aria.fm-zh8` returning by a different road. That bug — "stale audio
buffer plays on resume after pause" — was fixed in `3c39cc3` by subscribing to
librespot's `PlayerEvent::Paused` and calling `oto.Player.Reset()` through
`audio.Player.Drain()`. The close reason records an ear test on 2026-05-22.

What changed since: `0c4511e` ("cgo-free linux audio") added
`internal/audio/backend_alsa_linux.go`, a second backend behind the same
`backend` interface. Linux no longer runs the code the zh8 fix was tested
against. `reset()` is now `alsa.drop(b.pcm)`, which discards the device ring —
but the write loop in the same file holds a `buf` slice already read from the
pipe and, after a reset sets `needPrepare`, re-prepares the device and writes
the remainder of that same stale buffer. That is a candidate, stated as a
candidate: it is where to look first, not a diagnosis, and the reporter's
trigger (pause, then a DIFFERENT track) is not the trigger zh8 described
(pause, then resume the same track), so the paths may diverge earlier than the
backend.

The interface contract is the thing to hold onto. `backend.reset()` is
documented as "discards audio already handed to the device, so the next resume
starts from fresh source bytes rather than replaying the queue". If a backend
does not honour that, the bug is in the backend, and the fix belongs behind the
interface where both platforms get it.

**Resolved.** The candidate above was half of it. The event path does reach
`reset()` — app.go drains on `EventPlayerPaused` — but the larger stale store
was not the device ring at all: `run` used `io.ReadFull`, so on pause it parked
holding up to a whole chunk (4096 B, ~23 ms) of pre-pause PCM that `reset()`
could not see, and wrote it in front of the next track's first bytes. The
in-flight `writeAll` remainder was real too, just smaller. `run` now takes one
`Read` per iteration, so it parks empty, and a reset generation carried from the
read down through `writeAll` drops anything still in hand. The contract in
`backend.go` was tightened to say that a backend's own staging counts as
"already handed to the device"; oto already satisfies it (`resetImpl` truncates
`p.buf`). Both paths are asserted in `backend_alsa_linux_test.go` against a fake
libasound, so the next regression fails a test rather than waiting for an ear.

## N-2: progress snaps instead of gliding

`frontend/src/components/NowPlayingBar.tsx:70` sets `TICK_MS = 250`, and the
effect at :146 adds 250ms to local progress on a 250ms `setInterval`. So the
bar advances four times a second in visible steps. Underneath, `emitLoop` polls
every 2s (`app/app.go:3035`) and the effect at :139 snaps local progress back to
whatever the poll returned — a second, larger correction on a slower cycle.

Wanted: a smooth glide. The honest version of this is interpolation against a
clock, not a faster interval — shortening the tick to 16ms would quadruple the
re-render rate to buy the same staircase in smaller steps, and the user's
standing constraint is that FAST is a requirement.

Constraints that are not negotiable:
- Respect `prefers-reduced-motion`. The file already branches on `reduced`.
- A scrub in progress must not fight the animation; `scrubbingRef` exists.
- The 2s reconcile must remain authoritative. A glide that drifts from the real
  position and then jumps at the poll is worse than the staircase, because it
  is wrong for two seconds at a time rather than merely stepped.
