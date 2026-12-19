package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxBody = 1 << 20

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type providerError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func postToken(ctx context.Context, hc *http.Client, endpoint string, form url.Values, timeout time.Duration) (tokenResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("call the token endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("read the token endpoint reply: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var pe providerError
		if json.Unmarshal(data, &pe) == nil && pe.Code == "invalid_grant" {
			return tokenResponse{}, errInvalidGrant
		}
		return tokenResponse{}, fmt.Errorf("the token endpoint answered %d%s", resp.StatusCode, errorCode(data))
	}
	var tr tokenResponse
	if err := json.Unmarshal(data, &tr); err != nil {
		return tokenResponse{}, fmt.Errorf("read the token endpoint reply: %w", err)
	}
	return tr, nil
}

var errInvalidGrant = errors.New("invalid_grant")

func errorCode(data []byte) string {
	var pe providerError
	if json.Unmarshal(data, &pe) != nil || pe.Code == "" {
		return ""
	}
	return ": " + pe.Code
}
