package report

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DraftName is the draft's file name in the app's user-data directory.
const DraftName = "report-draft.json"

// Draft is what the listener typed and chose in the report form, kept on
// their own machine so a closed form or a failed send loses nothing. The
// attachments themselves are not kept: they are gathered fresh when the
// form opens, so a draft never holds a stale log.
type Draft struct {
	Category   string `json:"category,omitempty"`
	What       string `json:"what,omitempty"`
	Doing      string `json:"doing,omitempty"`
	Email      string `json:"email,omitempty"`
	Log        bool   `json:"log,omitempty"`
	Screenshot bool   `json:"screenshot,omitempty"`
	Playing    bool   `json:"playing,omitempty"`
}

// Empty is whether the draft holds nothing the listener typed.
func (d Draft) Empty() bool {
	return strings.TrimSpace(d.What) == "" && strings.TrimSpace(d.Doing) == "" && strings.TrimSpace(d.Email) == ""
}

// SaveDraft writes d to path, readable by its owner only: it can hold an
// email address. The write goes through a temporary file so a crash
// mid-write leaves the old draft, not half of the new one.
func SaveDraft(path string, d Draft) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".report-draft-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// LoadDraft reads the draft at path. A missing or unreadable draft is no
// draft: the form opens empty rather than failing.
func LoadDraft(path string) (Draft, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Draft{}, false
	}
	var d Draft
	if json.Unmarshal(b, &d) != nil {
		return Draft{}, false
	}
	return d, true
}

// ClearDraft removes the draft, once its report is filed or the listener
// discards it. No draft is not an error.
func ClearDraft(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
