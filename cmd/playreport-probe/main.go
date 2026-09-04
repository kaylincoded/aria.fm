// Command playreport-probe supports the play-reporting spike (bead
// aria.fm-dakj.1): it self-authenticates from the keyring exactly like the
// app and writes the current access token to a 0600 file so the Rust-side
// probe (librespot-ffi `report-probe`) can bring up a librespot session
// with it.
//
//	go run ./cmd/playreport-probe -token-out /path/to/token
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"aria.fm/internal/auth"
	"aria.fm/internal/webapi"
)

// driveDevice plays trackURI on another Connect device (e.g. the official
// desktop client) for secs seconds, then pauses it. Uses the Web API grant.
// Purpose: make a real client produce a real play while its traffic is
// being captured, so we can see what it reports.
func driveDevice(trackURI, deviceSubstr string, secs int) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(secs+60)*time.Second)
	defer cancel()
	m, err := auth.New(auth.Config{
		ClientID:    auth.DefaultClientID,
		RedirectURI: auth.DefaultRedirectURI,
		Scopes:      auth.DefaultScopes,
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	api := webapi.New(m)
	devices, err := api.GetDevices(ctx)
	if err != nil {
		log.Fatalf("GetDevices: %v", err)
	}
	var target string
	for _, d := range devices {
		fmt.Printf("device: id=%s %q type=%s active=%v\n", d.ID, d.Name, d.Type, d.IsActive)
		if deviceSubstr != "" {
			// Exact (case-insensitive) name OR exact id — substring match is
			// ambiguous when "aria.fm (omarchy)" and "omarchy" coexist.
			if strings.EqualFold(d.Name, deviceSubstr) || d.ID == deviceSubstr {
				target = d.ID
			}
		} else if strings.EqualFold(d.Type, "computer") && !strings.Contains(strings.ToLower(d.Name), "aria") && target == "" {
			target = d.ID
		}
	}
	if target == "" {
		log.Fatal("no target device found")
	}
	if err := api.Play(ctx, webapi.PlayOptions{URIs: []string{trackURI}, DeviceID: target}); err != nil {
		log.Fatalf("Play: %v", err)
	}
	fmt.Printf("playing %s for %ds…\n", trackURI, secs)
	time.Sleep(time.Duration(secs) * time.Second)
	// Skip forward: this is what makes a client emit its end-of-stream play
	// report (reason_end=fwdbtn) instead of holding it until app close.
	if err := api.Next(ctx, target); err != nil {
		log.Fatalf("Next: %v", err)
	}
	fmt.Println("skipped to next; letting the report flush…")
	time.Sleep(12 * time.Second)
	if err := api.Pause(ctx, target); err != nil {
		log.Printf("Pause: %v", err)
	}
	fmt.Println("paused")
}

func main() {
	out := flag.String("token-out", "", "write the librespot-grant access token to this file (mode 0600)")
	drive := flag.String("drive", "", "play this track URI on a Connect device via the Web API (ground-truth capture)")
	device := flag.String("device", "", "substring of the target device name for -drive (default: first non-aria computer)")
	secs := flag.Int("secs", 40, "seconds to play before pausing with -drive")
	flag.Parse()
	if *drive != "" {
		driveDevice(*drive, *device, *secs)
		return
	}
	if *out == "" {
		log.Fatal("usage: playreport-probe -token-out <file> | -drive spotify:track:… [-device NAME] [-secs N]")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// The librespot session grant, not the Web API one: login5 only mints
	// spclient bearers for first-party client-ids (auth.SessionClientID).
	m, err := auth.New(auth.Config{
		ClientID:    auth.SessionClientID,
		RedirectURI: auth.SessionRedirectURI,
		Scopes:      auth.SessionScopes,
		KeyringUser: auth.SessionKeyringUser,
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	if !m.IsSignedIn() {
		log.Fatal("not signed in — sign in once through the app (Settings) so the librespot grant exists")
	}
	token, err := m.GetAccessToken(ctx)
	if err != nil {
		log.Fatalf("GetAccessToken: %v", err)
	}
	if err := os.WriteFile(*out, []byte(token), 0o600); err != nil {
		log.Fatalf("write: %v", err)
	}
	fmt.Printf("token written to %s (len=%d)\n", *out, len(token))
}
