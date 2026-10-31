# Porting frontend/src to MyGo native UI

Epic aria.fm-epux. This module (`cmd/native-spike`, its own `go.mod`, Go
1.27) draws aria.fm's whole UI with MyGo's native `ui` package
(github.com/egoist/mygo/ui): no Electron, no webview, `app.App` in-process.

## The one rule

**Port, don't design.** Every surface reproduces its TSX component 1:1:
geometry, spacing, colors, type sizes, breakpoints, copy, states (loading,
empty, error, disabled, hover), keyboard, right-click menus and every link.
Read the component *and* the classes it uses in `frontend/src/globals.css`
before writing a line. Where MyGo can't do what the CSS does, get as close as
it allows and write down what differs in your report — never fill a gap with
a design of your own, never drop a feature quietly.

## Reading the TSX as DIPs

- Tailwind spacing: 1 unit = 4 DIPs (`p-3` = 12, `gap-1.5` = 6).
- Text: `text-[10px]` 10, `xs` 12, `sm` 14, `base` 16, `lg` 18, `xl` 20,
  `2xl` 24, `3xl` 30, `4xl` 36, `5xl` 48 (constants in `shell.go`).
- Radius: the theme sets `--radius: 1rem`, so **`rounded` and `rounded-lg`
  are 16**, `rounded-md` 12, `rounded-sm` 8, `rounded-xl` 20,
  `rounded-full` a pill (`rounded`, `roundMD`, `roundSM`, `roundXL`,
  `roundFull`).
- Breakpoints compare the **window** width `w`: xs 520, sm 640, md 768,
  lg 1024 (`bpXS`…`bpLG`). `md:hidden` is `if w < bpMD`.
- Colors: `s.k` holds every token (`theme.go`); `text-muted-foreground/80`
  is `withAlpha(k.mutedForeground, 0.8)`.
- Fonts: Creato Display is inherited from the root; `font-mono` is
  `.Font(fontMono)`; `tabular-nums` is `.FontFeatures("tnum")`;
  `font-light` 300, `font-medium` 500, `font-semibold`/`font-bold` 700
  (globals.css maps 600–700 to Creato's Bold cut).
- Cursor: Tailwind v4's preflight leaves a `<button>` the arrow, so a
  button or link gets **no** `Cursor(ui.CursorPointer)`. Only what the TSX
  or globals.css gives `cursor-pointer` / `cursor: pointer` shows the hand.
- `uppercase tracking-widest` = `strings.ToUpper` + `.LetterSpacing(0.1 × size)`.
- Icons: `icon("kebab-name")` / `solidIcon(...)` for `fill="currentColor"`,
  named as the TSX imports them (`<Mic2>` → `"mic-2"`). A glyph not yet in
  `icons_gen.go`: run `python3 tools/genicons.py ../../frontend/src
  /home/kaylin/Projects/aria.fm/frontend/node_modules/lucide-react/dist/esm/icons icons_gen.go`.

## Where things go

You own new files for your track. Add, don't edit, wherever you can:

| Need | Use |
|---|---|
| A page for a route | `registerPage("album", (*shell).albumPage)` in `init`, in your own file |
| A side panel (queue) | `registerPanel` |
| A dialog / stage over everything | `registerOverlay` |
| A Library tab | `libraryTabs["albums"] = …` |
| Page state that survives frames | `pageState(s, r, func() *myState {…})` |
| Feature state with no route | `featureState(s, "palette", …)` |
| Backend data | `v, done, err := load(s, "album:"+id, func(b Backend) (*types.Album, error) {…})` — fetched once beside the main thread, redraws when it lands; `s.forget(key)` refetches |
| A backend call that acts | `s.do(name, failPrefix, fn)` (toasts the failure) or `s.run` |
| Saved / followed state | `s.isSaved`, `s.ensureKnown`, `s.toggleSaved`, `s.preloadSaved` (libset.go) |
| A toast | `s.toast(msg, toastInfo, "queue")` |
| A context menu | `if el.RightClicked() { s.openMenu(el, s.albumMenu(&a)) }` — the four menus are in `menus.go` |
| Navigation | `s.navAlbum(id)`, `s.navArtist`, `s.navPlaylist`, `s.navRadio(seed)`, `s.nav.back()` |
| A track list | `s.trackRow(c, key, &t, trackRowOpts{…}, w)` — TrackRow.tsx with every prop |
| Fixture data | methods on `*fixture` in **your own** `fixture_<track>.go` |

Shared files (`shell.go`, `bar.go`, `chrome.go`, `trackrow.go`, `menu.go`,
`menus.go`, `libset.go`, `load.go`, `nav.go`, `theme.go`) are other tracks'
too. Edit one only when your track can't be done without it, keep the edit
small, and list it in your report. The motion track (aria.fm-epux.9) and the
theme track (aria.fm-epux.7) own `shell.go`/`bar.go` and `theme.go`
respectively.

All state belongs to the main thread. Never touch `s` from a goroutine:
come back through `s.update(func(){…})`.

## Testing

Every page gets a `<track>_test.go`:

```go
s, tt, calls := newTestShell(t, 1280, 800, false) // fixture, signed in, playing
s.navigate(route{kind: "album", id: "al-1"})
settle(tt)                                         // loads land, frames redraw
shot(t, tt, "album-1280")                          // $SPIKE_SHOTS/album-1280.png
```

Assert texts (`tt.HasText`), clicks (`tt.Click(label)`, `tt.RightClick`),
backend calls (`next(t, calls)`), and look at screenshots at 1600, 1100,
800, 622 and 420 wide next to the real component. Run:

```sh
SPIKE_SHOTS=/tmp/shots go test -count=1 ./...
```

`go vet ./...` and `gofmt -l .` must be clean.

## Out of scope

The motion of the page stack and the bar (aria.fm-epux.9) — draw end
states. Don't launch the real app; the fixture and the tester are how you
see your work.
