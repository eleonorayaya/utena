package oidc

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"sync"
	"time"
)

const (
	keyMaxAge     = 15 * time.Minute
	refetchEvery  = time.Minute
	maxExponent   = 1 << 31
	keyTypeRSA    = "RSA"
	keyUseSigning = "sig"
)

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type keyEntry struct {
	kty string
	rsa *rsa.PublicKey
}

type keySet struct {
	uri     string
	hc      *http.Client
	timeout time.Duration
	now     func() time.Time
	logger  *slog.Logger

	mu          sync.Mutex
	keys        map[string]keyEntry
	fetched     time.Time
	lastAttempt time.Time
	flight      chan struct{}
}

func newKeySet(uri string, hc *http.Client, timeout time.Duration, now func() time.Time, logger *slog.Logger) *keySet {
	return &keySet{uri: uri, hc: hc, timeout: timeout, now: now, logger: logger}
}

func parseKeys(raw []jwk) (map[string]keyEntry, error) {
	keys := make(map[string]keyEntry, len(raw))
	for _, k := range raw {
		if k.Kid == "" || (k.Use != "" && k.Use != keyUseSigning) {
			continue
		}
		entry := keyEntry{kty: k.Kty}
		if k.Kty == keyTypeRSA {
			pub, err := rsaKey(k)
			if err != nil {
				continue
			}
			entry.rsa = pub
		}
		keys[k.Kid] = entry
	}
	if len(keys) == 0 {
		return nil, ErrNoKeys
	}
	return keys, nil
}

func rsaKey(k jwk) (*rsa.PublicKey, error) {
	n, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil || len(n) == 0 {
		return nil, fmt.Errorf("bad modulus")
	}
	e, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil || len(e) == 0 || len(e) > 4 {
		return nil, fmt.Errorf("bad exponent")
	}
	exp := new(big.Int).SetBytes(e)
	if !exp.IsInt64() || exp.Int64() < 3 || exp.Int64() >= maxExponent {
		return nil, fmt.Errorf("bad exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exp.Int64())}, nil
}

func (s *keySet) fetch(ctx context.Context) (map[string]keyEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := getJSON(ctx, s.hc, s.uri, &doc); err != nil {
		return nil, fmt.Errorf("fetch the key set: %w", err)
	}
	return parseKeys(doc.Keys)
}

func (s *keySet) load(ctx context.Context) error {
	keys, err := s.fetch(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.keys, s.fetched = keys, s.now()
	s.mu.Unlock()
	return nil
}

func (s *keySet) lookup(ctx context.Context, kid string) (keyEntry, bool) {
	s.mu.Lock()
	entry, found := s.keys[kid]
	stale := s.now().Sub(s.fetched) > keyMaxAge
	if found && !stale {
		s.mu.Unlock()
		return entry, found
	}
	if s.flight != nil {
		wait := s.flight
		s.mu.Unlock()
		<-wait
		s.mu.Lock()
		entry, found = s.keys[kid]
		s.mu.Unlock()
		return entry, found
	}
	if s.now().Sub(s.lastAttempt) < refetchEvery && !s.lastAttempt.IsZero() {
		s.mu.Unlock()
		return entry, found
	}
	s.lastAttempt = s.now()
	flight := make(chan struct{})
	s.flight = flight
	s.mu.Unlock()

	keys, err := s.fetch(context.WithoutCancel(ctx))
	s.mu.Lock()
	if err != nil {
		s.logger.WarnContext(ctx, "key set refetch failed, keeping the old keys", "error", err)
	} else {
		s.keys, s.fetched = keys, s.now()
	}
	entry, found = s.keys[kid]
	s.flight = nil
	s.mu.Unlock()
	close(flight)
	return entry, found
}
