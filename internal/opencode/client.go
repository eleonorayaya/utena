package opencode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

const host = "127.0.0.1"

type Client struct {
	http    *http.Client
	timeout time.Duration
}

func NewClient(h *http.Client, timeout time.Duration) *Client {
	return &Client{http: h, timeout: timeout}
}

func FreePort(ctx context.Context) (int, error) {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return 0, fmt.Errorf("pick a port: %w", err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func url(port int, path string) string {
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + path
}

func (c *Client) get(ctx context.Context, port int, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url(port, path), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	if out == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	return nil
}

func (c *Client) Ready(ctx context.Context, port int) error {
	return c.get(ctx, port, "/session/status", nil)
}

type Session struct {
	ID       string `json:"id"`
	ParentID string `json:"parentID"`
	Time     struct {
		Updated int64 `json:"updated"`
	} `json:"time"`
}

// RootSession is the id of the root session updated last in the instance on port, or "" when it has none.
func (c *Client) RootSession(ctx context.Context, port int) (string, error) {
	var sessions []Session
	if err := c.get(ctx, port, "/session", &sessions); err != nil {
		return "", err
	}
	var id string
	var updated int64
	for _, s := range sessions {
		if s.ParentID == "" && (id == "" || s.Time.Updated > updated) {
			id, updated = s.ID, s.Time.Updated
		}
	}
	return id, nil
}

type Ask struct {
	ID         string   `json:"id"`
	SessionID  string   `json:"sessionID"`
	Permission string   `json:"permission"`
	Patterns   []string `json:"patterns"`
	Questions  []struct {
		Header string `json:"header"`
	} `json:"questions"`
}

type Snapshot struct {
	Sessions []Session
	Status   map[string]struct {
		Type string `json:"type"`
	}
	Permissions []Ask
	Questions   []Ask
}

func (c *Client) Snapshot(ctx context.Context, port int) (Snapshot, error) {
	var s Snapshot
	for _, call := range []struct {
		path string
		out  any
	}{
		{"/session", &s.Sessions},
		{"/session/status", &s.Status},
		{"/permission", &s.Permissions},
		{"/question", &s.Questions},
	} {
		if err := c.get(ctx, port, call.path, call.out); err != nil {
			return Snapshot{}, err
		}
	}
	return s, nil
}

type Event struct {
	Type       string          `json:"type"`
	Properties json.RawMessage `json:"properties"`
}

type Stream struct {
	body   io.ReadCloser
	reader *bufio.Reader
	cancel context.CancelFunc
}

func (c *Client) Events(ctx context.Context, port int) (*Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url(port, "/event"), nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	timer := time.AfterFunc(c.timeout, cancel)
	resp, err := c.http.Do(req)
	timer.Stop()
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("GET /event: status %d", resp.StatusCode)
	}
	return &Stream{body: resp.Body, reader: bufio.NewReader(resp.Body), cancel: cancel}, nil
}

var errNoData = errors.New("no data")

func (s *Stream) Next(ctx context.Context) (Event, error) {
	stop := context.AfterFunc(ctx, s.Close)
	defer stop()
	for {
		data, err := s.block()
		if ctx.Err() != nil {
			return Event{}, ctx.Err()
		}
		if errors.Is(err, errNoData) {
			continue
		}
		if err != nil {
			return Event{}, err
		}
		var ev Event
		if err := json.Unmarshal(data, &ev); err != nil {
			return Event{}, fmt.Errorf("event: %w", err)
		}
		return ev, nil
	}
}

func (s *Stream) block() ([]byte, error) {
	var data []byte
	for {
		line, err := s.reader.ReadBytes('\n')
		if err != nil && len(line) == 0 {
			return nil, err
		}
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			if len(data) == 0 {
				if err != nil {
					return nil, err
				}
				continue
			}
			return data, nil
		}
		if rest, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if len(data) > 0 {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(rest, []byte(" "))...)
		}
		if err != nil {
			if len(data) > 0 {
				return data, nil
			}
			return nil, err
		}
	}
}

func (s *Stream) Close() {
	s.cancel()
	_ = s.body.Close()
}
