package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
)

var (
	ErrNoToken        = errors.New("no token is set; set it with utena config set token")
	ErrInsecureServer = errors.New("client.server must be https unless it is a loopback address: the token would travel in clear")
	ErrRejected       = errors.New("the utena server rejected the token; set it with utena config set token")
)

func IsLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func CheckServerURL(server string) error {
	u, err := url.Parse(server)
	if err != nil {
		return err
	}
	if u.Scheme == "http" && !IsLoopbackHost(u.Hostname()) {
		return ErrInsecureServer
	}
	return nil
}

type tokenTransport struct {
	next   http.RoundTripper
	scheme string
	host   string
	token  string
}

func NewTokenClient(server, token string, next http.RoundTripper) (*http.Client, error) {
	u, err := url.Parse(server)
	if err != nil {
		return nil, err
	}
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{Transport: &tokenTransport{next: next, scheme: u.Scheme, host: u.Host, token: token}}, nil
}

func (t *tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == t.scheme && req.URL.Host == t.host {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+t.token)
	}
	return t.next.RoundTrip(req)
}
