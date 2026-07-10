package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
