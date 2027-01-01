package librespot

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// The credential and discovery calls, driven against stub fn pointers rather
// than a cdylib (aria.fm-xzbk.3). The app keeps, discards, or falls back on
// the credential based solely on these return codes, and a wrong mapping is
// invisible in the log.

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

// Queue editing against stub fn pointers (aria.fm-0hrx.9): what the app
// rolls an edit back on is these mappings.

func TestQueueEditWithoutTheSymbolsSaysSo(t *testing.T) {
	s := &Session{r: &raw{}} // a cdylib older than queue editing
	if s.CanEditQueue() {
		t.Fatal("CanEditQueue with no symbols")
	}
	if _, _, err := s.QueuedTracks(); !errors.Is(err, ErrQueueEditUnsupported) {
		t.Fatalf("QueuedTracks: %v", err)
	}
	if err := s.SetQueue(nil); !errors.Is(err, ErrQueueEditUnsupported) {
		t.Fatalf("SetQueue: %v", err)
	}
}

func TestQueuedTracksReadsUidAndUriPerLine(t *testing.T) {
	text := "q1\tx:track:a\nq7\tx:episode:b\nbroken\n\tx:track:c"
	s := &Session{r: &raw{
		queuedTracks: func(buf unsafe.Pointer, capacity uint64, outLen unsafe.Pointer) int32 {
			n := copy(unsafe.Slice((*byte)(buf), capacity), text)
			*(*uint64)(outLen) = uint64(n)
			return ffiOK
		},
		setQueue: func(string) int32 { return ffiOK },
	}}
	if !s.CanEditQueue() {
		t.Fatal("CanEditQueue with both symbols")
	}
	ids, uris, err := s.QueuedTracks()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"q1", "q7"}) || !slices.Equal(uris, []string{"x:track:a", "x:episode:b"}) {
		t.Fatalf("got %v %v", ids, uris)
	}
}

func TestSetQueueSendsOneEntryALineAndMapsCodes(t *testing.T) {
	var sent string
	code := int32(ffiOK)
	s := &Session{r: &raw{setQueue: func(e string) int32 { sent = e; return code }}}
	if err := s.SetQueue([]string{"q3", "x:track:a", "q1"}); err != nil {
		t.Fatal(err)
	}
	if sent != "q3\nx:track:a\nq1" {
		t.Fatalf("sent %q", sent)
	}
	if err := s.SetQueue(nil); err != nil || sent != "" {
		t.Fatalf("clear: %v, sent %q", err, sent)
	}
	if err := s.SetQueue([]string{"q1\nq2"}); err == nil {
		t.Fatal("an entry holding a newline went through")
	}
	code = ffiErrNotInitialized
	if err := s.SetQueue([]string{"q1"}); !errors.Is(err, ErrSessionNotReady) {
		t.Fatalf("not initialized: %v", err)
	}
	code = ffiErrInvalidArg
	if err := s.SetQueue([]string{"q1"}); err == nil {
		t.Fatal("a refused edit reported success")
	}
}

// PCM marks are optional: an engine without them installs nothing and
// says so; one with them gets a callback that hands each mark, strings
// copied, to the handler (aria.fm-0hrx.12).
func TestPCMMarksAreOptionalAndReachTheHandler(t *testing.T) {
	if (&Session{r: &raw{}}).RegisterPCMMarks(func(int, string, uint32, uint32) {}) {
		t.Fatal("an engine without marks took a handler")
	}
	var registered uintptr
	s := &Session{r: &raw{registerPCMMarks: func(cb uintptr) { registered = cb }}}
	globalMu.Lock()
	prev := global
	global = s
	globalMu.Unlock()
	t.Cleanup(func() {
		globalMu.Lock()
		global = prev
		globalMu.Unlock()
	})
	var got []PCMMark
	keep := func(kind int, album string, dur, pos uint32) {
		got = append(got, PCMMark{Kind: kind, Album: album, DurationMs: dur, PositionMs: pos})
	}
	if !s.RegisterPCMMarks(keep) || registered == 0 {
		t.Fatal("marks were not registered")
	}
	uri, album := []byte("x:track:a\x00"), []byte("Dark Sun\x1fDayseeker\x00")
	markTrampoline(MarkStart, unsafe.Pointer(&uri[0]), unsafe.Pointer(&album[0]), 225000, 0)
	markTrampoline(MarkEnd, nil, nil, 0, 0)
	want := []PCMMark{{Kind: MarkStart, Album: "Dark Sun\x1fDayseeker", DurationMs: 225000}, {Kind: MarkEnd}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v", got)
	}
	if !s.RegisterPCMMarks(nil) || registered != 0 {
		t.Fatal("clearing did not reach the engine")
	}
}

// AuthedRequest against a stub fn pointer (aria.fm-q0ea): the answer's
// status and Retry-After must come through as themselves, because search
// tells a retired hash (412) and a rate limit (429) apart by them.

