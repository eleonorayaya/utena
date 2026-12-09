package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const maxBody = 1 << 20

type Metadata struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

func IsHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != ""
}

func getJSON(ctx context.Context, hc *http.Client, target string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("unreadable reply: %w", err)
	}
	return nil
}

func Discover(ctx context.Context, hc *http.Client, issuer string) (Metadata, error) {
	var m Metadata
	if err := getJSON(ctx, hc, issuer+"/.well-known/openid-configuration", &m); err != nil {
		return Metadata{}, fmt.Errorf("discover %s: %w", issuer, err)
	}
	if m.Issuer != issuer {
		return Metadata{}, fmt.Errorf("discover %s: the provider names itself %q", issuer, m.Issuer)
	}
	return m, nil
}

var ErrNoKeys = errors.New("the key set has no usable RSA key")
