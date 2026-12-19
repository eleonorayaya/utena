package bd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/config"
)

const (
	apiRoot        = "/v0/beads"
	apiVersion     = "v0"
	apiSlots       = 12
	readyTimeout   = 2 * time.Second
	apiMaxBody     = 32 << 20
	routeMissing   = "no such route on this server"
	dbUnavailable  = "db_unavailable"
	alreadyClaimed = "already_claimed"
	notFound       = "not_found"
)

var requiredCapabilities = []string{
	"issues.get", "issues.list", "issues.create", "issues.update", "issues.claim", "issues.release", "issues.close",
	"ready.list", "issues.count", "dependencies.add", "dependencies.remove", "dependencies.blocking", "issues.batchApply",
}

type API struct {
	addr     string
	base     string
	dir      string
	host     string
	port     int
	timeout  time.Duration
	client   *http.Client
	slots    chan struct{}
	mu       sync.Mutex
	verified bool
}

func NewAPI(w config.Work, client *http.Client) (*API, error) {
	if err := w.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotConfigured, err)
	}
	if err := w.MissingServe(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotConfigured, err)
	}
	if w.Dir == "" {
		return nil, fmt.Errorf("%w: work.dir not set", ErrNotConfigured)
	}
	if w.Host == "" {
		w.Host = config.DefaultWorkHost
	}
	if w.Port == 0 {
		w.Port = config.DefaultWorkPort
	}
	if client == nil {
		client = &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: apiSlots}}
	}
	return &API{
		addr: w.ServeAddr, base: "http://" + w.ServeAddr + apiRoot, dir: w.Dir, host: w.Host, port: w.Port,
		timeout: w.TimeoutValue(), client: client, slots: make(chan struct{}, apiSlots),
	}, nil
}

func (a *API) Addr() string { return a.addr }

func (a *API) unavailable(format string, args ...any) error {
	return a.unavailableBecause(nil, format, args...)
}

func (a *API) unavailableBecause(cause error, format string, args ...any) error {
	message := fmt.Sprintf("the work service (bd serve at %s) %s", a.addr, fmt.Sprintf(format, args...))
	if cause == nil {
		return apperror.New(apperror.Unavailable, message)
	}
	return apperror.Wrap(apperror.Unavailable, message, cause)
}

func (a *API) Run(ctx context.Context, actor string, args []string) ([]byte, error) {
	if err := checkActor(actor); err != nil {
		return nil, err
	}
	if err := deny(args); err != nil {
		return nil, err
	}
	c, err := parseCall(args)
	if err != nil {
		return nil, err
	}
	if err := a.verify(ctx); err != nil {
		return nil, err
	}
	out, err := a.dispatch(ctx, actor, c)
	var app *apperror.Error
	if errors.As(err, &app) && app.Category == apperror.Unavailable {
		a.mu.Lock()
		a.verified = false
		a.mu.Unlock()
	}
	return out, err
}

func (a *API) Ready(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, min(a.timeout/2, readyTimeout))
	defer cancel()
	_, err := a.request(probe, http.MethodGet, "/ready", url.Values{"limit": {"1"}}, nil, "", false)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return a.unavailable("did not answer in time")
	}
	return err
}

func (a *API) verify(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.verified {
		return nil
	}
	body, err := a.request(ctx, http.MethodGet, "/context", nil, nil, "", true)
	if err != nil {
		return err
	}
	var info struct {
		Version      string   `json:"api_version"`
		Database     string   `json:"database"`
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return a.unavailable("answered with something that is not its context")
	}
	if info.Version != apiVersion {
		return a.unavailable("speaks API %q, not %q: wrong bd version?", info.Version, apiVersion)
	}
	if info.Database != Database {
		return a.unavailable("serves the database %q, not %q", info.Database, Database)
	}
	var missing []string
	for _, c := range requiredCapabilities {
		if !slices.Contains(info.Capabilities, c) {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return a.unavailable("lacks %s: wrong bd version?", strings.Join(missing, ", "))
	}
	a.verified = true
	return nil
}

type problem struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (a *API) request(ctx context.Context, method, path string, query url.Values, payload any, subject string, slot bool) ([]byte, error) {
	token, err := config.ReadWorkToken(a.dir)
	if err != nil {
		return nil, a.unavailableBecause(err, "is not ready: its token file is missing, empty or too short")
	}
	if slot {
		select {
		case a.slots <- struct{}{}:
			defer func() { <-a.slots }()
		case <-ctx.Done():
			return nil, fmt.Errorf("call bd serve: %w", ctx.Err())
		}
	}
	target := a.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("call bd serve: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("call bd serve: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, a.transport(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, apiMaxBody))
	if err != nil {
		return nil, a.transport(ctx, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return data, nil
	}
	return nil, a.failure(resp.StatusCode, data, subject)
}

func (a *API) transport(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("call bd serve: %w", ctxErr)
	}
	return a.unreachable(err)
}

func (a *API) unreachable(err error) error {
	var opErr *net.OpError
	if errors.As(err, &opErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("the work service (bd serve at %s) is not reachable: is the sidecar running?", a.addr), err)
	}
	return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("the work service (bd serve at %s) failed: %v", a.addr, err), err)
}

func (a *API) failure(status int, body []byte, subject string) error {
	var p problem
	_ = json.Unmarshal(body, &p)
	detail := p.Detail
	if detail == "" {
		detail = strings.TrimSpace(string(body))
	}
	switch {
	case status == http.StatusNotFound && strings.Contains(detail, routeMissing):
		return a.unavailable("does not know this route: wrong bd version?")
	case status == http.StatusNotFound:
		if subject != "" {
			return &ExitError{Status: 1, Stderr: "Issue " + subject + " not found", Code: notFound}
		}
		return &ExitError{Status: 1, Stderr: "not found: " + detail, Code: notFound}
	case status == http.StatusUnauthorized:
		return a.unavailable("refused the token: the token file differs from the one bd serve loaded")
	case status == http.StatusServiceUnavailable && p.Code == dbUnavailable:
		return &ServerDownError{Host: a.host, Port: a.port}
	case status == http.StatusTooManyRequests, status == http.StatusServiceUnavailable:
		return a.unavailable("is busy or not ready, try again (status %d)", status)
	case status >= 500:
		return a.unavailable("failed (status %d: %s)", status, detail)
	case status == http.StatusBadRequest && strings.Contains(detail, "names no issue"):
		return &ExitError{Status: 1, Stderr: "no issue found: " + detail, Code: p.Code}
	}
	return &ExitError{Status: 1, Stderr: detail, Code: p.Code}
}

func (a *API) get(ctx context.Context, path string, query url.Values, subject string) ([]byte, error) {
	return a.request(ctx, http.MethodGet, path, query, nil, subject, true)
}

func (a *API) send(ctx context.Context, method, path string, payload any, subject string) ([]byte, error) {
	return a.request(ctx, method, path, nil, payload, subject, true)
}

func issuePath(id string) string { return "/issues/" + url.PathEscape(id) }
