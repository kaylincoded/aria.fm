package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aria.fm/internal/webapi"

	"github.com/kataras/iris/v12"
)

// buildAPIParty wires a minimal /api route behind originGuard so we can drive
// the middleware without constructing the full App and its services.
func buildAPITestApp(t *testing.T) *iris.Application {
	t.Helper()
	a := iris.New()
	api := a.Party("/api")
	api.Use(originGuard(addr))
	api.Post("/Ping", func(ctx iris.Context) {
		_ = ctx.JSON(iris.Map{"ok": true})
	})
	if err := a.Build(); err != nil {
		t.Fatalf("build iris app: %v", err)
	}
	return a
}

func TestOriginGuard(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		want   int
	}{
		{"same-origin renderer", "http://" + addr, http.StatusOK},
		{"absent origin (native client)", "", http.StatusOK},
		{"cross-origin page", "http://evil.example", http.StatusForbidden},
		{"loopback wrong port", "http://127.0.0.1:9999", http.StatusForbidden},
	}
	app := buildAPITestApp(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://"+addr+"/api/Ping", strings.NewReader("[]"))
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Errorf("origin=%q: status = %d, want %d (body %s)", c.origin, w.Code, c.want, w.Body.String())
			}
		})
	}
}

// The envelope carries a machine-readable kind for the device sentinels and
// the upstream status for Spotify errors, and nothing extra for anything
// else — the frontend keys its copy off these (aria.fm-n7mc).
func TestErrorEnvelope(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantCode   any // nil when the key must be absent
		wantStatus any
	}{
		{"device not found", webapi.ErrDeviceNotFound, webapi.CodeDeviceNotFound, nil},
		{"no active device", webapi.ErrNoActiveDevice, webapi.CodeNoActiveDevice, nil},
		{"wrapped sentinel", fmt.Errorf("app: %w", webapi.ErrDeviceNotFound), webapi.CodeDeviceNotFound, nil},
		{"content 404", &webapi.APIError{Status: 404, Message: "Not found."}, nil, 404},
		{"plain error", errors.New("boom"), nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := errorEnvelope(c.err)
			if env["error"] != c.err.Error() {
				t.Errorf("error = %v, want %q", env["error"], c.err.Error())
			}
			if got, ok := env["code"]; ok != (c.wantCode != nil) || (ok && got != c.wantCode) {
				t.Errorf("code = %v (present=%v), want %v", got, ok, c.wantCode)
			}
			if got, ok := env["status"]; ok != (c.wantStatus != nil) || (ok && got != c.wantStatus) {
				t.Errorf("status = %v (present=%v), want %v", got, ok, c.wantStatus)
			}
		})
	}
}
