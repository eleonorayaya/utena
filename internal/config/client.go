package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

func NormalizeServerURL(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("URL %q is not valid: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("URL %q must be an absolute http or https URL", raw)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("URL %q has no host", raw)
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return "", fmt.Errorf("URL %q must have no query or fragment", raw)
	}
	return strings.TrimSuffix(raw, "/"), nil
}
