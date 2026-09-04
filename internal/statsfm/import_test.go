package statsfm

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImportSpotifyMultipart(t *testing.T) {
	var gotField, gotFilename, gotAuth, gotBody, gotPartType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if !strings.HasPrefix(mediaType, "multipart/") {
			t.Errorf("content-type = %q, want multipart", mediaType)
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		part, err := mr.NextPart()
		if err != nil {
			t.Fatalf("NextPart: %v", err)
		}
		gotField = part.FormName()
		gotFilename = part.FileName()
		gotPartType = part.Header.Get("Content-Type")
		b, _ := io.ReadAll(part)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"item":{"hash":"abc","count":2}}`))
	}))
	defer srv.Close()

	c := &Client{http: srv.Client(), base: srv.URL}
	res, err := c.ImportSpotify(context.Background(), "tok", "aria.fm-endsong.json", []byte(`[{"ms_played":40000}]`))
	if err != nil {
		t.Fatalf("ImportSpotify: %v", err)
	}
	if res.Hash != "abc" || res.Count != 2 {
		t.Errorf("result = %+v, want hash=abc count=2", res)
	}
	if gotField != importFileField {
		t.Errorf("field = %q, want %q", gotField, importFileField)
	}
	if gotFilename != "aria.fm-endsong.json" {
		t.Errorf("filename = %q", gotFilename)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("auth = %q, want 'Bearer tok'", gotAuth)
	}
	if !strings.Contains(gotPartType, "application/json") {
		t.Errorf("part content-type = %q, want application/json", gotPartType)
	}
	if !json.Valid([]byte(gotBody)) {
		t.Errorf("uploaded body is not valid JSON: %q", gotBody)
	}
}
