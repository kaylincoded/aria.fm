# Backfill triage — the 97 bare closes, in writing

97 issues were closed with no reason at all: 94 with the literal word
`Closed`, 3 empty. That was 44% of everything closed, and the audit's central
finding (aria.fm-eazm, w6-proof-enforcement-12).

This is the triage. One line per issue, three buckets, and a reason in each
line rather than a bucket label on its own.

## Reconciling 97 → 93

Four of the 97 were reopened and gated by `aria.fm-t0si` while this workstream
was in progress — `aria.fm-a8t`, `-80l`, `-ota`, `-b1h`, each of which closed
with the literal word `Closed` while its implementation note named a test
nobody had run. They are no longer closed, so they are not triaged here; they
are open work with a gate and an acceptance criterion.

    93 triaged below
  +  4 reopened and gated by aria.fm-t0si
  ─────
    97

## Buckets

| bucket | count | meaning |
|---|---|---|
| **waived-by-age** | 45 | the session is gone, the code has moved, reconstructing proof costs more than it returns |
| **provable-now** | 35 | a test could still be written today against code that still exists |
| **contract-covered** | 13 → **12** | C-1..C-6 proves it as a side effect; no separate test needed. One of the 13 (`aria.fm-2ve`) fell out when C-1's artifact was actually produced — see the correction below |

**waived-by-age is the largest, which is the honest outcome.** The plan said in
advance that it would be, and that a triage claiming all 97 were retro-provable
would be the same overclaim the audit was written about. 45 of 93 is what the
code actually supports: this project migrated from Wails to Electron, and a
large share of the bare closes are Wails-era UI work whose files no longer
exist.

**provable-now is not a promise to write 35 tests.** It is a statement that
the code is still there and a test would be normal work, so if one of these
regresses, writing the test then is cheap. Routing them into the contracts is
separate work and is not claimed here.

## Correction, 2026-09-19: one contract-covered line did not survive its contract

This document was written before C-1 had a proof artifact. Three of the 13
contract-covered lines (`aria.fm-5bc`, `-q6b`, `-2ve`) leaned on C-1, and
`aria.fm-rop9.md` said so plainly in its own limits section: "Those three are
as unproven as C-1 is."

C-1 now has one — `aria.fm-e45f`, `docs/verification/aria.fm-e45f.md` — and it
was checked against all three rather than assumed to discharge them. Two hold.
**`aria.fm-2ve` does not**, and its row has been changed rather than left to be
discovered again: a contract proof of C-1's shape runs for two minutes and the
bug it was routed to is a stop after thirty. The gap is `aria.fm-0fdd`.

**Update, same day: the soak has now run.** `aria.fm-0fdd` is closed by
`docs/verification/aria.fm-0fdd.md` — 62 minutes of continuous playback under
the live lock, three channels, both negative controls passing. The stop did
**not** reproduce. That closes the coverage gap and **does not close
`aria.fm-2ve`**, which is intermittent: one hour in which a random failure did
not appear is one sample, and the recovery path was never exercised. The row
below stays as it is.

This is the failure mode the triage's own "Method, and its limits" section
warned about, arriving on schedule: a bucket is a judgement, and one of these
judgements was made about a proof that did not exist yet. It cost one row of
thirteen. The check that caught it was running the contract and then reading
the lines back, which is the only thing that could have.

## Method, and its limits

Three agents triaged the 93 in parallel, each reading `bd show` for every issue
in its chunk — title, description, notes. The close reason is empty by
definition, which is the whole point: the judgement is about what the issue was
*for*, not what its closer said.

Verified before being believed:

- every one of the 93 ids appears exactly once; **0 missing, 0 extra**
- buckets sum to 93, and 93 + 4 reopened = 97
- ten lines sampled at random and checked against the repo. Four verified in
  full: `aria.fm-uxx` (waived — `main.go` and the Wails RGBA window are gone;
  confirmed absent), `aria.fm-sh6` (provable — `imgproxy.go` still has both
  `http.Redirect` calls and `imgproxy_test.go` exists), `aria.fm-4tf`
  (provable — the `e.repeat` guard is still in `App.tsx`), `aria.fm-uw6y`
  (contract-covered — C-2, the relay is the path grant 1 takes).

The honest limit: a bucket is a judgement, not a measurement. Three different
readers would produce a different split at the margin, particularly between
provable-now and waived-by-age for UI work that half-survived a migration. What
this document fixes is that the 97 are no longer an undifferentiated number in
an audit — each one now says what it is and why.

## The triage

