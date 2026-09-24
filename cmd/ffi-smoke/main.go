// Command ffi-smoke verifies the librespot-ffi cdylib loading path
// end-to-end without touching the network: locate → dlopen → resolve
// every lrs_* symbol → lrs_version == the librespot-ffi.version pin.
// It is the P0-3 gate of the macOS test plan (aria.fm-tkl) and runs on
// any platform internal/librespot supports.
//
// Usage:
//
//	go run ./cmd/ffi-smoke                  # from the repo root (finds the pin file)
//	go run ./cmd/ffi-smoke -pin /path/to/librespot-ffi.version
//	go run ./cmd/ffi-smoke -skip-pin       # loading only, no version compare
//
// The cdylib is resolved exactly as production does: ARIA_LIBRESPOT_FFI
// override first, else the platform loader (embedded extract on linux).
// Exit status is non-zero with a step-named message at whichever stage
// fails, so the VM harness can report locate/dlopen/symbols/version
// distinctly.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strings"

	"aria.fm/internal/librespot"
)

func main() {
	pinFile := flag.String("pin", "librespot-ffi.version", "path to the version pin file to compare lrs_version against")
	skipPin := flag.Bool("skip-pin", false, "skip the lrs_version == pin comparison (loading checks still run)")
	play := flag.Bool("play", false, "credentialed playback probe (P1-1) — not implemented yet (aria.fm-ev7)")
	flag.Parse()

	// Step 1: locate. Open() below re-runs Locate internally (cheap —
	// the linux extract is content-hashed and reused), but calling it
	// standalone first lets a locate failure be reported as its own step
	// and prints the resolved path for diagnostics.
	path, err := librespot.Locate()
	if err != nil {
		log.Fatalf("locate: %v", err)
	}
	fmt.Printf("locate: %s\n", path)

	// Steps 2+3: dlopen + resolve the full lrs_* ABI. Open binds every
	// symbol the production wrapper uses (bindings.go is the single
	// source of truth — no duplicated symbol list here, aria.fm-tkl).
	s, err := open()
	if err != nil {
		log.Fatalf("dlopen/symbols: %v", err)
	}
	fmt.Printf("dlopen/symbols: all lrs_* symbols resolved (%s)\n", s.Path())

	// Step 4: lrs_version, compared against the repo pin so a stale or
	// hand-built cdylib can't silently pass the smoke.
	got := s.Version()
	fmt.Printf("lrs_version: %s\n", got)
	if *skipPin {
		fmt.Println("pin compare skipped (-skip-pin).")
	} else {
		want, err := readPin(*pinFile)
		if err != nil {
			log.Fatalf("pin: %v (run from the repo root, pass -pin, or -skip-pin)", err)
		}
		if normalizeVersion(got) != normalizeVersion(want) {
			log.Fatalf("version mismatch: lrs_version=%q, pin %s=%q", got, *pinFile, want)
		}
		fmt.Printf("version matches pin (%s).\n", want)
	}

	// Step 5: argument marshalling. Resolving lrs_start_with_token proves the
	// symbol exists, NOT that its arguments arrive intact — and 0.1.7 added
	// the first non-integer arguments in this surface (two f64). A wrong
	// calling convention would show up as a wrong value, not as a missing
	// symbol, so nothing above would see it.
	//
	// This is checkable offline because librespot-ffi validates arguments
	// BEFORE the init gate: with lrs_init deliberately not called, a bad
	// argument answers INVALID_ARG and a good one answers NOT_INITIALIZED.
	// Two different codes from the same un-initialised state is what makes it
	// a real check rather than a smoke that always sees the same answer.
	//
	// NaN is the probe because it is a specific bit pattern that the Rust side
	// tests for (`pregain_db.is_finite()`). If the f64 did not cross properly
	// the value would land as something finite — almost certainly 0.0 — sail
	// past validation, and report NOT_INITIALIZED instead.
	if err := s.StartWithToken("aria-ffi-smoke", "not-a-token", "", 0, librespot.Normalisation{
		Mode:      librespot.NormalisationAuto,
		PregainDB: math.NaN(),
	}); !errors.Is(err, librespot.ErrInvalidArgument) {
		log.Fatalf("argument marshalling: NaN pregain returned %v, want %v — "+
			"the f64 arguments are not reaching the cdylib intact",
			err, librespot.ErrInvalidArgument)
	}
	if err := s.StartWithToken("aria-ffi-smoke", "not-a-token", "", 0, librespot.Normalisation{
		Mode: librespot.NormalisationAuto,
	}); !errors.Is(err, librespot.ErrNotInitialized) {
		log.Fatalf("argument marshalling: a valid call returned %v, want %v — "+
			"if this is INVALID_ARG the check above proves nothing, since every "+
			"call would answer that way", err, librespot.ErrNotInitialized)
	}
	fmt.Println("argument marshalling: f64 normalisation arguments cross intact.")

	// Step 6: the stored-credential and discovery symbols (aria.fm-xzbk.3).
	//
	// These three are bound LENIENTLY — a missing symbol leaves a nil fn
	// pointer and the wrappers report "unsupported" — so that a newer Aria
	// still loads against an older cdylib. That leniency is exactly why they
	// need a smoke step: on the PINNED cdylib their absence would be a silent
	// downgrade to the second consent screen on every launch, and nothing
	// above would notice, because dlopen never failed.
	//
	// Offline, same trick as step 5: librespot-ffi parses the credential JSON
	// before the init gate, so with lrs_init deliberately not called, junk
	// answers INVALID_ARG and a well-formed blob answers NOT_INITIALIZED. Two
	// different codes from one un-initialised state is what makes it a check.
	// (The blob below is syntactically valid and authenticates nobody.)
	if err := s.StartWithCredentials("aria-ffi-smoke", "not-json", "", 0, librespot.Normalisation{}); !errors.Is(err, librespot.ErrInvalidArgument) {
		log.Fatalf("stored credentials: junk JSON returned %v, want %v — "+
			"%s", err, librespot.ErrInvalidArgument, credentialsHint(err))
	}
	if err := s.StartWithCredentials("aria-ffi-smoke",
		`{"username":"aria-ffi-smoke","auth_type":1,"auth_data":"QWdEZHEwVFZh"}`,
		"", 0, librespot.Normalisation{}); !errors.Is(err, librespot.ErrNotInitialized) {
		log.Fatalf("stored credentials: a well-formed blob returned %v, want %v — "+
			"if this is INVALID_ARG the check above proves nothing, since every "+
			"call would answer that way", err, librespot.ErrNotInitialized)
	}
	fmt.Println("stored credentials: lrs_start_with_credentials present and validating.")

	// Discovery, same gate in the other order: lrs_discovery_start checks the
	// runtime FIRST, so an un-initialised call resolves the symbol and
	// returns NOT_INITIALIZED without advertising anything on the LAN — which
	// is the point. A smoke tool must not announce a Spotify device on the
	// user's network as a side effect of checking that a symbol exists.
	if err := s.DiscoveryStart("aria-ffi-smoke"); !errors.Is(err, librespot.ErrNotInitialized) {
		log.Fatalf("discovery: lrs_discovery_start returned %v, want %v — %s",
			err, librespot.ErrNotInitialized, credentialsHint(err))
	}
	if err := s.DiscoveryStop(); err != nil {
		log.Fatalf("discovery: lrs_discovery_stop returned %v, want nil (stopping what was never started is not an error)", err)
	}
	fmt.Println("discovery: lrs_discovery_start/stop present.")

	// Live normalisation (aria.fm-oy56). optionalBind means an absent symbol
	// is not a load failure — SetNormalisation just reports it unsupported and
	// the app falls back to restarting the session. That fallback is correct
	// and silent, so nothing else here would notice a cdylib that shipped
	// without the export while the pin claimed 0.1.8.
	//
	// With no player running the call is a no-op that still resolves the
	// symbol, which is exactly what is being checked.
	if err := s.SetNormalisation(librespot.Normalisation{
		Mode:          librespot.NormalisationAuto,
		PregainDB:     librespot.NormalisationPregainDefault,
		ThresholdDBFS: librespot.NormalisationThresholdDefault,
	}); err != nil {
		log.Fatalf("live normalisation: lrs_set_normalisation returned %v, want nil — "+
			"a cdylib without this export makes every preference change restart "+
			"the session again, which is the bug aria.fm-oy56 removed", err)
	}
	fmt.Println("live normalisation: lrs_set_normalisation present.")

	if *play {
		// The loading-side API makes session start a few lines
		// (RegisterEventHandler → Init → StartWithToken), but P1-1 also
		// needs a stored token pulled from the keyring and a playback
		// trigger to make this device active — that automation is
		// tracked as aria.fm-ev7. cmd/librespot-smoke covers the
		// interactive variant today (ARIA_ACCESS_TOKEN + play a track
		// from another client).
		log.Fatal("-play: not implemented — see aria.fm-ev7 (P1-1); use cmd/librespot-smoke for interactive playback")
	}

	fmt.Println("Done.")
	os.Exit(0)
}

