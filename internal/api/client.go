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
	// callerToken is sent with caller as Utena-Agent-Token.
	callerToken string
	user        *string
}

// AsUser is a copy of the client that names user in the Utena-User header instead of the OS user,
// and none when user is empty. An agent's client (WithCaller) sends none whatever user says.
func (c *Client) AsUser(user string) *Client {
	cp := *c
	cp.user = &user
	return &cp
}

func (c *Client) username() string {
	if c.user != nil {
		if personPattern.MatchString(*c.user) {
			return *c.user
		}
		return ""
	}
	return OSUsername()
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

// NewClient bounds each JSON call by timeout and each artifact upload or download by transfer.
func NewClient(base string, httpClient *http.Client, timeout, transfer time.Duration) *Client {
	return NewClientRejecting(base, httpClient, timeout, transfer, ErrRejected.Error())
}

func NewClientRejecting(base string, httpClient *http.Client, timeout, transfer time.Duration, rejected string) *Client {
	return &Client{base: strings.TrimSuffix(base, "/"), http: httpClient, timeout: timeout, transfer: transfer, reject: rejected}
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	var size int64
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body, size = bytes.NewReader(data), int64(len(data))
	}
	resp, done, err := c.send(ctx, c.timeout, method, path, body, size, "application/json")
	if err != nil {
		return err
	}
	defer done()
	if out == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err == nil {
		err = json.Unmarshal(data, out)
	}
	if err != nil {
		return fmt.Errorf("read the utena server's reply: %w", err)
	}
	return nil
}

func (c *Client) send(ctx context.Context, timeout time.Duration, method, path string, body io.Reader, size int64, contentType string) (*http.Response, func(), error) {
	if err := c.Configured(); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	if body != nil {
		body = struct{ io.Reader }{body}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.ContentLength = size
		req.Header.Set("Content-Type", contentType)
	}
	if c.caller != "" {
		req.Header.Set(CallerHeader, c.caller)
		if c.callerToken != "" {
			req.Header.Set(TokenHeader, c.callerToken)
		}
	} else if name := c.username(); name != "" {
		req.Header.Set(UserHeader, name)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("call the utena server: %w", err)
	}
	done := func() {
		_ = resp.Body.Close()
		cancel()
	}
	if resp.StatusCode < 300 {
		return resp, done, nil
	}
	defer done()
	if resp.StatusCode == http.StatusUnauthorized && c.caller != "" {
		// An agent's call is refused for its own token, which the server's answer says.
		if data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse)); err == nil {
			var body apperror.Body
			if json.Unmarshal(data, &body) == nil && body.Error.Message != "" {
				return nil, nil, &Error{Status: resp.StatusCode, Category: apperror.Unauthorized, Message: body.Error.Message}
			}
		}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, nil, &Error{Status: resp.StatusCode, Category: apperror.Unauthorized, Message: c.reject}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return nil, nil, fmt.Errorf("read the utena server's reply: %w", err)
	}
	return nil, nil, decodeError(resp.StatusCode, data)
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
