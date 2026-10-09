//go:build linux

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"

	"aria.fm/internal/signinproof"
	dbus "github.com/godbus/dbus/v5"
	ss "github.com/zalando/go-keyring/secret_service"
)

// goKeyringAttrs is the exact attribute set github.com/zalando/go-keyring
// writes on every item (keyring_unix.go: {"username": user, "service":
// service}). Extra attributes do not identify the writer: libsecret adds
// xdg:schema whoever stores (aria.fm-yomx).
var goKeyringAttrs = map[string]bool{"username": true, "service": true}

// inventory reads the Secret Service and returns entry NAMES and item
// COUNTS. It never opens a session and never calls GetSecret, so no code
// path here can print a value.
//
// It searches by service alone. The Secret Service matches by attribute
// subset, and go-keyring's Get and Delete act on one arbitrary match
// (SearchItems()[0]), so duplicates are invisible to the app: it can report
// signed out while an item remains, delete one item of N, or read back an
// item it did not write. Only a count under the service sees all of that.
func inventory(service string) (*signinproof.KeyringSnapshot, error) {
	svc, err := ss.NewSecretService()
	if err != nil {
		return nil, fmt.Errorf("connecting to the Secret Service: %w", err)
	}
	collection := svc.GetLoginCollection()
	// Unlock the collection, not any item. An item stays locked unless its
	// secret is asked for, and we never ask.
	if err := svc.Unlock(collection.Path()); err != nil {
		return nil, fmt.Errorf("unlocking the login collection: %w", err)
	}
	paths, err := svc.SearchItems(collection, map[string]string{"service": service})
	if err != nil {
		return nil, fmt.Errorf("searching for items under service %q: %w", service, err)
	}

	snap := &signinproof.KeyringSnapshot{Service: service, Entries: map[string]int{}}
	foreign := map[string]bool{}
	for _, p := range paths {
		attrs, err := itemAttributes(svc, p)
		if err != nil {
			return nil, fmt.Errorf("reading attributes of an item under %q: %w", service, err)
		}
		name := attrs["username"]
		if name == "" {
			name = "(no username attribute)"
		}
		snap.Entries[name]++
		snap.Total++
		for k := range attrs {
			if !goKeyringAttrs[k] {
				foreign[name] = true
			}
		}
	}
	for n := range foreign {
		snap.Foreign = append(snap.Foreign, n)
	}
	sort.Strings(snap.Foreign)
	return snap, nil
}

// itemAttributes reads org.freedesktop.Secret.Item's Attributes property.
// This is a property read, not GetSecret: it returns the item's index (the
// service and username it answers to), never its contents.
func itemAttributes(svc *ss.SecretService, path dbus.ObjectPath) (map[string]string, error) {
	obj := svc.Object("org.freedesktop.secrets", path)
	v, err := obj.GetProperty("org.freedesktop.Secret.Item.Attributes")
	if err != nil {
		return nil, err
	}
	attrs, ok := v.Value().(map[string]string)
	if !ok {
		return nil, fmt.Errorf("unexpected attribute type %T", v.Value())
	}
	return attrs, nil
}

func runNames(args []string) error {
	fs := flag.NewFlagSet("names", flag.ExitOnError)
	service := fs.String("service", signinproof.KeyringService, "keyring service to inventory")
	asJSON := fs.Bool("json", false, "emit the snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	snap, err := inventory(*service)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(snap)
	}
	if snap.Total == 0 {
		fmt.Printf("service %q: no items\n", snap.Service)
		return nil
	}
	names := make([]string, 0, len(snap.Entries))
	for n := range snap.Entries {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("service %q: %d item(s)\n", snap.Service, snap.Total)
	for _, n := range names {
		note := ""
		if snap.Entries[n] > 1 {
			note = "  <- MORE THAN ONE ITEM ANSWERS TO THIS NAME; the app reads an arbitrary one"
		}
		fmt.Printf("  entry %-24q x%d%s\n", n, snap.Entries[n], note)
	}
	// Foreign attributes are not reported as a foreign writer: libsecret adds
	// xdg:schema whoever stores (aria.fm-yomx). The duplicate count carries
	// the warning.
	return nil
}

// runClear removes EVERY item under the service.
//
// No other clear is complete: `secret-tool clear` matches on its own schema
// attribute and misses go-keyring's items, and the app's SignOut removes only
// SearchItems()[0]. A leftover item makes the run start from a stale entry.
//
// This costs a re-sign-in (aria.fm-8bm), so it is gated by both a flag and an
// environment variable, aimed at agents running it to "test the flow".
func runClear(args []string) error {
	fs := flag.NewFlagSet("clear", flag.ExitOnError)
	service := fs.String("service", "", "keyring service to clear (required; no default on purpose)")
	confirm := fs.Bool("i-will-re-sign-in", false, "acknowledge that this costs an interactive re-sign-in")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *service == "" {
		return fmt.Errorf("clear: -service is required and has no default")
	}
	if !*confirm {
		return fmt.Errorf("clear: refusing without -i-will-re-sign-in (this destroys both grants; aria.fm-8bm)")
	}
	if os.Getenv("ARIA_SIGNIN_PROOF_CLEAR") != "yes" {
		return fmt.Errorf("clear: refusing without ARIA_SIGNIN_PROOF_CLEAR=yes in the environment")
	}

	before, err := inventory(*service)
	if err != nil {
		return err
	}
	svc, err := ss.NewSecretService()
	if err != nil {
		return err
	}
	collection := svc.GetLoginCollection()
	if err := svc.Unlock(collection.Path()); err != nil {
		return err
	}
	// Re-search until nothing matches: the set can change under us.
	for range make([]struct{}, 64) {
		paths, err := svc.SearchItems(collection, map[string]string{"service": *service})
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			break
		}
		for _, p := range paths {
			if err := svc.Delete(p); err != nil {
				return fmt.Errorf("deleting an item under %q: %w", *service, err)
			}
		}
	}
	after, err := inventory(*service)
	if err != nil {
		return err
	}
	fmt.Printf("cleared service %q: %d item(s) before, %d after\n", *service, before.Total, after.Total)
	if after.Total != 0 {
		return fmt.Errorf("clear: %d item(s) still under service %q — the run must not proceed", after.Total, *service)
	}
	return nil
}
