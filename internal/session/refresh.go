package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/oidc"
)

const freshMargin = 60 * time.Second

type Refresher struct {
	store    *Store
	provider *http.Client
	now      func() time.Time
	timeout  time.Duration
}

func NewRefresher(store *Store, provider *http.Client, now func() time.Time, timeout time.Duration) *Refresher {
	return &Refresher{store: store, provider: provider, now: now, timeout: timeout}
}

func (r *Refresher) fresh(s Session) bool {
	return s.AccessExpires.Sub(r.now()) > freshMargin
}

func (r *Refresher) AccessToken(ctx context.Context) (string, error) {
	s, _, err := r.store.Read()
	if err != nil {
		return "", err
	}
	if r.fresh(s) {
		return s.AccessToken, nil
	}
	unlock, err := r.store.Lock(r.timeout)
	if err != nil {
		return "", err
	}
	defer unlock()
	s, _, err = r.store.Read()
	if err != nil {
		return "", err
	}
	if r.fresh(s) {
		return s.AccessToken, nil
	}
	return r.refresh(ctx, s)
}

func (r *Refresher) refresh(ctx context.Context, s Session) (string, error) {
	if err := r.store.CheckWritable(); err != nil {
		return "", fmt.Errorf("the access token has expired and the new one could not be saved to %s: %w; run utena from outside the sandbox once to refresh it", r.store.Path(), err)
	}
	discoverCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	meta, err := oidc.Discover(discoverCtx, r.provider, s.Issuer)
	if err != nil {
		return "", err
	}
	if !oidc.IsHTTPS(meta.TokenEndpoint) {
		return "", fmt.Errorf("discover %s: token_endpoint %q is not an https URL", s.Issuer, meta.TokenEndpoint)
	}
	tr, err := postToken(ctx, r.provider, meta.TokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {s.RefreshToken},
		"client_id":     {s.ClientID},
		"resource":      {s.Audience},
	}, r.timeout)
	if errors.Is(err, errInvalidGrant) {
		return "", ErrExpired
	}
	if err != nil {
		return "", err
	}
	if tr.AccessToken == "" {
		return "", errors.New("the token endpoint returned no access token")
	}
	s.AccessToken = tr.AccessToken
	s.AccessExpires = r.now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	if tr.RefreshToken != "" {
		s.RefreshToken = tr.RefreshToken
	}
	if err := r.store.Write(s); err != nil {
		return "", fmt.Errorf("write the session file: %w", err)
	}
	return s.AccessToken, nil
}

type Transport struct {
	next      http.RoundTripper
	refresher *Refresher
	origin    string
}

func NewTransport(refresher *Refresher, origin string, next http.RoundTripper) *Transport {
	if next == nil {
		next = http.DefaultTransport
	}
	return &Transport{next: next, refresher: refresher, origin: origin}
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	origin, err := config.OriginOf(req.URL)
	if err == nil && origin == t.origin {
		token, err := t.refresher.AccessToken(req.Context())
		if err != nil {
			return nil, err
		}
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return t.next.RoundTrip(req)
}
