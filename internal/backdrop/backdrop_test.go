package backdrop

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// aria.fm-z9zq. Everything here arrives from outside, so the tests are mostly
// about what the handler REFUSES and whether it says why.
//
// The failure this guards against is the one the project already has a rule
// for: a picker that silently does nothing when handed a 20 MB TIFF. Every
// rejection below has to carry a reason a person can act on.

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 0x40, 0xff})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return b.Bytes()
}

func upload(t *testing.T, field string, name string, data []byte) (*http.Request, error) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, name)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	r := httptest.NewRequest(http.MethodPost, Route, &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r, nil
}

func post(t *testing.T, s *Service, data []byte, name string) *httptest.ResponseRecorder {
	t.Helper()
	r, err := upload(t, FormField, name, data)
	if err != nil {
		t.Fatalf("build upload: %v", err)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func decodeBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("response was not JSON (%d): %s", w.Code, w.Body.String())
	}
	return m
}

func TestStoresAndServesAnImage(t *testing.T) {
	s := New(t.TempDir())

	if s.Exists() {
		t.Fatal("a fresh service reports a stored backdrop")
	}
	if got := s.Version(); got != "" {
		t.Errorf("Version with nothing stored = %q, want empty", got)
	}

	w := post(t, s, pngBytes(t, 400, 300), "wall.png")
	if w.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	body := decodeBody(t, w)
	if body["ok"] != true {
		t.Errorf("ok = %v", body["ok"])
	}
	// The PNG went in and a JPEG came out: what is stored is something this
	// process produced, not the bytes it was handed.
	if body["format"] != "png" {
		t.Errorf("reported source format = %v, want png", body["format"])
	}
	if !s.Exists() {
		t.Error("Exists is false after a successful upload")
	}

	stored, err := os.ReadFile(filepath.Join(s.dir, fileName))
	if err != nil {
		t.Fatalf("read stored: %v", err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(stored)); err != nil {
		t.Errorf("stored file is not a decodable JPEG: %v", err)
	}

	get := httptest.NewRecorder()
	s.ServeHTTP(get, httptest.NewRequest(http.MethodGet, Route, nil))
	if get.Code != http.StatusOK {
		t.Fatalf("GET: %d", get.Code)
	}
	if ct := get.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q", ct)
	}
	if get.Header().Get("ETag") == "" {
		t.Error("no ETag, so a replaced backdrop would serve from cache")
	}
}

func TestMissingBackdropIsNotAnError(t *testing.T) {
	// Having no backdrop is the default state, not a failure.
	s := New(t.TempDir())
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, Route, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("GET with nothing stored = %d, want 404", w.Code)
	}
}

func TestRefusesWhatItCannotDecode(t *testing.T) {
	// A .jpg that is really a zip. The name is not evidence; the bytes are.
	s := New(t.TempDir())
	w := post(t, s, []byte("PK\x03\x04 this is not an image at all"), "photo.jpg")
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("code = %d, want 415", w.Code)
	}
	msg, _ := decodeBody(t, w)["error"].(string)
	if !strings.Contains(msg, "JPEG") {
		t.Errorf("error %q does not say what is accepted", msg)
	}
	if s.Exists() {
		t.Error("a rejected upload was stored anyway")
	}
}

func TestRefusesAnEmptyPost(t *testing.T) {
	s := New(t.TempDir())
	r := httptest.NewRequest(http.MethodPost, Route, strings.NewReader(""))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", w.Code)
	}
	if msg, _ := decodeBody(t, w)["error"].(string); msg == "" {
		t.Error("rejection carried no reason")
	}
}

func TestRefusesTheWrongFieldName(t *testing.T) {
	s := New(t.TempDir())
	r, err := upload(t, "file", "wall.png", pngBytes(t, 10, 10))
	if err != nil {
		t.Fatalf("build upload: %v", err)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("code = %d, want 400", w.Code)
	}
}

func TestFitsToMaxWidth(t *testing.T) {
	s := New(t.TempDir())
	w := post(t, s, pngBytes(t, MaxWidth+800, 600), "huge.png")
	if w.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	body := decodeBody(t, w)
	if got := int(body["width"].(float64)); got != MaxWidth {
		t.Errorf("stored width = %d, want %d", got, MaxWidth)
	}
	// The caller is told what it sent, so the picker can say "scaled from".
	if got := int(body["sourceWidth"].(float64)); got != MaxWidth+800 {
		t.Errorf("reported source width = %d", got)
	}
}

