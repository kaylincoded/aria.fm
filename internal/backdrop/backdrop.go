// Package backdrop stores and serves the one image a user puts behind the
// Library and Search pages (aria.fm-z9zq).
//
// Not an /api method: routes there are reflected off *app.App as
// POST /api/<Method> with JSON arguments, and multipart does not fit through
// that. This is a plain handler mounted beside imgproxy, which is also where
// the CSP already admits same-origin images.
//
// Everything arriving here is treated as hostile. The content type is decided
// by DECODING the bytes, never by the filename or the multipart header, the
// body is capped before it is read, and the image is re-encoded rather than
// stored as sent — so what lands on disk is something this process produced
// and can serve without thinking about it again.
package backdrop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"aria.fm/internal/imgproxy"

	_ "image/gif" // register the decoders; the format is decided by sniffing
	_ "image/png" // the bytes, so every one we accept must be registered here
)

// Route is where the service mounts.
const Route = "/backdrop"

const (
	// MaxUploadBytes is refused at the wire, before anything is read into
	// memory. Generous for a photograph, mean for an accident.
	MaxUploadBytes = 16 << 20 // 16 MiB

	// MaxWidth is what gets stored. A backdrop is scrimmed and sits behind
	// text; past this it costs memory and decode time for detail nobody sees.
	MaxWidth = 2560

	// Quality of the stored re-encode.
	Quality = 86

	// FormField is the multipart field the picker posts.
	FormField = "image"

	fileName = "backdrop.jpg"
)

// Service stores at most one backdrop.
type Service struct {
	dir string

	mu sync.RWMutex
}

// New returns a Service storing under dir (the settings directory).
func New(dir string) *Service { return &Service{dir: dir} }

func (s *Service) ServiceName() string { return "backdrop" }

func (s *Service) path() string { return filepath.Join(s.dir, fileName) }

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	// HEAD is a GET without the body, and http.ServeContent handles that
	// distinction itself. Leaving it in the default branch answered 405 and
	// sent no ETag, so a client checking freshness cheaply could not.
	case http.MethodGet, http.MethodHead:
		s.get(w, r)
	case http.MethodPost:
		s.post(w, r)
	case http.MethodDelete:
		s.del(w)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST, DELETE")
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	f, err := os.Open(s.path())
	if err != nil {
		// No backdrop is a normal state, not an error worth logging.
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read the stored backdrop")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// Strong validator off size+mtime: replacing the image has to defeat the
	// cache, and the file name never changes.
	w.Header().Set("ETag", etag(st))
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	http.ServeContent(w, r, fileName, st.ModTime(), f)
}

func (s *Service) post(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)

	file, _, err := r.FormFile(FormField)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge,
				fmt.Sprintf("that image is over the %d MB limit", MaxUploadBytes>>20))
			return
		}
		fail(w, http.StatusBadRequest, "no image was attached")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(file)
	if err != nil {
		fail(w, http.StatusBadRequest, "the upload ended early")
		return
	}

	// Decode to decide what this actually is. A .jpg that is really a zip
	// fails here, which is the point of not trusting the name.
	src, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		fail(w, http.StatusUnsupportedMediaType,
			"that file is not a JPEG, PNG or GIF this build can read")
		return
	}

	fitted := imgproxy.Downsample(src, MaxWidth)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, fitted, &jpeg.Options{Quality: Quality}); err != nil {
		fail(w, http.StatusInternalServerError, "could not re-encode that image")
		return
	}

	s.mu.Lock()
	err = s.writeAtomic(out.Bytes())
	s.mu.Unlock()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not save the backdrop")
		return
	}

	b := src.Bounds()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"format": format,
		"width":  fitted.Bounds().Dx(),
		"height": fitted.Bounds().Dy(),
		// The new validator, so a client showing the old image can bust its
		// own cache deterministically instead of guessing at a timestamp.
		// This is the whole of what a settings field would have recorded, and
		// unlike a stored flag it cannot disagree with what is on disk.
		"version": s.Version(),
		// What was sent, so the picker can say "scaled from 6000×4000".
		"sourceWidth":  b.Dx(),
		"sourceHeight": b.Dy(),
		"bytes":        out.Len(),
	})
}

func (s *Service) del(w http.ResponseWriter) {
	s.mu.Lock()
	err := os.Remove(s.path())
	s.mu.Unlock()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fail(w, http.StatusInternalServerError, "could not remove the backdrop")
		return
	}
	// Removing what is not there is the state the caller asked for.
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// writeAtomic replaces the stored image in one step, so a reader never sees a
// half-written file and a failed write leaves the previous backdrop intact.
func (s *Service) writeAtomic(data []byte) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("backdrop: create %q: %w", s.dir, err)
	}
	tmp, err := os.CreateTemp(s.dir, fileName+".*")
	if err != nil {
		return fmt.Errorf("backdrop: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("backdrop: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("backdrop: close: %w", err)
	}
	if err := os.Rename(tmpName, s.path()); err != nil {
		return fmt.Errorf("backdrop: rename: %w", err)
	}
	return nil
}

// Exists reports whether a backdrop is stored. For the settings surface.
func (s *Service) Exists() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := os.Stat(s.path())
	return err == nil
}

// Version changes whenever the stored image does, so a caller can bust a
// cached URL. Empty when there is no backdrop.
func (s *Service) Version() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, err := os.Stat(s.path())
	if err != nil {
		return ""
	}
	return etag(st)
}

func etag(st os.FileInfo) string {
	return `"` + strconv.FormatInt(st.ModTime().UnixNano(), 36) +
		"-" + strconv.FormatInt(st.Size(), 36) + `"`
}

// fail answers with a reason the picker can show. A rejected upload that says
// only "error" is the silent failure this project has a rule about.
func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
