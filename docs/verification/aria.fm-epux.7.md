# aria.fm-epux.7 — Preferences modal and the theme engine, native

Ported surfaces: `PreferencesModal.tsx` (every pane and control),
`Toggle.tsx`, all of `lib/theme/*`, `lib/zoom.ts` and `ZoomHud.tsx`, into
`cmd/native-spike`. 25 tests of this track's own (33 in the module), run
with `SPIKE_SHOTS=<dir> go test -count=1 ./...`; `go vet ./...` and
`gofmt -l .` clean.

## Gates, each demonstrated failing before it was allowed to pass

Mutations were applied to the committed tree and restored with
`git checkout`.

| Gate | Mutation | What it said |
|---|---|---|
| `TestDeriveReproducesTheNativePalette` | solver fits by lightness delta instead of contrast ratio | `card derived #000000, want globals.css's #0f0f0f` (and eight more) |
| `TestRampIsFittedByRatio` | same | ramp off target on every ground |
| `TestCatalogValidates` | same | `catppuccin-mocha: muted sits 1.091:1 from the background; aria.fm's ramp puts it at 1.171:1` |
| `TestCatalogValidates` | Solarized Dark anchored on `base0` (#839496) instead of `base1` | `body text on a card is 4.33:1 against card, below the 4.5:1 needed to read it` — the same 4.33 `docs/theming.md` records for that trap |
| `TestApplyingTokensKeepsTheBrand` | `paletteFrom` lets a derived accent through to `primary` | `primary moved with the theme` |
| `TestPlaybackTabEQ` | EQ debounce set to fire on the same frame | `the EQ wrote before its debounce: "set-eq:flat"` |
| `TestPreferencesChordToggles` | Escape precedence removed from both sides | `Escape left it open` |
| `TestToggleRollsBackOnFailure` | optimistic revert dropped | `the failed save kept the new value` |

Green afterwards: `ok aria.fm/cmd/native-spike`.

## Self-reproduction

Fed aria.fm's own ground and text, `derive` returns globals.css's own
values: `#0f0f0f`, `#171717`, `#1b1b1b`, `#1f1f1f`, `#242424`, `#999999`,
with no warnings. That is the acceptance test `docs/theming.md` sets for
the solver, and `TestDeriveReproducesTheNativePalette` asserts it.

## Omarchy

`readOmarchy` was run against this machine's live
`~/.local/state/omarchy/current/theme/colors.toml` ("spirited-away",
`background = "#000107"`, `foreground = "#cadbe1"`, `mode = "dark"`). It
parses, derives and clears the validator, and `themeChoices` offers it last
as "Omarchy: Spirited Away". With no desktop theme in the context the row
is absent — nothing selects Omarchy automatically.

`TestOmarchyIsOfferedOnlyWhenDetected` skips where there is no Omarchy and
asserts nothing is read on a non-Linux host.

## What is not proven here

- **Screenshots are the eye, not a gate.** 31 frames at 1600/1100/800/622/420
  per pane under `$SPIKE_SHOTS`; they were reviewed by hand against the TSX
  classes, which is how the scrim painting over its children and the
  unstretched dialog were caught. No visual-regression baseline exists for
  the native spike.
- **No real window.** Everything runs under `ui.Tester`. `Context.SetZoom`
  is called by the HUD and asserted through the ladder's state, not against
  a zoomed frame.
- **Nothing was run against the live app**, per the track's standing rule
  for this epic: the fixture backend and the headless tester are the
  instruments.