| issue | bucket | why |
|---|---|---|
| aria.fm-m9v.13 | waived-by-age | the scaffold it built was Wails3 and the app is Electron now (electron/main.js, no wails.json), so its one acceptance — `wails3 dev` opens a window — has nothing left to run against |
| aria.fm-y9t.1 | provable-now | Sidebar.tsx + PageStack.tsx + lib/nav.tsx are still the shell; a nav-switches-page scenario drops into frontend/e2e against the existing fixture backend |
| aria.fm-y9t.2 | provable-now | NowPlayingBar.tsx is live and frontend/e2e/transport.spec.ts is already its home — scrub, prev/next, shuffle/repeat toggles are normal additions there |
| aria.fm-y9t.3 | provable-now | TrackRow.tsx is still the single shared row across Library/Search/Queue; click-to-play and add-to-queue assert cleanly over the e2e fixture catalog |
| aria.fm-y9t.4 | provable-now | LibraryPage.tsx still renders saved tracks and plays on click; the infinite-scroll half was deliberately superseded by aria.fm-ug8, so the test targets list-render + play, not the dead paging sentinel |
| aria.fm-5bc | contract-covered *(all but one clause)* | C-1 — a real playback session driven through Aria's own StartWithToken/Spirc pipeline (internal/librespot/session.go) is precisely what C-1 puts on the rig; controller mode is the thing C-1 exercises, not an adjacent concern. **Discharged by `aria.fm-e45f`**, which additionally captured the PCM off Aria's own audio stream — the hard reading of "no other device involved". Its second acceptance sentence, that a phone's Connect picker can transfer playback TO Aria, is not covered: that needs a second device |
| aria.fm-y9t.5 | provable-now | SearchPage.tsx and its kind tabs survive intact; the e2e fixture catalog already carries search-shaped data to assert tabs and result rendering against |
| aria.fm-y9t.6 | waived-by-age | acceptance was "a normal user could browse for an hour without a dead-end", which was never falsifiable, and the polish surface it named has been re-designed wholesale since |
| aria.fm-m9v.6 | waived-by-age | milestone rollup over M1.A-E; nothing is provable at this altitude that its children do not carry, so a separate proof would be theatre |
| aria.fm-y9t | waived-by-age | epic umbrella over y9t.1-.6; the leaves hold whatever proof exists and the parent adds only a second copy of it |
| aria.fm-m9v.7.8.1 | provable-now | all twelve save/follow methods are still in internal/webapi/client.go (lines ~946-1119) and the stub-RoundTripper pattern in client_errors_test.go is exactly the harness they need |
| aria.fm-m9v.7.8.2 | provable-now | lib/contextMenu.tsx + components/ContextMenu.tsx are unchanged in shape; open-on-right-click, ESC-closes-submenu-first and arrow-key nav are ordinary Playwright assertions |
| aria.fm-m9v.7.4.1 | provable-now | PlaylistPage.tsx exists and its Go half (GetPlaylistTracksAll) is already under test; the page-render and hero assertions are a normal e2e addition |
| aria.fm-m9v.11.1 | contract-covered | C-4 — the embed survived into loader_linux.go/loader_darwin.go, and C-4's N-1 -> N run cannot launch version N at all unless the embedded cdylib extracts and dlopens, so the per-platform update run proves it as a side effect |
| aria.fm-m9v.7.8.3 | provable-now | lib/menus/{track,album,artist,playlist} and lib/librarySet.ts are live, and lib/spotifyURL.test.ts already proves the share-link half — the toggle/cache half is the same kind of vitest work |
| aria.fm-m9v.7.9 | provable-now | LikeButton.tsx and app.go ShuffleLibrary (line ~1395) both still exist; the 403-restriction retry is a plain app-package test in the style of add_to_queue_test.go |
| aria.fm-m9v.7.10 | waived-by-age | a one-session grab bag whose halves have split: the WebKitGTK right-click fix died with Wails, the OAuth bind-before-browser race belongs to C-2's human run, and only the webapi retry survives — already guarded by client_errors_test.go |
| aria.fm-m9v.7.8.4 | provable-now | every wiring point it names (TrackRow, AlbumPage/ArtistPage heroes, NowPlayingBar cover and artist link) still exists; it shares one right-click e2e spec with aria.fm-m9v.7.8.2 |
| aria.fm-m9v.7.8 | waived-by-age | epic umbrella over the four M2.X children, which between them already account for the whole surface |
| aria.fm-m9v.11.2 | provable-now | PreferencesModal.tsx is live and frontend/e2e/preferences.spec.ts already drives it — asserting the Account and About tabs render real profile/version data is an addition to a spec that exists |
| aria.fm-m9v.11.3 | contract-covered | C-4 — this issue IS self-update (internal/updater, GitLab releases, stage-and-swap); C-4's per-platform N-1 -> N runs are its proof by definition |
| aria.fm-m9v.11.4 | contract-covered | C-4 — the linux tar.gz is still the shipped artifact (scripts/release-manifest.sh classifies it), and C-4's Linux run installs and updates exactly that tarball; C-5's sweep additionally covers its signature |
| aria.fm-iwv | provable-now | not merely provable but already proven — client_paging_test.go asserts the ordered assembly and parent-fetched-once invariants this issue's acceptance names; the work is to cite it, not to write it |
| aria.fm-ug8 | provable-now | same file covers its acceptance: GetSavedAlbumsAll ordering/unwrap and the GetFollowedArtistsAll sequential cursor walk are both under test today |
| aria.fm-b0j | waived-by-age | its own notes record the verification as never done, the acceptance demands a React Profiler before/after capture, and list rendering has since moved to react-virtuoso — the thing to profile is no longer the thing that was written |
| aria.fm-ozw | provable-now | the fix is live and commented in internal/mpris/server.go (seekRelative exported via ExportMethodTable) and the acceptance is literally `go vet ./...`, re-runnable this minute |
| aria.fm-ye6 | waived-by-age | the one open question was whether WebKitGTK honors Cache-Control off a Wails v3 ServeHTTP route, and that runtime is gone; internal/imgproxy outlived the port and carries its own tests, so nothing is pending |
| aria.fm-q2x | waived-by-age | a faint-overlay hero whose stated gate was visual sign-off; HeroBackdrop.tsx exists but no non-subjective assertion is worth building for an alpha knob |
| aria.fm-4tf | provable-now | the e.repeat guard still sits in App.tsx's onKey and the Playwright harness can dispatch a repeat keydown and count toggles — route to the frontend e2e transport scenarios |
| aria.fm-3dk | waived-by-age | the gutter logic this fixed was rewritten wholesale by the artist-page HIG pass (eq glyph, accent bar), so there is no longer a 3dk-shaped state to assert |
| aria.fm-k0i | waived-by-age | react-virtuoso landed but the claim was "smooth in WebKitGTK", and that webview was replaced by the Electron/Chromium shell — the measurement cannot be reproduced |
| aria.fm-e9d | provable-now | monthly listeners shipped via the pathfinder AuthedGet path and app/overview_test.go already parses stats.monthlyListeners — name that test and the session-gated fallback case |
| aria.fm-efo | waived-by-age | the cdylib now comes from the pinned librespot-ffi.version fetch, but the CI-cost claim was measured against a pipeline that has since been rewritten; nothing left to test |
| aria.fm-hvg | provable-now | LibraryPage still owns the failed-initial-load path and frontend/e2e/degraded.spec.ts is the right home for a fixture that 500s the first GetSavedTracks and asserts recovery without a false empty state |
| aria.fm-ufn | provable-now | already proven in tree — internal/auth/token_test.go TestPostToken_RetriesTransient5xx / _Retries429 / _InvalidGrantIsRevoked cover both branches this issue named |
| aria.fm-dvt | waived-by-age | PageStack ships the push/pop slide, but "matches the vpx feel" is an animation judgement with no assertable outcome and the reference session is gone |
| aria.fm-so5 | waived-by-age | the gate is visible in PageStack's willChange ternary, but its whole point was a WebKitGTK compositor cost that no longer exists post-Electron |
| aria.fm-q3a | waived-by-age | BackBar is plain bg-background today, yet the reblur-per-frame and NVIDIA-artifact premise died with the WebKitGTK webview; asserting a CSS class is not proof of the fix |
| aria.fm-uxx | waived-by-age | main.go and the Wails RGBA window it edited were deleted outright — the code the proof would cover is gone |
| aria.fm-f41 | waived-by-age | descriptionless umbrella for the Wails-to-Electron move; the migration is self-evident from the tree and there is no single behavior to test |
| aria.fm-q6b | contract-covered | C-1 — the Emitter/wshub/aria-server seam is what playback transport runs over, so a real-session transport proof exercises /api and /ws as a side effect. **Discharged by `aria.fm-e45f`**: 158 frames across 8 event types reached a browser over /ws while every command went out over /api |
| aria.fm-ey8 | provable-now | SearchPage still exists and "click Search tab, expect the input focused" is a two-line assertion in the existing Playwright harness |
| aria.fm-mr8 | waived-by-age | ShaderBackdrop shipped, but a breathing palette gradient is a visual/GPU judgement made in the old webview; reconstructing that proof costs more than it returns |
| aria.fm-b39 | waived-by-age | dependency bump long since superseded by later electron-builder work; the advisory state it cleared no longer describes the tree |
| aria.fm-xv3 | waived-by-age | Wails is gone from go.mod and main.go no longer exists — removal is self-evident on inspection and no test would add anything |
| aria.fm-bq1 | waived-by-age | routine go-keyring/purego patch bumps whose only proof was "it still builds", already overtaken by later dependency work |
| aria.fm-l9t | waived-by-age | Electron major upgrade proven at the time by hand smoke-testing a build that no longer exists; the version pin has moved on since |
| aria.fm-xkn | waived-by-age | vite ^8 and plugin-react ^6 are the current state of frontend/package.json; the upgrade itself leaves nothing behind to assert |
| aria.fm-f6w | waived-by-age | lucide-react ^1.17.0 is in the tree; an icon-rename sweep is proven by the typecheck that already runs, not by a retro test |
| aria.fm-fmu | waived-by-age | react ^19 is the current dependency; the migration's proof was a one-off UI smoke pass in a session that is gone |
| aria.fm-bb5 | waived-by-age | same removal as aria.fm-xv3 and equally self-evident — the Wails entrypoint, deps and packaging script are all absent |
| aria.fm-6al | waived-by-age | four hand-tuned visual treatments (scrim, cues, always-visible hearts, slider hit targets) judged against a HIG mockup; no assertable outcome survives |
| aria.fm-56x | waived-by-age | the deliverable is a static site in a separate repo entirely — outside anything this tracker's contracts can prove |
| aria.fm-kzr | provable-now | the PKGBUILD, rpm spec and flatpak manifest all still install aria.png from the staged tarball, so a packaging conformance check (like updater's asset_conformance_test.go) is normal work |
| aria.fm-chd | contract-covered | C-4 — a Windows N-1 to N self-update run is exactly what proves the NSIS asset resolves, applies, and that About stops claiming package-manager management |
| aria.fm-2ve | ~~contract-covered~~ **NOT COVERED** | C-1 has its proof artifact now (`aria.fm-e45f`) and it does not reach this. The original line read "a swallowed PlayerEvent that silently stops playback after ~30min is the failure a real-session transport proof exists to catch" — but that proof is a two-minute transport sequence, and this bug's defining property is a stop after about thirty. The run saw `EndOfTrack` fire once on a natural track end; `Stopped` and `Unavailable` never appeared. Needs a soak, tracked as `aria.fm-0fdd` |
| aria.fm-xrj | waived-by-age | descriptionless batch of direct Go dependency bumps; the versions have since moved again and nothing behavioral was claimed |
| aria.fm-4p9 | waived-by-age | typescript ^7 with plain tsc is the current frontend toolchain; a typechecker migration is proven by CI running, not by a backfilled test |
| aria.fm-1ip | contract-covered | C-6 (discharged) — the Origin allowlist on /api and /ws is the local surface C-6 proves rejects what it should; TestOriginGuard and wshub's cross-origin test already sit under it |
| aria.fm-9d8 | contract-covered | C-6 (discharged) — refusing to render a port-squatter's HTML is the same trust boundary, and electron/shell-guard.test.js is the artifact under that contract |
| aria.fm-lcl | provable-now | validateAssetURL still enforces the gitlab.com host rule and internal/updater/updater_test.go TestValidateAssetURL is the named proof |
| aria.fm-mzy | provable-now | the https-scheme rejection lives in the same validateAssetURL guard and is covered by the same TestValidateAssetURL case |
| aria.fm-2nn | provable-now | app/overview.go now marshals the GraphQL variables (:62) and app/overview_test.go already exists — assert a quote-bearing artist id round-trips as JSON, not interpolation |
| aria.fm-nq0 | provable-now | decodePlaylistDescription still sits at PlaylistPage.tsx:323 as a pure string function and vitest is wired — feed it HTML-flavoured input and assert text-only out |
| aria.fm-sh6 | provable-now | internal/imgproxy/imgproxy.go still calls http.Redirect(w,r,raw,...) at :107 and :116 and imgproxy_test.go exists — an httptest case on a non-allowlisted host pins the fallback |
| aria.fm-tvt | waived-by-age | the firstItemIndex fix is in LibraryPage.tsx with the ticket named in the comment, but reproducing a react-virtuoso size-cache desync needs mocked paging plus a like mid-scroll in headless chromium — that is a repro project, not a test |
| aria.fm-0x2 | waived-by-age | the state this issue created was reversed: signing came back as minisign in aria.fm-bwq/7s8r, so there is no SignPath-free claim left to prove |
| aria.fm-hgb | provable-now | buildTrackMenu is wired into NowPlayingBar at :418 and the playwright harness already drives the transport — a right-click on the track name asserting the menu opens is ordinary work |
| aria.fm-ind | waived-by-age | a Taskfile target and README lines from the de-Wails transition; the dev flow has since moved to electron and the broken target is long gone |
| aria.fm-0df | waived-by-age | dev-only sidecar cwd ergonomics with no product surface and no runner that would exercise an unpackaged spawn |
| aria.fm-ouu8 | provable-now | ArtistPage.tsx wires buildAlbumMenu with onContextMenu on the cards (:526, :611) and the e2e backend fixtures cover artist data — a right-click assertion on an album card is normal work |
| aria.fm-dec0 | waived-by-age | a one-off v0.6.3 dmg build and upload, three releases back; nothing reconstructable and nothing left to assert |
| aria.fm-k46j | waived-by-age | the dialogue engine only ever existed on the dialogue-engine branches — no such package in the tree, so there is no code left for a determinism test to cover |
| aria.fm-bwq | contract-covered | C-4 per-platform self-update N-1 → N is exactly this: AppImage asset selection and the $APPIMAGE swap are what that contract exercises |
| aria.fm-7s8r | contract-covered | C-5 release signing and signature sweep proves the stated acceptance criterion (installer and AppImage minisigs present and verifying on the release) as a side effect |
| aria.fm-q47y | provable-now | internal/audio/eq/eq.go plus eq_test.go are in the tree — the golden frequency-response tests the issue asked for are writable, and partly already there |
| aria.fm-1eot | waived-by-age | installing an agent orchestration framework is workstation tooling, not product code; nothing in aria.fm regresses if it is absent |
| aria.fm-6lrq | waived-by-age | README content sync against a version window that has since moved on; no checkable invariant survives the edit |
| aria.fm-t6s4 | provable-now | docs/ still exists and the close claim is literally "no Wails-era references left" — a grep guard in CI proves it today in seconds |
| aria.fm-fb7u | waived-by-age | the mechanism was deleted by aria.fm-wmj1, which removed the position:fixed FrostPanel img entirely — the overflow this bug turned on no longer exists to be tested |
| aria.fm-2ew3 | waived-by-age | mid-transition compositing dip and section settle order are visual timing judgements; no assertion short of pixel capture distinguishes fixed from broken |
| aria.fm-135s | provable-now | the sr-only RadixDialog.Title/Description are at CommandPalette.tsx:504-505 and palette.spec.ts already drives the dialog — assert its accessible name and description |
| aria.fm-wmj1 | waived-by-age | a deletion of a full-viewport blur layer plus a stagger fill-mode change; both are visual-only and leave nothing behind to assert |
| aria.fm-zdr6 | provable-now | the Go side survives as internal/imgproxy/frost.go with frost_test.go — the blurred rendition and its disk cache are testable without touching the browser |
| aria.fm-dakj.2 | waived-by-age | superseded by aria.fm-wl67.1, which re-landed the local half under History{} and left the stats.fm toggle on an archive branch — proving this shape means testing an archived branch |
| aria.fm-h9f9 | contract-covered | C-2 both OAuth grants necessarily starts from the signed-out stage, so running that contract exercises this screen |
| aria.fm-uw6y | contract-covered | C-2 both OAuth grants; the relay is the path grant 1 now takes, so C-2 cannot pass without it working |
| aria.fm-p5no | waived-by-age | P3 rail layout polish — a bounding-box assertion is brittle enough that nobody would keep it, and no behavior changed |
| aria.fm-df1h | provable-now | LyricsPage.tsx:101 carries the aria-label "Close lyrics" — toggle lyrics from the transport, click it, assert the surface closes |
| aria.fm-wl67.1 | provable-now | internal/playlog, internal/store/plays.go and migration 004 are on main with tests; the comment's own gap ("no real session run, GetPlayLogCount > 0 unverified") is a normal store-level assertion to add |
| aria.fm-bq4w | provable-now | Sidebar.tsx now has zero queue references and queue.spec.ts already proves the transport toggle — assert the rail has no queue row while the panel stays reachable |
| aria.fm-ioc7 | waived-by-age | concentric-radius hover inset is pure CSS geometry; the fix is invisible to any assertion that is not a screenshot diff |
| aria.fm-in7b | waived-by-age | the fix depends on a 220ms close grace and sampled pointer travel — a hover-sequence test would be timing-flaky enough to be worse than no test |
