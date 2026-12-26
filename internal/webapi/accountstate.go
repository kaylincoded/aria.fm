package webapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// accountStateURL is where the web player reads the account's plan.
const accountStateURL = "https://spclient.wg.spotify.com/melody/v1/product_state?market=from_token"

// AccountState is an account's plan ("premium", "free") and country, which
// /v1/me leaves out for a client id on the Personal tier (aria.fm-gq6v).
type AccountState struct {
	Product string `json:"product"`
	Country string `json:"country"`
}

// GetAccountState asks for the account's plan and country. token has to be
// the playback session's: a registered client id's is refused here.
func GetAccountState(ctx context.Context, token string) (*AccountState, error) {
	return getAccountState(ctx, &http.Client{Timeout: 10 * time.Second}, token)
}

func getAccountState(ctx context.Context, client *http.Client, token string) (*AccountState, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, accountStateURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("webapi: account state: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("webapi: account state: status %d", resp.StatusCode)
	}
	var s AccountState
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return nil, fmt.Errorf("webapi: account state: %w", err)
	}
	return &s, nil
}
