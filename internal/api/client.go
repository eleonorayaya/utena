package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/apperror"
)

const maxResponse = 1 << 20

var ErrNoServer = errors.New("client.server is not set; run utena config set server URL")

type Error struct {
	Status   int
	Category apperror.Category
	Message  string
}

func (e *Error) Error() string { return e.Message }

type Client struct {
	base     string
	http     *http.Client
	timeout  time.Duration
	transfer time.Duration
	unset    error
	reject   string
	caller   string
}

func NewUnsetClient(err error) *Client { return &Client{unset: err} }

func (c *Client) Configured() error {
	if c.unset != nil {
		return c.unset
	}
	if c.base == "" {
		return ErrNoServer
	}
	return nil
}

func NewClient(base string, httpClient *http.Client, timeout time.Duration) *Client {
	return NewClientRejecting(base, httpClient, timeout, ErrRejected.Error())
}

func NewClientRejecting(base string, httpClient *http.Client, timeout time.Duration, rejected string) *Client {
	return &Client{base: strings.TrimSuffix(base, "/"), http: httpClient, timeout: timeout, reject: rejected}
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	if err := c.Configured(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.caller != "" {
		req.Header.Set(CallerHeader, c.caller)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call the utena server: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("read the utena server's reply: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return &Error{Status: resp.StatusCode, Category: apperror.Unauthorized, Message: c.reject}
	}
	if resp.StatusCode >= 300 {
		return decodeError(resp.StatusCode, data)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("read the utena server's reply: %w", err)
	}
	return nil
}

func decodeError(status int, data []byte) error {
	var body apperror.Body
	if err := json.Unmarshal(data, &body); err != nil || body.Error.Category == "" {
		return &Error{Status: status, Category: apperror.Internal, Message: fmt.Sprintf("the utena server answered %d", status)}
	}
	return &Error{Status: status, Category: body.Error.Category, Message: body.Error.Message}
}

func hostPath(name string) (string, error) {
	if err := ValidateHostName(name); err != nil {
		return "", &Error{Category: apperror.Invalid, Message: err.Error()}
	}
	return "/hosts/" + url.PathEscape(name), nil
}