func TestLeavesASmallImageAlone(t *testing.T) {
	s := New(t.TempDir())
	w := post(t, s, pngBytes(t, 320, 200), "small.png")
	body := decodeBody(t, w)
	if got := int(body["width"].(float64)); got != 320 {
		t.Errorf("width = %d, want 320 — a small image must not be upsampled", got)
	}
}

func TestUploadReportsTheNewVersion(t *testing.T) {
	// A client showing the old image needs something to bust its cache with.
	// Returning it here is what a stored "a backdrop is set" flag would have
	// been for, without the flag's ability to disagree with the disk.
	s := New(t.TempDir())
	body := decodeBody(t, post(t, s, pngBytes(t, 300, 200), "wall.png"))
	got, _ := body["version"].(string)
	if got == "" {
		t.Fatal("upload reported no version")
	}
	if got != s.Version() {
		t.Errorf("reported version %q, service says %q", got, s.Version())
	}
}

func TestReplacingChangesTheVersion(t *testing.T) {
	// A replaced image that serves from cache looks like an upload that did
	// not work.
	s := New(t.TempDir())
	post(t, s, pngBytes(t, 400, 300), "one.png")
	first := s.Version()
	if first == "" {
		t.Fatal("no version after the first upload")
	}
	post(t, s, pngBytes(t, 640, 480), "two.png")
	if second := s.Version(); second == first {
		t.Errorf("version unchanged across a replace: %q", second)
	}
}

func TestFailedWriteLeavesThePreviousBackdrop(t *testing.T) {
	// The write is atomic, so a failure must not destroy what was there.
	s := New(t.TempDir())
	post(t, s, pngBytes(t, 400, 300), "good.png")
	before, err := os.ReadFile(filepath.Join(s.dir, fileName))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	post(t, s, []byte("not an image"), "bad.jpg")
	after, err := os.ReadFile(filepath.Join(s.dir, fileName))
	if err != nil {
		t.Fatalf("the previous backdrop is gone: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("a rejected upload changed the stored backdrop")
	}
}

func TestDeleteRemovesAndIsIdempotent(t *testing.T) {
	s := New(t.TempDir())
	post(t, s, pngBytes(t, 200, 200), "wall.png")

	del := func() int {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, Route, nil))
		return w.Code
	}
	if code := del(); code != http.StatusOK {
		t.Fatalf("DELETE = %d", code)
	}
	if s.Exists() {
		t.Error("still reports a backdrop after DELETE")
	}
	// Removing what is not there is the state the caller asked for.
	if code := del(); code != http.StatusOK {
		t.Errorf("second DELETE = %d, want 200", code)
	}
}

func TestHeadAnswersLikeGetWithoutABody(t *testing.T) {
	// A client checking freshness cheaply needs the ETag, and HEAD in the
	// default branch answered 405 and sent none.
	s := New(t.TempDir())
	post(t, s, pngBytes(t, 200, 200), "wall.png")

	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodHead, Route, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("HEAD = %d, want 200", w.Code)
	}
	if w.Header().Get("ETag") == "" {
		t.Error("HEAD carried no ETag")
	}
}

func TestServesNotModifiedForAMatchingETag(t *testing.T) {
	s := New(t.TempDir())
	post(t, s, pngBytes(t, 200, 200), "wall.png")

	first := httptest.NewRecorder()
	s.ServeHTTP(first, httptest.NewRequest(http.MethodGet, Route, nil))
	tag := first.Header().Get("ETag")

	r := httptest.NewRequest(http.MethodGet, Route, nil)
	r.Header.Set("If-None-Match", tag)
	again := httptest.NewRecorder()
	s.ServeHTTP(again, r)
	if again.Code != http.StatusNotModified {
		t.Errorf("If-None-Match with the current tag = %d, want 304", again.Code)
	}
}

func TestRefusesOtherMethods(t *testing.T) {
	s := New(t.TempDir())
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodPut, Route, nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("PUT = %d, want 405", w.Code)
	}
	if allow := w.Header().Get("Allow"); allow == "" {
		t.Error("405 without an Allow header")
	}
}
