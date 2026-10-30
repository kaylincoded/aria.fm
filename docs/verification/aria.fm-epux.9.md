# aria.fm-epux.9 — motion, proved by pixels and by what the window asks for

The native port's motion track reproduces every animation `frontend/src`
has: `PageStack.tsx`'s slide, `NowPlayingBar`'s grow and collapse,
`lib/progressGlide`'s seek clock, `lib/motion`'s `CONTROL_SPRING`,
`FadeImg`'s fade-in, the equalizer's bars, and `prefers-reduced-motion`
through all of them.

## The thing this is most likely to get wrong

A motion test that reads back the value the animation wrote proves nothing
moved. Every assertion here is made from outside the thing it is testing:

- **Pixels.** `seekFill` is the longest run of brand-colored pixels along
  the bar's top edge; `contentLum` and `rectLum` are mean brightnesses of
  the page area and of one element's box. A cut and a fade are told apart
  by whether the window passes through the values between the two ends.
- **Layout the engine produced.** `barHeight` counts the rows along the
  bottom that are not the page's background. `tt.Find` gives a control's
  box, which `AnimatePose` moves with it, so the press spring is measured
  as a width.
- **What the window asks for.** The seek line's claim is that it glides on
  frames that only paint. That is read as a count of *view builds*, taken
  from a tester whose view function is wrapped in a counter: one build a
  second while the line moves about six pixels, where a view-built glide
  would be sixty.

## Run

```
cd cmd/native-spike && SPIKE_SHOTS=<dir> go test -count=1 ./...
go vet ./... && gofmt -l .
```

20 tests, all green; `go vet` and `gofmt -l` clean. Screenshots at 1600,
1100, 800, 622 (loaded and idle) and 420 wide, plus four mid-motion frames:
`motion-push-mid`, `motion-pop-mid`, `motion-bar-growing`,
`motion-bar-collapsing`.

## Demonstrated failing first

A gate that has only ever been green cannot be told apart from one that
cannot fail. Each of these was applied to the committed tree, run, and
reverted with `git checkout`.

| # | Mutation | Gate that caught it |
|---|---|---|
| 1 | the seek line's `Draw` stops asking for the next frame | `TestSeekLineGlidesWithoutBuildingTheView` — the line moved 3px in a second, not 6 |
| 2 | the detail cards lose their `Enter`/`Exit` | `TestPageStackSlidesAndFades` — "the card came from 248 and rests at 248" |
| 3 | the bar's collapse loses its `Delay: outMS` | `TestBarCollapseWaitsForItsContent` — "the height began at 42px before the content had left" |
| 4 | `controlSpring` stops reading `ReduceMotion` | `TestReducedMotionControlDoesNotSpring` — "still grew the button from 32 to 36.8" |
| 5 | the cards keep their transition under reduced motion | `TestReducedMotionPageChangeIsInstant` — "the card reads 0.46 and settles at 3.57: that is a fade, not a cut" |
| 6 | the clock stops ticking under reduced motion | `TestReducedMotionSeekLineSteps` — "two seconds stepped the line 0px" |
| 7 | `setRunning` re-anchors on the poll, not on where the bar is | `TestClockAbsorbsDriftAndSnapsOnASeek` — "paused at 11500 the bar reads 10000" |
| 8 | the bar's grow waits for its content instead of opening first | `TestBarGrowsBeforeItsContent` |
| 9 | controls stop growing under the pointer | `TestControlSpringGrowsUnderThePointer` |
| 10 | `eq-bounce` loses its ease and its turn | `TestEqBounce` |
| 11 | a paused bar keeps asking for frames | `TestPausedAsksForNoFrames` |

Mutation 5 is the one worth keeping: the first version of that test read
`contentLum` over the whole page, which a three-line placeholder card moves
by less than its threshold, so the mutation passed. The test was sharpened
to read the card's own box before the guard it covers was believed.

## What does not match the TSX, and why

- **`plus-lighter`.** `PageStack` blends the two cards additively so their
  opacities sum to one and the scrim never shows through as a dark flash.
  MyGo has no blend mode, so the cross-fade is ordinary alpha and dips
  through the background at the half. Visible in `motion-push-mid`.
- **The scrollbar hidden while a card translates.** Cosmetic in the
  frontend (`animating` → `overflowY: hidden`); the port's scroll surface
  has no per-frame equivalent, so it is not ported.
- **`nav.dir` stays unread.** `lib/nav.tsx` exposes a direction and
  `PageStack` does not consume it: the entering/leaving status carries the
  direction, and both travel +24px. MyGo's `Enter`/`Exit` are that status,
  so the port has no use for the field either.
- **The first track ever loaded does not stagger in.** Its cells are built
  for the first time at rest, so their values start there. React and CSS
  transitions behave the same way on mount, so this matches — the stagger
  plays on every later idle→loaded change.
