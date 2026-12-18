package report

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeService answers like report.aria.fm: a challenge, then a report whose
// work it checks. answer decides the report's response once the work passes.
func fakeService(t *testing.T, answer func(w http.ResponseWriter, body map[string]any)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var reports atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/challenge", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			t.Error("the app sent an Origin header")
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"challenge":"abc.def","difficulty":6,"expires":1}`))
	})
	mux.HandleFunc("POST /v1/reports", func(w http.ResponseWriter, r *http.Request) {
		reports.Add(1)
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type %q", ct)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body["challenge"].(string) + ":" + body["nonce"].(string)))
		if zeroBits(sum[:]) < 6 {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error":"challenge_invalid"}`))
			return
		}
		answer(w, body)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &reports
}

func reply(status int, body string, headers ...string) func(http.ResponseWriter, map[string]any) {
	return func(w http.ResponseWriter, _ map[string]any) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

var sys = System{Version: "v0.7.4", OS: "linux", OSVersion: "Arch Linux", Arch: "amd64"}

func TestSendFilesAReportAndReturnsItsReference(t *testing.T) {
	var got map[string]any
	srv, _ := fakeService(t, func(w http.ResponseWriter, body map[string]any) {
		got = body
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"reference":"R-7KQ2M"}`))
	})
	c := Client{Base: srv.URL}
	rec, err := c.Send(context.Background(), Report{Category: "playback", What: "Songs skip after a second.", Email: "a@b.co", System: sys})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Reference != "R-7KQ2M" || !rec.EmailSaved {
		t.Errorf("receipt %+v", rec)
	}
	// The field names are the service's schema, exactly: it refuses unknown ones.
	report := got["report"].(map[string]any)
	for _, k := range []string{"v", "category", "what", "email", "system"} {
		if _, ok := report[k]; !ok {
			t.Errorf("report has no %q: %v", k, report)
		}
	}
	for _, k := range []string{"doing", "log", "playing", "screenshot"} {
		if _, ok := report[k]; ok {
			t.Errorf("empty %q was sent; the service wants it absent", k)
		}
	}
	system := report["system"].(map[string]any)
	if system["osVersion"] != "Arch Linux" || report["v"] != float64(1) {
		t.Errorf("system %v, v %v", system, report["v"])
	}
}

func TestSendSaysWhenTheEmailWasNotKept(t *testing.T) {
	srv, _ := fakeService(t, reply(201, `{"reference":"R-7KQ2M","emailSaved":false}`))
	rec, err := Client{Base: srv.URL}.Send(context.Background(), Report{Category: "other", What: "Something broke here.", Email: "a@b.co", System: sys})
	if err != nil || rec.EmailSaved {
		t.Fatalf("receipt %+v, %v; want emailSaved false", rec, err)
	}
}

func TestSendNamesEachFailure(t *testing.T) {
	cases := []struct {
		name   string
		answer func(http.ResponseWriter, map[string]any)
		kind   FailureKind
	}{
		{"rate limited", reply(429, `{"error":"rate_limited"}`, "Retry-After", "60"), FailRateLimited},
		{"cloudflare's own block page", reply(429, `<html>blocked</html>`, "Content-Type", "text/html"), FailRateLimited},
		{"busy", reply(503, `{"error":"busy"}`, "Retry-After", "3600"), FailBusy},
		{"refused report", reply(400, `{"error":"invalid_report"}`), FailRejected},
		{"upstream", reply(502, `{"error":"upstream"}`), FailServer},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeService(t, c.answer)
			_, err := Client{Base: srv.URL}.Send(context.Background(), Report{Category: "other", What: "Something broke here.", System: sys})
			var f *Failure
			if !errors.As(err, &f) || f.Kind != c.kind {
				t.Fatalf("err %v, want kind %v", err, c.kind)
			}
			if f.Message() == "" || strings.Contains(f.Message(), "{") {
				t.Errorf("message for the listener: %q", f.Message())
			}
		})
	}
}

func TestSendSaysWhenTheServiceCannotBeReached(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := Client{Base: url, HTTP: &http.Client{Timeout: time.Second}}.Send(context.Background(), Report{Category: "other", What: "Something broke here.", System: sys})
	var f *Failure
	if !errors.As(err, &f) || f.Kind != FailNetwork {
		t.Fatalf("err %v, want a network failure", err)
	}
}

func TestSendChecksTheReportBeforeAskingTheService(t *testing.T) {
	srv, reports := fakeService(t, reply(201, `{"reference":"R-1"}`))
	for name, r := range map[string]Report{
		"description too short": {Category: "other", What: "short", System: sys},
		"unknown category":      {Category: "<x>", What: "Something broke here.", System: sys},
		"email without an at":   {Category: "other", What: "Something broke here.", Email: "nope", System: sys},
	} {
		_, err := Client{Base: srv.URL}.Send(context.Background(), r)
		var f *Failure
		if !errors.As(err, &f) || f.Kind != FailInvalid {
			t.Errorf("%s: err %v, want an invalid-report failure", name, err)
		}
	}
	if reports.Load() != 0 {
		t.Errorf("%d reports reached the service", reports.Load())
	}
}

func TestSendTrimsTheLogToTheLimitKeepingItsEnd(t *testing.T) {
	var log string
	srv, _ := fakeService(t, func(w http.ResponseWriter, body map[string]any) {
		log = body["report"].(map[string]any)["log"].(string)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"reference":"R-1"}`))
	})
	big := strings.Repeat("an old line\n", 30_000) + "the newest line\n"
	if _, err := (Client{Base: srv.URL}).Send(context.Background(), Report{Category: "other", What: "Something broke here.", Log: big, System: sys}); err != nil {
		t.Fatal(err)
	}
	if len(log) > LimitLog || !strings.HasSuffix(strings.TrimSpace(log), "the newest line") {
		t.Errorf("log %d bytes, ends %q", len(log), log[len(log)-20:])
	}
}

