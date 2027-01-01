# The listening room: how to try it

Epic aria.fm-kw5t, branch `epic/listening-room`. Each check below names the gate it resolves.
Scrobbling and Discord are not part of it: they are on `epic/connections`.

## Start it

Close the aria.fm you have open first (one instance at a time), then:

```bash
task dev
```

The pinned librespot-ffi has everything below. `ARIA_LIBRESPOT_FFI=<path>` runs another build.

## 1. Color from the cover (gate aria.fm-bno3)
Play something warm, something cold, something near-gray and something vivid. The window
should retint in one smooth fade per song: the background, its wash and the lyrics glow.
The playing row's tint takes the cover's color (aria.fm-kw5t.4). The brand never changes:
the rose play button, seek line, the playing row's edge and bars, hearts, Shuffle and the
wordmark stay rose under every cover (aria.fm-kw5t.3). A gray cover leaves the theme as it is; yellows read as
gold, not olive. Preferences ▸ Appearance ▸ "Color from the cover" turns it off and
it stays off after a restart.

Only the two aria.fm themes, dark and light, take the cover's color (aria.fm-kw5t.7). Pick the
aria.fm marked LIGHT in Appearance and play the same songs: the page, sidebar, bar and lyrics should
all take each cover's color. Then pick Nord or Catppuccin Latte: the window should not
change with the song, and the switch should be dimmed and say which themes it works with.
Go back to the light aria.fm: the cover's color returns at once.

## 2. Light themes (gates aria.fm-uqxw, aria.fm-i0vn, aria.fm-fykx)
Preferences ▸ Appearance: the aria.fm marked LIGHT and seven more. Look at Library, an album and artist header,
Now playing and lyrics, Preferences. Pick Catppuccin Latte,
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

## 5. Search without a Client ID (gate aria.fm-mg1o)
Search goes through the playback session first and the Web API only
behind it. Search a song, an artist, a podcast; open every tab, scroll past the first page,
try the palette. `aria.log` says `search answered by=session` or `by=webapi`.
`ARIA_SEARCH=webapi` forces the old path if results look wrong; `ARIA_SEARCH=session` forces
the new one. Full steps: `session-search.md`. Background: `docs/research/sign-in-without-a-client-id.md`.

## Decisions waiting on you
- aria.fm-4vgw.2: the dim sidebar status lines miss AA (measured ratios and two options on the bead).
- Clear queue uses Undo rather than a confirmation (PARITY row); say if you want a confirm.
- Session search's "unavailable" message is a toast, not a page state (PARITY row, awaiting you).