type stubAnswer struct {
	code   int32
	status int32
	retry  uint32
	body   string
}

func stubRequestSession(answers ...stubAnswer) (*Session, *[]string) {
	var seen []string
	calls := 0
	s := &Session{r: &raw{
		authedRequest: func(method, url, headers string, body unsafe.Pointer, bodyLen uint64, outBuf unsafe.Pointer, outCap uint64, outLen, outStatus, outRetry unsafe.Pointer) int32 {
			sent := ""
			if bodyLen > 0 {
				sent = string(unsafe.Slice((*byte)(body), bodyLen))
			}
			seen = append(seen, method+" "+url+"\n"+headers+"\n"+sent)
			a := answers[min(calls, len(answers)-1)]
			calls++
			*(*int32)(outStatus) = a.status
			*(*uint32)(outRetry) = a.retry
			if uint64(len(a.body)) > outCap {
				*(*uint64)(outLen) = uint64(len(a.body))
				return ffiErrInvalidArg
			}
			copy(unsafe.Slice((*byte)(outBuf), outCap), a.body)
			*(*uint64)(outLen) = uint64(len(a.body))
			return a.code
		},
	}}
	return s, &seen
}

func TestAuthedRequestKeepsStatusBodyAndRetryAfter(t *testing.T) {
	for _, a := range []stubAnswer{
		{ffiOK, 200, 0, `{"data":{}}`},
		{ffiOK, 412, 0, `{"errors":[{"message":"PersistedQueryNotFound"}]}`},
		{ffiOK, 429, 7, ``},
	} {
		s, seen := stubRequestSession(a)
		status, body, retry, err := s.AuthedRequest("POST", "https://partner.example/query",
			map[string]string{"content-type": "application/json", "accept": "application/json"}, []byte(`{"q":1}`))
		if err != nil {
			t.Fatalf("status %d: %v", a.status, err)
		}
		if status != int(a.status) || string(body) != a.body || retry != time.Duration(a.retry)*time.Second {
			t.Errorf("got %d %q %v, want status %d body %q retry %ds", status, body, retry, a.status, a.body, a.retry)
		}
		want := "POST https://partner.example/query\naccept: application/json\ncontent-type: application/json\n\n{\"q\":1}"
		if (*seen)[0] != want {
			t.Errorf("sent %q, want %q", (*seen)[0], want)
		}
	}
}

// An answer bigger than the first buffer is asked for again at its size.
func TestAuthedRequestGrowsTheBufferOnce(t *testing.T) {
	big := strings.Repeat("x", authedRequestBuf+10)
	s, seen := stubRequestSession(stubAnswer{ffiOK, 200, 0, big})
	_, body, _, err := s.AuthedRequest("GET", "https://partner.example/", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != len(big) || len(*seen) != 2 {
		t.Errorf("body %d bytes after %d calls, want %d after 2", len(body), len(*seen), len(big))
	}
}

func TestAuthedRequestMapsEveryFailure(t *testing.T) {
	cases := []struct {
		code int32
		want error
	}{
		{ffiErrNotInitialized, ErrSessionNotReady},
		{ffiErrInvalidArg, ErrRequestRefused},
	}
	for _, tc := range cases {
		s, _ := stubRequestSession(stubAnswer{code: tc.code})
		if _, _, _, err := s.AuthedRequest("GET", "https://partner.example/", nil, nil); !errors.Is(err, tc.want) {
			t.Errorf("code %d: got %v, want %v", tc.code, err, tc.want)
		}
	}
	s, _ := stubRequestSession(stubAnswer{code: ffiErrInternal})
	if _, _, _, err := s.AuthedRequest("GET", "https://partner.example/", nil, nil); err == nil ||
		errors.Is(err, ErrRequestRefused) || errors.Is(err, ErrSessionNotReady) {
		t.Errorf("internal: got %v, want a plain error", err)
	}
	old := &Session{r: &raw{}}
	if old.CanAuthedRequest() {
		t.Error("an engine without the call says it can")
	}
	if _, _, _, err := old.AuthedRequest("GET", "https://partner.example/", nil, nil); !errors.Is(err, ErrAuthedRequestUnsupported) {
		t.Errorf("older engine: got %v", err)
	}
}

// A header carrying a line break would forge another header; it never
// reaches the engine.
func TestAuthedRequestRefusesHeaderInjection(t *testing.T) {
	s, seen := stubRequestSession(stubAnswer{ffiOK, 200, 0, ""})
	for _, h := range []map[string]string{
		{"accept": "x\nauthorization: Bearer y"},
		{"a\nb": "x"},
		{"a:b": "x"},
	} {
		if _, _, _, err := s.AuthedRequest("GET", "https://partner.example/", h, nil); !errors.Is(err, ErrRequestRefused) {
			t.Errorf("%q: got %v", h, err)
		}
	}
	if len(*seen) != 0 {
		t.Errorf("sent %d requests", len(*seen))
	}
}
