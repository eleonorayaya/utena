package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	userinfoTTL     = 10 * time.Minute
	userinfoFailTTL = 30 * time.Second
)

var errSubjectMismatch = errors.New("the userinfo answer is for another subject")

type userinfoEntry struct {
	name    string
	expires time.Time
}

// userinfo asks the provider's userinfo endpoint for a login's username, for a token that carries
// none. Answers are kept 10 minutes, failures 30 seconds, so a down provider is not asked per call.
type userinfo struct {
	url     string
	hc      *http.Client
	timeout time.Duration
	now     func() time.Time

	mu    sync.Mutex
	cache map[string]userinfoEntry
}

func newUserinfo(url string, hc *http.Client, timeout time.Duration, now func() time.Time) *userinfo {
	return &userinfo{url: url, hc: hc, timeout: timeout, now: now, cache: map[string]userinfoEntry{}}
}

// username is the username for this subject, or "" when the provider has none or cannot be asked.
func (u *userinfo) username(ctx context.Context, subject, token string) string {
	if u == nil || u.url == "" {
		return ""
	}
	u.mu.Lock()
	e, ok := u.cache[subject]
	u.mu.Unlock()
	if ok && u.now().Before(e.expires) {
		return e.name
	}
	name, err := u.fetch(ctx, subject, token)
	ttl := userinfoTTL
	if err != nil {
		ttl = userinfoFailTTL
	}
	u.mu.Lock()
	u.cache[subject] = userinfoEntry{name: name, expires: u.now().Add(ttl)}
	u.mu.Unlock()
	return name
}

func (u *userinfo) fetch(ctx context.Context, subject, token string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := u.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", io.ErrUnexpectedEOF
	}
	var out struct {
		Sub               string `json:"sub"`
		Username          string `json:"username"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	if out.Sub != "" && out.Sub != subject {
		return "", errSubjectMismatch
	}
	if out.PreferredUsername != "" {
		return out.PreferredUsername, nil
	}
	return out.Username, nil
}
