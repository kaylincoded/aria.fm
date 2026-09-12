# aria.fm-2kfk — POST /api/AddToQueue exists and the frontend reaches it

A real record, not a template. It is the worked example because it shows the
shape that matters most: a proof that is genuinely partial, saying so.

## What was claimed

`AddToQueue` was restored to `*app.App` after commit `4f6c4b4` removed it, and
the frontend's call to `POST /api/AddToQueue` resolves to a registered
endpoint again.

## How it was checked

The regression was re-created, not simulated: the exported method was deleted
from `app/app.go` exactly as `4f6c4b4` deleted it, the checks were run, then it
was restored and they were run again.

```
$ go test ./cmd/aria-server/ -count=1 -run 'APISurface|FrontendRPC'
```

## What happened

Red, with the method deleted:

```
--- FAIL: TestAPISurfaceMatchesGolden
    the /api surface changed:
      - AddToQueue  (endpoint REMOVED)
--- FAIL: TestFrontendRPCNamesAreRegistered
    frontend calls 1 endpoint(s) that do not exist: [AddToQueue]
```

Green, with it restored:

```
ok  	aria.fm/cmd/aria-server	0.006s
```

Full suite at the same commit: `go test ./... -count=1` — all 15 packages ok.

## Who checked it, from outside

`TestFrontendRPCNamesAreRegistered` reads `frontend/src/lib/backend.ts` from
disk and compares it against the method set obtained by reflection over
`*app.App`. Neither side is the code under test asserting about itself: the
frontend literal and the Go method set are produced independently, and the test
is the first thing that relates them.

## What this does not prove

- **That clicking "Add to queue" queues a track.** No server was started and no
  browser was opened. What is proven is that the endpoint exists and the
  frontend's string resolves to it — not that the request succeeds, that
  Spotify accepts it, or that the queue panel updates. That needs the E2E
  harness in `w1-frontend-proof-05`.
- **That the parked path works.** `parkQueueAdd` fetches track metadata through
  `*webapi.Client`, which is a concrete type on `App` with no seam a test can
  substitute. Only its URI-validation branch is covered, because that branch
  returns before touching the client.
- **That the queue badge shows a number to a user.** The counters are asserted
  in isolation; nothing rendered them.
