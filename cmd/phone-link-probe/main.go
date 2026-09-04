// Command phone-link-probe exercises the phone-link flow (aria.fm-xzbk.2)
// against a real phone without Electron or the frontend.
//
// Run with: go run ./cmd/phone-link-probe
//
// It starts the LAN listener with the default Web API client, prints the
// link URL the QR would encode, and streams the flow's events. Open the URL
// on a phone on the same Wi-Fi (type it, or render it with `qrencode -t
// ansiutf8 <url>`), approve on Spotify, and the site page bounces the phone
// back to this listener; the token lands in the OS keyring exactly as it
// would from the app. Pass -logout to clear the persisted token first so
// the flow is exercised end to end. Requires https://aria.fm/auth/callback
// to be deployed and registered on auth.DefaultClientID.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"aria.fm/internal/auth"
)

func main() {
	logout := flag.Bool("logout", false, "clear the persisted Web API token before starting")
	timeout := flag.Duration("timeout", 10*time.Minute, "give up after this long")
	flag.Parse()

	m, err := auth.New(auth.Config{
		ClientID:    auth.DefaultClientID,
		RedirectURI: auth.DefaultRedirectURI,
		Scopes:      auth.DefaultScopes,
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	if *logout {
		if err := m.SignOut(); err != nil {
			log.Fatalf("SignOut: %v", err)
		}
		fmt.Println("Signed out, keyring cleared.")
	}
	if m.IsSignedIn() {
		fmt.Println("Already signed in — the phone's install will replace the token. Pass -logout to start clean.")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, cancelTimeout := context.WithTimeout(ctx, *timeout)
	defer cancelTimeout()

	pl, err := m.StartPhoneLink(ctx, auth.PhoneLinkOptions{})
	if err != nil {
		log.Fatalf("StartPhoneLink: %v", err)
	}
	defer pl.Close()

	fmt.Printf("\nScan or open on your phone (same Wi-Fi):\n\n    %s\n\n", pl.LinkURL())
	fmt.Printf("QR rotates at %s. Ctrl-C to stop.\n\n", pl.ExpiresAt().Format(time.Kitchen))

	for {
		select {
		case <-ctx.Done():
			fmt.Println("Stopped:", ctx.Err())
			return
		case ev, ok := <-pl.Events():
			if !ok {
				fmt.Println("Link closed.")
				return
			}
			switch ev.Kind {
			case auth.PhoneRotated:
				fmt.Printf("[%s] rotated — new link:\n    %s\n", stamp(), ev.LinkURL)
			case auth.PhoneScanned:
				fmt.Printf("[%s] scanned — phone is on the Spotify consent page\n", stamp())
			case auth.PhoneUnreachable:
				fmt.Printf("[%s] unreachable — the phone finished with Spotify but never reached this host; new link:\n    %s\n", stamp(), ev.LinkURL)
			case auth.PhoneFailed:
				fmt.Printf("[%s] failed: %v — new link:\n    %s\n", stamp(), ev.Err, ev.LinkURL)
			case auth.PhoneLinked:
				fmt.Printf("[%s] linked — token installed in the keyring (IsSignedIn=%v)\n", stamp(), m.IsSignedIn())
				return
			}
		}
	}
}

func stamp() string { return time.Now().Format("15:04:05") }
