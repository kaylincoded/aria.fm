// Command key-proof plays the same songs through the app, as the window
// would, and records how long each takes to start: the driver half of the
// live proof for kept audio keys (aria.fm-dpa4.9). The key traffic itself is
// read afterwards from the log, by another tool.
//
// It opens the app as internal/boot does, minus the window, on the
// signed-in account, takes this computer's device and plays music for a
// minute or so. The songs are the account's first liked songs. Plays are not
// recorded in the listening history (ARIA_HISTORY=off).
//
//	key-proof -mode cold|warm|spoil -out FILE [-songs 8] [-dwell 5s]
//
// cold drops every kept key first; warm keeps them; spoil reseals every
// kept key as a wrong one, which the engine must catch before any audio
// plays, then ask once for the right one.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aria.fm/app"
	"aria.fm/internal/audiokeys"
	"aria.fm/internal/boot"
	"aria.fm/internal/cache"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/store"
	"aria.fm/pkg/types"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "key-proof: %v\n", err)
		os.Exit(2)
	}
}

// Song is one play: how long from the request to the player playing it.
type Song struct {
	URI    string `json:"uri"`
	Name   string `json:"name"`
	Played bool   `json:"played"`
	Ms     int64  `json:"ms"`
}

// Run is what a run writes.
type Run struct {
	Mode  string    `json:"mode"`
	Start time.Time `json:"start"`
	Kept  int       `json:"kept_before"`
	Songs []Song    `json:"songs"`
}

type recorder struct {
	playing chan string
}

func (r *recorder) Emit(ev app.Event) {
	e, ok := ev.(app.PlayerReported)
	if !ok || e.Name != "player:playing" {
		return
	}
	var p struct {
		Track string `json:"track"`
	}
	_ = json.Unmarshal([]byte(e.Data), &p)
	select {
	case r.playing <- p.Track:
	default:
	}
}

func run() error {
	mode := flag.String("mode", "", "cold, warm or spoil")
	out := flag.String("out", "", "the JSON file to write")
	songs := flag.Int("songs", 8, "how many liked songs to play")
	dwell := flag.Duration("dwell", 5*time.Second, "how long each song plays")
	within := flag.Duration("within", 30*time.Second, "how long a song has to start")
	flag.Parse()
	if *out == "" || (*mode != "cold" && *mode != "warm" && *mode != "spoil") {
		return errors.New("-mode cold|warm|spoil and -out FILE are required")
	}
	if os.Getenv("ARIA_HISTORY") == "" {
		_ = os.Setenv("ARIA_HISTORY", "off")
	}

	kept, err := prepare(*mode)
	if err != nil {
		return err
	}
	fmt.Printf("key-proof: %s run, %d kept keys before it\n", *mode, kept)

	rec := &recorder{playing: make(chan string, 64)}
	a, _, err := boot.Open()
	if err != nil {
		return err
	}
	a.SetEmitter(rec)
	go a.Startup()
	defer a.Shutdown()
	if err := waitReady(a); err != nil {
		return err
	}
	if err := refuseOtherDevice(a); err != nil {
		return err
	}
	page, err := a.GetSavedTracks(*songs, 0)
	if err != nil {
		return fmt.Errorf("liked songs: %w", err)
	}
	r := Run{Mode: *mode, Start: time.Now().UTC(), Kept: kept}
	for _, it := range page.Items {
		if !strings.Contains(it.Track.URI, ":track:") {
			continue
		}
		s := Song{URI: it.Track.URI, Name: it.Track.Name}
		drain(rec.playing)
		at := time.Now()
		if err := a.Play(types.PlayRequest{URIs: []string{s.URI}}); err != nil {
			fmt.Printf("key-proof: play %s: %v\n", s.Name, err)
		} else if waitPlaying(rec.playing, s.URI, *within) {
			s.Played, s.Ms = true, time.Since(at).Milliseconds()
		}
		fmt.Printf("key-proof: %-40.40s played=%v %dms\n", s.Name, s.Played, s.Ms)
		r.Songs = append(r.Songs, s)
		time.Sleep(*dwell)
	}
	_ = a.Pause()
	b, _ := json.MarshalIndent(r, "", "  ")
	return os.WriteFile(*out, b, 0o644)
}

// prepare readies the kept keys for mode and says how many there were.
func prepare(mode string) (int, error) {
	root, err := cache.Resolve()
	if err != nil || root == "" {
		return 0, fmt.Errorf("no cache directory: %v", err)
	}
	st, err := store.Open(filepath.Join(root, "metadata.db"))
	if err != nil {
		return 0, err
	}
	defer func() { _ = st.Close() }()
	rows, err := st.AudioKeys()
	if err != nil {
		return 0, err
	}
	switch mode {
	case "cold":
		return len(rows), st.ClearAudioKeys()
	case "spoil":
		master, ok, err := secretstore.Keyring{}.GetLegacy(context.Background(), "audio-keys")
		if err != nil || !ok {
			return 0, fmt.Errorf("no master key to spoil with (%v)", err)
		}
		m, err := hex.DecodeString(string(master))
		if err != nil {
			return 0, err
		}
		k, err := audiokeys.New(st, m)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			wrong := make([]byte, audiokeys.KeyLen)
			_, _ = rand.Read(wrong)
			if err := k.Learned(hex.EncodeToString(row.File), hex.EncodeToString(wrong)); err != nil {
				return 0, err
			}
		}
		// Sealed properly, so they reach the engine: only the engine's own
		// check can catch them.
		records, n, dropped, err := k.Load()
		if err != nil || dropped != 0 || n != len(rows) || len(records) != n*audiokeys.RecordLen {
			return 0, fmt.Errorf("spoiled keys do not load back: %d of %d, %d dropped, %v", n, len(rows), dropped, err)
		}
	}
	return len(rows), nil
}

func waitReady(a *app.App) error {
	if !a.IsSignedIn() {
		return errors.New("aria.fm isn't signed in; sign in once in the app, then rerun")
	}
	deadline := time.Now().Add(90 * time.Second)
	for a.GetSessionState().State != app.SessionConnected {
		if time.Now().After(deadline) {
			return fmt.Errorf("the playback session is still %q after 90s", a.GetSessionState().State)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

// refuseOtherDevice stops the run while another device of the account is
// active, playing or paused: aria.fm is that device's remote, so the rig's
// songs would play there and land in its listening history (it happened,
// aria.fm-uvsa).
func refuseOtherDevice(a *app.App) error {
	d, err := a.Devices()
	if err != nil {
		return fmt.Errorf("devices: %w", err)
	}
	for _, dev := range d.List {
		if dev.IsActive && dev.ID != d.Here {
			return fmt.Errorf("%q is the active device; the songs would play there. Quit or stop it, then rerun", dev.Name)
		}
	}
	return nil
}

func drain(c chan string) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}

func waitPlaying(c chan string, uri string, within time.Duration) bool {
	deadline := time.After(within)
	for {
		select {
		case t := <-c:
			if t == uri {
				return true
			}
		case <-deadline:
			return false
		}
	}
}
