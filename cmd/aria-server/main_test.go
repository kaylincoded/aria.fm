package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aria.fm/app"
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
		// A cancelled sign-in never reaches the envelope — app maps
		// context.Canceled to "not an error" and publishes idle — so if
		// one ever did, it would be an anonymous 500 with no code for the
		// frontend to key copy off (aria.fm-xzbk).
		{"context canceled", context.Canceled, nil, nil},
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

// The sign-in stage's RPCs (aria.fm-xzbk) are reached the same way as every
// other App method: reflectively, as POST /api/<Name>. A headless App with
// nil managers answers GetSignInState with a complete idle snapshot, and the
// seven names the frontend spells are all routed.
func TestSignInRoutes(t *testing.T) {
	a := iris.New()
	registerAPI(a, app.New(nil, nil, nil, nil, nil, "", nil))
	if err := a.Build(); err != nil {
		t.Fatalf("build iris app: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "http://"+addr+"/api/GetSignInState", strings.NewReader("[]"))
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/GetSignInState = %d (body %s)", w.Code, w.Body.String())
	}
	var snap struct {
		Epoch int64  `json:"epoch"`
		Seq   uint64 `json:"seq"`
		Phase string `json:"phase"`
		Phone struct {
			Status string `json:"status"`
		} `json:"phone"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode: %v (body %s)", err, w.Body.String())
	}
	if snap.Phase != "idle" || snap.Epoch <= 0 || snap.Phone.Status != "off" {
		t.Errorf("snapshot = %s, want idle/off with a positive epoch", w.Body.String())
	}

	for _, name := range []string{"SignIn", "CancelSignIn", "GetSignInState", "StartPhoneLink", "StopPhoneLink", "RotatePhoneLink", "OpenURL"} {
		if a.GetRouteReadOnly(http.MethodPost+"/api/"+name) == nil {
			t.Errorf("POST /api/%s not registered", name)
		}
	}
	for _, name := range []string{"Startup", "Shutdown", "SetEmitter"} {
		if a.GetRouteReadOnly(http.MethodPost+"/api/"+name) != nil {
			t.Errorf("lifecycle method %s must not be routed", name)
		}
	}
}
