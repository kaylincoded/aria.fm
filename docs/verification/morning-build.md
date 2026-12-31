# Morning build: how to try it

Epic aria.fm-kw5t, branch `epic/morning-build`. Everything here passed the full test suite,
lint on all four targets, the cross builds, the coverage ratchet and the provider boundary,
locally and in CI. None of it has met a real account, a real ear or real eyes yet: that is
what this page is for. Each check below names the gate it resolves.

## Start it

Close the aria.fm you have open first (one instance at a time), then:

```bash
cd ~/Projects/aria.fm.epic-morning-build
go build -o build/bin/aria.fm ./cmd/aria.fm
ARIA_LIBRESPOT_FFI=~/Projects/aria.fm-artifacts/morning-build/librespot_ffi.so build/bin/aria.fm
```

The cdylib is a local librespot-ffi build (fork `feat/queue-edit-crossfade` + ffi
`feat/authed-request`, sha256 `ae6e835c…d124624`, ISA check clean). Without it, the app runs
on the released v0.1.21: everything works except queue editing, crossfade and session search,
which then say they are unavailable or fall back.

## 1. Color from the cover (gate aria.fm-bno3)
Play something warm, something cold, something near-gray and something vivid. The window
should retint in one smooth fade per song: the background, its wash and the lyrics glow.
What plays now takes the cover's color: the playing row's tint, edge and bars, and the seek
line (aria.fm-kw5t.4). The brand never changes: the rose play button, hearts, Shuffle and
the wordmark stay rose under every cover (aria.fm-kw5t.3). A gray cover leaves the theme as it is; yellows read as
gold, not olive. Preferences ▸ Appearance ▸ "Color from the cover" turns it off and
it stays off after a restart.

## 2. Light themes (gates aria.fm-uqxw, aria.fm-i0vn, aria.fm-fykx)
Preferences ▸ Appearance: seven light themes. Look at Library, an album and artist header,
Now playing and lyrics, Preferences, with cover color on and off. Pick Catppuccin Latte,
quit, relaunch: no black flash at launch. Open a dialog on a light theme: the page dims, it
does not go charcoal.

## 3. Queue editing (gate aria.fm-j1dw)
Queue five songs. Remove one with the × (hover) and one with Delete; drag the fifth to
second (or Alt+Up); Clear, Undo, Clear again. Your phone's queue should match after each
step. While the phone plays, the panel should say to change the queue there.

## 4. Crossfade and gapless (gate aria.fm-q23k)
Preferences ▸ Playback ▸ Crossfade (last rows). Set 6 s, let two unrelated songs meet: an
equal-power overlap. An album that flows track to track (a live album) should play straight
through with no fade and no gap. Next during a fade cuts at once. EQ and mono still apply.

## 5. Scrobbling and Discord (gates aria.fm-4oas, aria.fm-qfmf, aria.fm-suru)
Preferences ▸ Connections. ListenBrainz works now: paste your token from
listenbrainz.org/settings, play a song past half, check your profile. Last.fm and Discord need
ids only you can make (a Last.fm API account; a Discord application named aria.fm); then
start with `ARIA_LASTFM_API_KEY=… ARIA_LASTFM_SECRET=…` and/or `ARIA_DISCORD_CLIENT_ID=…`.
Full steps: `morning-build-integrations.md`.

## 6. Search without a Client ID (gate aria.fm-mg1o)
With the cdylib above, search goes through the playback session first and the Web API only
behind it. Search a song, an artist, a podcast; open every tab, scroll past the first page,
try the palette. `aria.log` says `search answered by=session` or `by=webapi`.
`ARIA_SEARCH=webapi` forces the old path if results look wrong; `ARIA_SEARCH=session` forces
the new one. Full steps: `session-search.md`. Background: `docs/research/sign-in-without-a-client-id.md`.

## Decisions waiting on you
- aria.fm-4vgw.2: the dim sidebar status lines miss AA (measured ratios and two options on the bead).
- Clear queue uses Undo rather than a confirmation (PARITY row); say if you want a confirm.
- Session search's "unavailable" message is a toast, not a page state (PARITY row, awaiting you).
- Before release: the Last.fm key and Discord id as masked CI variables; the fork and ffi
  branches pushed, librespot-ffi released and pinned (the usual dpa4.15 path).
