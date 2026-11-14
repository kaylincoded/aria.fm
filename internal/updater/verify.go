package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"aead.dev/minisign"
)

// Downloaded update artifacts are minisign-verified before they are swapped
// in or launched (aria.fm-rvu). The secret key lives OFFLINE, never in CI, so
// a compromised pipeline or registry cannot mint a signature this build
// accepts. scripts/sign-release.sh publishes <name>.minisig beside each asset.

// updatePublicKey is the base64 key line (second line) of the minisign
// public key file. Empty means this build carries no trust anchor, and
// DownloadAndApply fails closed rather than applying unverified bytes.
// Mint the pair with `minisign -G` (see scripts/sign-release.sh).
// A var rather than a const ONLY so a test can point verification at a
// throwaway key; nothing in the shipping binary reassigns it.
var updatePublicKey = "RWRmFOcsSlUD4/393E12aA5mwuSZetXh8l1hchZmvOYIZE9poozZbkhy"

// maxSigSize caps the signature fetch; a .minisig is a few hundred bytes,
// so anything larger is not a signature.
const maxSigSize = 8 << 10

var errNoVerifyKey = errors.New("updater: no update verification key embedded in this build; refusing to apply")

// downloadVerified streams url into a fresh temp file in dir (pattern as in
// os.CreateTemp) and returns its path — but only after the bytes verify
// against <url>.minisig with the embedded key. On any failure the temp file
// is removed and nothing usable is left on disk.
func downloadVerified(ctx context.Context, url, dir, pattern string) (string, error) {
	if updatePublicKey == "" {
		return "", errNoVerifyKey
	}
	var pub minisign.PublicKey
	if err := pub.UnmarshalText([]byte(updatePublicKey)); err != nil {
		return "", fmt.Errorf("updater: bad embedded verification key: %w", err)
	}

	// Fetch the signature first: it's tiny, and a missing one means the
	// release isn't signed yet — fail before pulling the full asset.
	sigURL := url + ".minisig"
	if err := validateAssetURL(sigURL); err != nil {
		return "", err
	}
	sig, err := fetchSmall(ctx, sigURL, maxSigSize)
	if err != nil {
		return "", fmt.Errorf("updater: fetch signature: %w", err)
	}

	body, err := openDownload(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	return verifiedCopy(pub, sig, body, dir, pattern)
}

// downloadStall is how long a download may go without a byte, from the
// request on, before it is given up. A var so tests need not wait a minute.
var downloadStall = 60 * time.Second

// downloadClient fetches the asset itself and has no Timeout: a client's
// Timeout covers reading the body, so httpClient's 60s failed every update
// that took longer than a minute to arrive, however steadily
// (aria.fm-i24e.19.51). What bounds a download instead is openDownload's
// stall watch, and the caller's context.
var downloadClient = &http.Client{}

// openDownload starts the GET of an asset and returns its body. Reading
// fails once no data has arrived for downloadStall, the wait for the
// response included; a download still arriving is never cut off.
func openDownload(ctx context.Context, url string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	d := &assetBody{cancel: cancel, after: downloadStall}
	d.watch = time.AfterFunc(d.after, func() {
		d.stalled.Store(true)
		cancel()
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		_ = d.Close()
		return nil, err
	}
	resp, err := downloadClient.Do(req)
	if err != nil {
		_ = d.Close()
		return nil, fmt.Errorf("updater: download: %w", d.explain(err))
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		_ = d.Close()
		return nil, fmt.Errorf("updater: download status %d", resp.StatusCode)
	}
	d.body = resp.Body
	return d, nil
}

// assetBody is an asset's body under the stall watch.
type assetBody struct {
	body    io.ReadCloser
	watch   *time.Timer
	after   time.Duration
	cancel  context.CancelFunc
	stalled atomic.Bool
}

func (d *assetBody) Read(p []byte) (int, error) {
	n, err := d.body.Read(p)
	if n > 0 {
		d.watch.Reset(d.after)
	}
	if err != nil && err != io.EOF {
		err = d.explain(err)
	}
	return n, err
}

// explain names the stall when that is what ended the request, which
// otherwise reads as a bare "context canceled".
func (d *assetBody) explain(err error) error {
	if d.stalled.Load() {
		return fmt.Errorf("no data for %s: %w", d.after, err)
	}
	return err
}

func (d *assetBody) Close() error {
	d.watch.Stop()
	d.cancel()
	if d.body != nil {
		return d.body.Close()
	}
	return nil
}

// verifiedCopy streams body through minisign's digesting reader into a temp
// file, then verifies the digest signature. Split from downloadVerified so
// the verify path is testable without pinned-host network I/O.
func verifiedCopy(pub minisign.PublicKey, sig []byte, body io.Reader, dir, pattern string) (string, error) {
	vr := minisign.NewReader(body)

	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", fmt.Errorf("updater: temp file: %w", err)
	}
	tmpName := tmp.Name()
	fail := func(step string, err error) (string, error) {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("updater: %s: %w", step, err)
	}

	if _, err := io.Copy(tmp, vr); err != nil {
		return fail("write update", err)
	}
	if !vr.Verify(pub, sig) {
		return fail("verify update", errors.New("minisign signature mismatch"))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("updater: close update: %w", err)
	}
	return tmpName, nil
}

// fetchSmall GETs url into memory, refusing bodies over limit bytes.
func fetchSmall(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("body exceeds %d bytes", limit)
	}
	return b, nil
}