// credentialsHint explains the one failure mode that is not a bug in this
// repo: a pinned cdylib that predates the symbol. Worth saying out loud,
// because the lenient binding turns it into an "unsupported" error rather
// than the missing-symbol panic every other ABI drift produces.
func credentialsHint(err error) string {
	if errors.Is(err, librespot.ErrCredentialsUnsupported) || errors.Is(err, librespot.ErrDiscoveryUnsupported) {
		return "the symbol is absent from this cdylib — the pin predates librespot-ffi 0.1.6, " +
			"and sign-in will fall back to the second browser consent on every launch"
	}
	return "the argument did not reach the cdylib as expected"
}

// open wraps librespot.Open, converting the panic purego raises on a
// missing symbol into an error so an ABI drift between the staged cdylib
// and bindings.go reports as a named smoke failure instead of a raw
// stack trace.
func open() (s *librespot.Session, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("symbol resolution failed: %v", r)
		}
	}()
	return librespot.Open()
}

// readPin returns the trimmed contents of the version pin file.
func readPin(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	pin := strings.TrimSpace(string(b))
	if pin == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return pin, nil
}

// normalizeVersion strips whitespace and a leading "v" so the tag-style
// pin ("v0.1.2") compares equal to CARGO_PKG_VERSION ("0.1.2").
func normalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}
