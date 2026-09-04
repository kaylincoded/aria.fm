package statsfm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
)

// importFileField is the multipart field name the import endpoint expects.
// stats.fm's uploader groups files as an array (FilesInterceptor), so the
// field is "files". If a future API change rejects the upload, this is the
// one knob to try flipping to "file".
const importFileField = "files"

// ImportResult is what /me/imports/SPOTIFY returns: the created import's
// hash and how many streams it accepted.
type ImportResult struct {
	Hash  string `json:"hash"`
	Count int    `json:"count"`
}

// ImportSpotify uploads a Spotify "endsong" streaming-history JSON to
// stats.fm as a SPOTIFY import. filename should end in .json. Requires a
// stats.fm Plus account; a non-Plus account gets a 4xx the caller surfaces.
func (c *Client) ImportSpotify(ctx context.Context, token, filename string, endsong []byte) (*ImportResult, error) {
	if token == "" {
		return nil, ErrNoToken
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	// Set the part's Content-Type to application/json explicitly (the default
	// multipart part is octet-stream, and the importer keys on JSON).
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition",
		fmt.Sprintf(`form-data; name=%q; filename=%q`, importFileField, filename))
	h.Set("Content-Type", "application/json")
	part, err := mw.CreatePart(h)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(endsong); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/me/imports/SPOTIFY", &body)
	if err != nil {
		return nil, err
	}
	applyAuthHeaders(req, token)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("statsfm: import returned %d: %s", resp.StatusCode, string(respBody))
	}
	var out struct {
		Item ImportResult `json:"item"`
	}
	// The import response is usually {item:{…}} but tolerate a bare object.
	if err := json.Unmarshal(respBody, &out); err == nil && (out.Item.Hash != "" || out.Item.Count != 0) {
		return &out.Item, nil
	}
	var bare ImportResult
	_ = json.Unmarshal(respBody, &bare)
	return &bare, nil
}

// Import mirrors stats.fm's UserImport — the record created by an upload.
// status is stats.fm's processing state (numeric enum) and error carries a
// parse/processing failure. count is the number of streams accepted, which
// fills in after asynchronous processing (so it can be 0 immediately after
// upload).
type Import struct {
	Hash      string `json:"hash"`
	ID        int    `json:"id"`
	Count     int    `json:"count"`
	Status    int    `json:"status"`
	Error     string `json:"error"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Imports lists the account's imports (newest activity reflected in count/
// status once processed). Used to confirm an upload actually landed streams.
func (c *Client) Imports(ctx context.Context, token string) ([]Import, error) {
	if token == "" {
		return nil, ErrNoToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/me/imports", nil)
	if err != nil {
		return nil, err
	}
	applyAuthHeaders(req, token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("statsfm: /me/imports returned %d", resp.StatusCode)
	}
	var out struct {
		Items []Import `json:"items"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}
