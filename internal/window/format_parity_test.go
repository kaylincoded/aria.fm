package window

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"aria.fm/internal/webapi"
)

// lib/format.test.ts, case for case (aria.fm-cb0f.8).

// fmtTime: renders m:ss with a zero-padded seconds field
func TestFmtTimeRendersMSSWithZeroPaddedSeconds(t *testing.T) {
	for ms, want := range map[int]string{0: "0:00", 9_000: "0:09", 61_000: "1:01", 600_000: "10:00"} {
		if got := fmtTime(ms); got != want {
			t.Errorf("fmtTime(%d) = %q, want %q", ms, got, want)
		}
	}
}

// fmtTime: floors rather than rounds, so a track never reads as finished early
func TestFmtTimeFloorsRatherThanRounds(t *testing.T) {
	for ms, want := range map[int]string{1_999: "0:01", 59_999: "0:59"} {
		if got := fmtTime(ms); got != want {
			t.Errorf("fmtTime(%d) = %q, want %q", ms, got, want)
		}
	}
}

// fmtTime: clamps negatives to zero instead of rendering '-1:-1'
func TestFmtTimeClampsNegativesToZero(t *testing.T) {
	if got := fmtTime(-5_000); got != "0:00" {
		t.Errorf("fmtTime(-5000) = %q, want %q", got, "0:00")
	}
}

// fmtTime: does not cap at an hour — it keeps counting minutes
func TestFmtTimeDoesNotCapAtAnHour(t *testing.T) {
	if got := fmtTime(3_600_000); got != "60:00" {
		t.Errorf("fmtTime(3600000) = %q, want %q", got, "60:00")
	}
}

// The 0.8.x app's rpc() puts the backend's code and status on the error's cause;
// here the same two travel as the sentinel and the *webapi.APIError the
// error wraps.

// formatError: prefers the backend code over the HTTP status
func TestFormatErrorPrefersBackendCodeOverHTTPStatus(t *testing.T) {
	err := fmt.Errorf("%w: %w", webapi.ErrDeviceNotFound, &webapi.APIError{Status: 404, Message: "boom"})
	msg := formatError(err, "")
	if strings.Contains(msg, "404") {
		t.Errorf("formatError = %q, mentions the status", msg)
	}
	if len(msg) == 0 {
		t.Error("formatError is empty")
	}
}

// formatError: says something for a 5xx without leaking JSON
func TestFormatErrorSaysSomethingFor5xxWithoutLeakingJSON(t *testing.T) {
	msg := formatError(&webapi.APIError{Status: 503, Message: "boom"}, "")
	if regexp.MustCompile(`[{}]`).MatchString(msg) {
		t.Errorf("formatError = %q, has braces", msg)
	}
	if strings.Contains(msg, `"status"`) {
		t.Errorf("formatError = %q, leaks a JSON key", msg)
	}
}

// formatError: falls back to the raw message when there is no cause
func TestFormatErrorFallsBackToRawMessageWithoutCause(t *testing.T) {
	if got := formatError(errors.New("plain failure"), ""); !strings.Contains(got, "plain failure") {
		t.Errorf("formatError = %q, want it to contain %q", got, "plain failure")
	}
}

// formatError: never renders undefined or [object Object]
//
// The web case also feeds {}, 42 and a bare string; formatError takes an
// error here, so those cannot reach it. nil is undefined/null, and "<nil>"
// is Go's spelling of the same leak.
func TestFormatErrorNeverRendersUndefinedOrObjectObject(t *testing.T) {
	leak := regexp.MustCompile(`undefined|\[object Object\]|<nil>`)
	for _, in := range []error{nil, errors.New("a string"), errors.New("")} {
		if msg := formatError(in, ""); leak.MatchString(msg) {
			t.Errorf("formatError(%#v) = %q", in, msg)
		}
	}
}

// The two device errors name the product, aria.fm, where lib/format.ts
// says "aria" (aria.fm-i24e.22).
func TestDeviceErrorsNameTheProduct(t *testing.T) {
	for _, err := range []error{webapi.ErrDeviceNotFound, webapi.ErrNoActiveDevice} {
		msg := formatError(fmt.Errorf("play: %w", err), "Couldn't play")
		if bareAria(msg) || !strings.Contains(msg, "aria.fm") {
			t.Errorf("the toast for %q reads %q: the product is aria.fm", webapi.ErrorCode(err), msg)
		}
	}
}
