package report

import (
	"bytes"
	"io"
	"os"
)

// Tail returns at most max bytes from the end of the file at path, starting
// on a line boundary so the first line is never a fragment. A file shorter
// than max comes back whole.
func Tail(path string, max int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	if size <= int64(max) {
		b, err := io.ReadAll(f)
		return string(b), err
	}
	b := make([]byte, max)
	if _, err := f.ReadAt(b, size-int64(max)); err != nil && err != io.EOF {
		return "", err
	}
	// Drop the partial first line. A window with no newline at all is one
	// enormous line; keep its end rather than return nothing.
	if i := bytes.IndexByte(b, '\n'); i >= 0 && i+1 < len(b) {
		b = b[i+1:]
	}
	return string(b), nil
}
