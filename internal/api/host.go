package api

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"unicode"
)

type Host struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
}

type CreateHostRequest struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
}

type HostResponse struct {
	Host Host `json:"host"`
}

type HostListResponse struct {
	Hosts []Host `json:"hosts"`
}

var hostNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func ValidateHostName(name string) error {
	if !hostNamePattern.MatchString(name) {
		return fmt.Errorf("NAME %q must match %s", name, hostNamePattern)
	}
	return nil
}

func ValidateEndpoint(endpoint string) error {
	if endpoint == "" {
		return errors.New("ENDPOINT must not be empty")
	}
	for _, r := range endpoint {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("ENDPOINT must not hold whitespace or control characters")
		}
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("ENDPOINT %q is not a valid URL", endpoint)
	}
	switch u.Scheme {
	case "ssh", "unix", "http", "https":
	default:
		return fmt.Errorf("ENDPOINT %q must be an absolute ssh, unix, http or https URL", endpoint)
	}
	if u.Host == "" && u.Path == "" {
		return fmt.Errorf("ENDPOINT %q has no host or path", endpoint)
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			return errors.New("ENDPOINT must not hold a password")
		}
	}
	return nil
}

func IsSSH(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && u.Scheme == "ssh"
}
