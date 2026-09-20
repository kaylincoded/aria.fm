package librespot

import (
	"errors"
	"strings"
	"testing"
)

// The credential and discovery calls, driven against stub fn pointers rather
// than a cdylib (aria.fm-xzbk.3).
//
// Every one of these arms is a decision the app layer branches on — keep the
// credential, discard it, fall back to the consent screen — and the FFI
// return code is the only input. Getting one wrong means either a dead
// credential replayed forever or a working one thrown away; neither is
// visible in a log that says "reconnecting".
//
// These need no library: raw is a struct of fn pointers, so a Session with
// stubs in place exercises the mapping exactly as the real one does.

func stubSession(code int32) (*Session, *int) {
	calls := 0
	s := &Session{r: &raw{
		startWithCredentials: func(string, string, string, uint64, int32, float64, float64) int32 {
			calls++
			return code
		},
		discoveryStart: func(string) int32 { calls++; return code },
		discoveryStop:  func() int32 { calls++; return code },
	}}
	return s, &calls
}

func TestStartWithCredentialsMapsEveryReturnCode(t *testing.T) {
	cases := []struct {
		code int32
		want error
	}{
		{ffiOK, nil},
		{ffiErrAlreadyRunning, ErrAlreadyRunning},
		{ffiErrInvalidArg, ErrInvalidArgument},
		{ffiErrNotInitialized, ErrNotInitialized},
	}
	for _, tc := range cases {
		s, _ := stubSession(tc.code)
		err := s.StartWithCredentials("aria", `{"username":"u","auth_type":1,"auth_data":"x"}`, "", 0, Normalisation{})
		if tc.want == nil {
			if err != nil {
				t.Errorf("code %d: got %v, want nil", tc.code, err)
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("code %d: got %v, want %v", tc.code, err, tc.want)
		}
	}
}

// An unmapped code must still be an error, and the message must not carry the
// credential — this string goes to the log (aria.fm-d15g).
func TestStartWithCredentialsErrorOmitsTheCredential(t *testing.T) {
	const secret = "QWdEZHEwVFZhaGlkZTdLcGtR"
	s, _ := stubSession(ffiErrInternal)
	err := s.StartWithCredentials("aria", `{"username":"u","auth_type":1,"auth_data":"`+secret+`"}`, "", 0, Normalisation{})
	if err == nil {
		t.Fatal("an internal error mapped to nil")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error leaked the credential: %v", err)
	}
}

// A cdylib without the symbol must report itself unsupported, NOT fail in a
// way that looks like a bad credential: the app keeps the blob on
// unsupported and discards it on invalid-argument, so confusing the two
// destroys a working credential at every pin that lags.
func TestMissingSymbolsReportUnsupported(t *testing.T) {
	s := &Session{r: &raw{}} // every fn pointer nil, as optionalBind leaves them

	if err := s.StartWithCredentials("aria", "{}", "", 0, Normalisation{}); !errors.Is(err, ErrCredentialsUnsupported) {
		t.Errorf("StartWithCredentials = %v, want ErrCredentialsUnsupported", err)
	}
	if err := s.DiscoveryStart("aria"); !errors.Is(err, ErrDiscoveryUnsupported) {
		t.Errorf("DiscoveryStart = %v, want ErrDiscoveryUnsupported", err)
	}
	if err := s.DiscoveryStop(); !errors.Is(err, ErrDiscoveryUnsupported) {
		t.Errorf("DiscoveryStop = %v, want ErrDiscoveryUnsupported", err)
	}
}

// Nothing may be called on a cdylib that cannot answer.
func TestUnsupportedPathsCallNothing(t *testing.T) {
	s, calls := stubSession(ffiOK)
	s.r.startWithCredentials = nil
	if err := s.StartWithCredentials("aria", "{}", "", 0, Normalisation{}); err == nil {
		t.Fatal("want an error with the symbol absent")
	}
	if *calls != 0 {
		t.Errorf("made %d FFI call(s) with the symbol absent", *calls)
	}
}

func TestDiscoveryStartMapsReturnCodes(t *testing.T) {
	cases := []struct {
		code int32
		want error
	}{
		{ffiOK, nil},
		{ffiErrAlreadyRunning, ErrAlreadyRunning},
		{ffiErrInvalidArg, ErrInvalidArgument},
		{ffiErrNotInitialized, ErrNotInitialized},
	}
	for _, tc := range cases {
		s, _ := stubSession(tc.code)
		err := s.DiscoveryStart("aria")
		if tc.want == nil && err != nil {
			t.Errorf("code %d: got %v, want nil", tc.code, err)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("code %d: got %v, want %v", tc.code, err, tc.want)
		}
	}
}

// Stopping discovery that was never advertising is success on both sides of
// the boundary: the caller wanted to not be advertising, and it is not.
func TestDiscoveryStopToleratesNotRunning(t *testing.T) {
	for _, code := range []int32{ffiOK, ffiErrNotFound} {
		s, _ := stubSession(code)
		if err := s.DiscoveryStop(); err != nil {
			t.Errorf("code %d: got %v, want nil", code, err)
		}
	}
	s, _ := stubSession(ffiErrInternal)
	if err := s.DiscoveryStop(); err == nil {
		t.Error("an internal failure mapped to nil")
	}
}
