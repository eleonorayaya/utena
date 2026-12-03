package config

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

const (
	EnvOIDCIssuer   = "UTENA_OIDC_ISSUER"
	EnvOIDCAudience = "UTENA_OIDC_AUDIENCE"
	SessionFileName = "oidc.json"
	LoginClientID   = "utena"
	LoginPort       = 47362
)

func SessionPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), SessionFileName)
}

func ValidateIssuer(raw string) error {
	if raw == "" {
		return errors.New("is required when server.auth is oidc")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return fmt.Errorf("must be an https URL, got %q", raw)
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return fmt.Errorf("must have no query or fragment, got %q", raw)
	}
	if strings.HasSuffix(raw, "/") {
		return fmt.Errorf("must have no trailing slash, got %q", raw)
	}
	return nil
}

func ValidateAudience(raw string) error {
	if raw == "" {
		return errors.New("is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("must be an absolute http or https URL, got %q", raw)
	}
	return nil
}

func Origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	return OriginOf(u)
}

func OriginOf(u *url.URL) (string, error) {
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if (scheme != "http" && scheme != "https") || host == "" {
		return "", fmt.Errorf("%q is not an absolute http or https URL", u.String())
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if scheme == "https" {
			port = "443"
		}
	}
	return scheme + "://" + joinHostPort(host, port), nil
}

func joinHostPort(host, port string) string {
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return host + ":" + port
}
