package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/kataras/iris/v12"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

func serve(t *testing.T, fn any) string {
	t.Helper()
	app := iris.New()
	app.Post("/api/X", makeHandler(reflect.ValueOf(fn)))
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/X", strings.NewReader("[]")))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	return strings.TrimSpace(w.Body.String())
}

// Providers SDK results go out as protojson, which the frontend's generated
// types parse: camelCase names, enums by name, oneofs by case
// (aria.fm-lf48.3.2). Anything else stays plain JSON.
func TestSDKResultsAreProtoJSON(t *testing.T) {
	got := serve(t, func() (*sdk.SearchResponse, error) {
		return &sdk.SearchResponse{Items: []*sdk.MediaItem{{Item: &sdk.MediaItem_Track{Track: &sdk.Track{
			Title: "T", DurationMs: 1000,
			Refs: []*sdk.EntityRef{{Provider: "p", Kind: sdk.EntityKind_ENTITY_KIND_TRACK, Id: "x"}},
		}}}}}, nil
	})
	for _, want := range []string{`"items"`, `"track"`, `"durationMs":1000`, `"ENTITY_KIND_TRACK"`} {
		if !strings.Contains(strings.ReplaceAll(got, " ", ""), want) {
			t.Errorf("response lacks %s: %s", want, got)
		}
	}
	if strings.Contains(got, "duration_ms") || strings.Contains(got, `"Item"`) {
		t.Errorf("encoded with encoding/json, not protojson: %s", got)
	}

	if got := serve(t, func() (*sdk.SearchResponse, error) { return nil, nil }); got != "null" {
		t.Errorf("a nil message = %s, want null", got)
	}

	type plain struct {
		DurationMs int `json:"duration_ms"`
	}
	if got := serve(t, func() (plain, error) { return plain{1}, nil }); !strings.Contains(got, `"duration_ms":1`) {
		t.Errorf("a plain result changed encoding: %s", got)
	}
}
