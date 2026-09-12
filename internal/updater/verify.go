package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"aead.dev/minisign"
)

// Downloaded update artifacts are minisign-verified before they are swapped
// in or launched (aria.fm-rvu). The secret key lives OFFLINE with the
// maintainer — CI never holds it — so a compromised pipeline, registry, or
// release cannot mint a signature this build accepts. The signature is
// published beside each asset as <name>.minisig by scripts/sign-release.sh,
// which runs locally after CI uploads the artifacts.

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

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("updater: download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("updater: download status %d", resp.StatusCode)
	}
	return verifiedCopy(pub, sig, resp.Body, dir, pattern)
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
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: %s: %w", step, err)
	}

	if _, err := io.Copy(tmp, vr); err != nil {
		return fail("write update", err)
	}
	if !vr.Verify(pub, sig) {
		return fail("verify update", errors.New("minisign signature mismatch"))
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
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
	defer resp.Body.Close()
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
