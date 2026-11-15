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

	// Step 1: locate. Open() re-runs it, but calling it first reports a
	// locate failure as its own step and prints the resolved path.
	path, err := librespot.Locate()
	if err != nil {
		log.Fatalf("locate: %v", err)
	}
	fmt.Printf("locate: %s\n", path)

	// Steps 2+3: dlopen + resolve the full lrs_* ABI. bindings.go is the
	// single source of truth for the symbol list (aria.fm-tkl).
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

	// Step 5: argument marshalling. A resolved symbol doesn't prove its f64
	// arguments arrive intact. librespot-ffi validates arguments before the
	// init gate, so with lrs_init not called a bad argument answers
	// INVALID_ARG and a good one NOT_INITIALIZED. NaN is the probe because the
	// Rust side rejects it; a mangled f64 would land finite and pass.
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
	// They are bound leniently, so a missing one on the pinned cdylib would
	// silently bring back the second consent screen. Same trick as step 5:
	// junk JSON answers INVALID_ARG, a well-formed blob NOT_INITIALIZED. (The
	// blob below authenticates nobody.)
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

	// lrs_discovery_start checks the runtime first, so an un-initialized call
	// returns NOT_INITIALIZED without advertising a device on the LAN.
	if err := s.DiscoveryStart("aria-ffi-smoke"); !errors.Is(err, librespot.ErrNotInitialized) {
		log.Fatalf("discovery: lrs_discovery_start returned %v, want %v — %s",
			err, librespot.ErrNotInitialized, credentialsHint(err))
	}
	if err := s.DiscoveryStop(); err != nil {
		log.Fatalf("discovery: lrs_discovery_stop returned %v, want nil (stopping what was never started is not an error)", err)
	}
	fmt.Println("discovery: lrs_discovery_start/stop present.")

	// Live normalization (aria.fm-oy56). The symbol is optional and its
	// absence falls back silently to a session restart, so check it here.
	// With no player running the call is a no-op.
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

	// Local track-list loading (aria.fm-4n0l.2). Optional too, and its
	// absence is silent: every list play goes to the Web API, which refuses
	// it. With no session the call has to come back refused, not crash.
	if !s.LoadTracksSupported() {
		log.Fatal("track lists: no lrs_load_tracks export — every list play " +
			"goes to the Web API, which refuses it (aria.fm-4n0l)")
	}
	if err := s.LoadTracks([]string{"svc:track:smoke"}, -1, 0); err == nil {
		log.Fatal("track lists: lrs_load_tracks accepted a load with no session running")
	}
	fmt.Println("track lists: lrs_load_tracks present.")

	if *play {
		// TODO(aria.fm-ev7): needs a keyring token and a playback trigger.
		// cmd/librespot-smoke covers the interactive variant.
		log.Fatal("-play: not implemented — see aria.fm-ev7 (P1-1); use cmd/librespot-smoke for interactive playback")
	}

	fmt.Println("Done.")
	os.Exit(0)
}

// credentialsHint explains a pinned cdylib that predates the symbol, which
// the lenient binding reports as "unsupported" rather than a panic.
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
