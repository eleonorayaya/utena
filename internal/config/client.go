package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Server          string `json:"server,omitempty"`
	Host            string `json:"host,omitempty"`
	Timeout         string `json:"timeout,omitempty"`
	ProbeTimeout    string `json:"probe_timeout,omitempty"`
	TransferTimeout string `json:"transfer_timeout,omitempty"`
}

func (c *Client) durations() []setting {
	return []setting{
		{key: "client.timeout", env: "UTENA_TIMEOUT", value: &c.Timeout},
		{key: "client.probe_timeout", env: "UTENA_PROBE_TIMEOUT", value: &c.ProbeTimeout},
		{key: "client.transfer_timeout", env: "UTENA_TRANSFER_TIMEOUT", value: &c.TransferTimeout},
	}
}

func (c *Client) Defaults() {
	c.Timeout = "10s"
	c.ProbeTimeout = "5s"
	c.TransferTimeout = "10m"
}

func (c *Client) ApplyEnv(lookup func(string) (string, bool)) {
	for _, st := range c.durations() {
		if v, ok := lookup(st.env); ok {
			*st.value = v
		}
	}
}

func (c *Client) Validate() error {
	for _, st := range c.durations() {
		if d, err := time.ParseDuration(*st.value); err != nil || d <= 0 {
			return &SettingError{Key: st.key, Env: st.env, Problem: fmt.Sprintf("must be a positive duration such as 5s, got %q", *st.value)}
		}
	}
	return nil
}

func (c *Client) TimeoutValue() time.Duration {
	d, _ := time.ParseDuration(c.Timeout)
	return d
}

func (c *Client) TransferTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(c.TransferTimeout)
	return d
}

func (c *Client) ProbeTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(c.ProbeTimeout)
	return d
}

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
