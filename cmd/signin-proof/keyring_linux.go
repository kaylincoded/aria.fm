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
// service}). An item under our service carrying anything else was not
// written by the app.
var goKeyringAttrs = map[string]bool{"username": true, "service": true}

// inventory reads the Secret Service and returns entry NAMES and item
// COUNTS. It never opens a session and never calls GetSecret, so there is no
// code path here that could print a value even if something asked it to.
//
// IT SEARCHES BY SERVICE ALONE, and that is the whole design.
//
// The Secret Service matches a search by attribute SUBSET, so searching for
// {service: aria.fm} returns every item under the service whatever else it
// carries — including one written by a different tool with an extra
// attribute, which a {service, username} search written to mirror the app
// would also return but which a "does the app think it is signed in" check
// would not. go-keyring's Get and Delete both act on SearchItems()[0], one
// arbitrary match, so:
//
//   - "the app says it is signed out" is satisfied while an item remains,
//   - a clear through the app removes ONE item of N, and
//   - the item the app reads back afterwards may not be the one it wrote.
//
// Counting items under the service is the only reading that sees all three.
// It is also the reading that needs no assumption about what a foreign item's
// extra attributes are called, which matters because the point of the check
// is to catch something we did not put there.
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
	// Deliberately NOT printed as "not written by aria.fm". libsecret adds
	// xdg:schema on store whoever stores, so the attribute set identifies no
	// writer at all — the claim was wrong and it failed a sound sign-in
	// (aria.fm-yomx). The duplicate count above is the reading that carries
	// the warning, because that is what the app cannot see past.
	return nil
}

// runClear removes EVERY item under the service.
//
// It exists because no other clear is correct. `secret-tool clear` matches
// on its own attribute set (libsecret adds a schema attribute), so it will
// not touch go-keyring's items; the app's own SignOut is keyring.Delete,
// which is SearchItems()[0] and removes one item of however many there are.
// Either one can leave a shadow behind, and a shadow makes the whole run lie:
// the sign-in appears to start from nothing and the entry the app reads
// afterwards may be the stale one.
//
// THIS COSTS A RE-SIGN-IN. aria.fm-8bm records that losing the grant costs
// exactly that, and this does it deliberately. So it is gated twice — a flag
// and an environment variable — and neither default does anything. An agent
// that ran this to "test the flow" would have destroyed the user's session
// for nothing; the gates are aimed at that, not at typos.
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
	// Re-search and delete until nothing matches, rather than deleting the
	// list we already have: the set can change under us, and "deleted the
	// items I saw" is not "there are no items".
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
