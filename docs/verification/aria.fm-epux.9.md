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

130 tests (134 with subtests) across the merged spike, all green; `go vet`
and `gofmt -l` clean. Screenshots at 1600, 1100, 800, 622 (loaded and idle)
and 420 wide, plus four mid-motion frames: `motion-push-mid`,
`motion-pop-mid`, `motion-bar-growing`, `motion-bar-collapsing`.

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
| 12 | the base is hidden at once instead of fading out | `TestPageStackSlidesAndFades` — "the base left before the card arrived" |
| 13 | the hero backdrop cuts in instead of riding the page clock | `TestPageStackSlidesAndFades` — "mid-pop the page reads 9.51 between the card's 10.86 and the base's 5.68" |

Three of these had to be sharpened before they caught anything, which is
the whole reason for running them:

- **5** first read `contentLum` over the whole page, which a three-line
  placeholder card moves by less than its threshold. It reads the card's
  own box now.
- **1** first measured the line over a whole second — the same distance a
  bar that only moved when the timestamp did would travel, in one step. It
  now measures a second window with **no view build in it at all**, having
  stepped past the next tick to get one. It also had to move off the
  Library: the equalizer glyph asks for paint frames of its own, for the
  same reason the line does, so a window holding the playing track's row
  glides whether or not the line ever asks for anything.
- **2 and 5** both stopped catching anything once `settle` learned to
  finish a slide. The tests warm the page first and then drive the push
  they measure frame by frame.

## After the merge (aria.fm-epux.2, .3, .5, .6, .7, .8)

The page stack grew two neighbours, and one shared decision was reversed.

- **The hero layer takes the page stack's clock.** `HeroBackdropLayer` is
  handed PageStack's own `transition` and `visible`; the port had it cut in
  and out. Over a cross-fading base an opaque backdrop appearing in one
  frame hides the fade entirely, so it now rides `pageFade` and holds the
  route it is drawing while it leaves, as `backdropKey` does. Mutation 13.
- **The blocked prompt is a sibling of the base**, so it stays put over the
  library rather than fading with it, and is drawn only over a primary
  route, which is where aria.fm-epux.8 put it. The frontend gives that
  prompt `z-30` against the card group's `z-1`, so there it covers a detail
  page too; that difference is .8's to settle, not this track's.
- **`settle` no longer walks the clock by wall time.** The first version
  capped the walk at the longest transition and ran it whenever a frame was
  pending — which a playing bar always leaves pending. Every test reading a
  clock of its own drifted by that cap on every call, and
  `TestBannerReconnecting`'s countdown lost a second to it. It now waits on
  `navTransitioning`, which is `lib/nav`'s `transitioning` as App.tsx passes
  it to PageStack as `animating`: a test with nothing sliding pays no clock
  at all. `settleMotion` waits on the rest, for the tests that measure it.

That last one is also why the base is `Hidden` once its fade is over rather
than left transparent. The frontend does not do this — `<main>` is left at
`opacity: 0` with no `aria-hidden` — but a covered page that is still
findable hands `tt.Find` the wrong one of two identical labels, and five of
the merged tracks' tests clicked the library's copy of a row instead of the
detail page's.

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