func TestSystemFieldsAreSafeForTheService(t *testing.T) {
	s := CleanSystem(System{Version: "v1.2.3-dev+abc (devel)", OS: "linux", OSVersion: "Arch `Linux` <rolling>\n", Arch: "amd64"})
	if strings.ContainsAny(s.Version, " ()`") || strings.ContainsAny(s.OSVersion, "`<>\n") {
		t.Errorf("unsafe system fields: %+v", s)
	}
	if s.Version == "" || s.OSVersion == "" {
		t.Errorf("cleaned to nothing: %+v", s)
	}
}

func TestSendAsksForAFreshChallengeOnceWhenItsWasSpent(t *testing.T) {
	var refusals atomic.Int32
	srv, reports := fakeService(t, func(w http.ResponseWriter, _ map[string]any) {
		if refusals.Add(1) == 1 {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error":"challenge_used"}`))
			return
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"reference":"R-2"}`))
	})
	rec, err := Client{Base: srv.URL}.Send(context.Background(), Report{Category: "other", What: "Something broke here.", System: sys})
	if err != nil || rec.Reference != "R-2" || reports.Load() != 2 {
		t.Fatalf("receipt %+v, %v after %d reports; want R-2 on the second", rec, err, reports.Load())
	}
}

func TestSendStopsAfterTheSecondRefusedChallenge(t *testing.T) {
	srv, reports := fakeService(t, reply(403, `{"error":"challenge_invalid"}`))
	_, err := Client{Base: srv.URL}.Send(context.Background(), Report{Category: "other", What: "Something broke here.", System: sys})
	var f *Failure
	if !errors.As(err, &f) || f.Kind != FailServer || reports.Load() != 2 {
		t.Fatalf("err %v after %d reports; want a server failure after two", err, reports.Load())
	}
}
