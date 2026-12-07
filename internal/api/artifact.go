package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/apperror"
)

const DefaultTransferTimeout = 10 * time.Minute

var ArtifactNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func ValidateArtifactName(name string) error {
	if !ArtifactNamePattern.MatchString(name) {
		return fmt.Errorf("NAME %q must match %s", name, ArtifactNamePattern)
	}
	return nil
}

func ParseArtifactRef(ref string) (string, int, error) {
	name, v, hasVersion := strings.Cut(ref, "@")
	if err := ValidateArtifactName(name); err != nil {
		return "", 0, err
	}
	if !hasVersion {
		return name, 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || strconv.Itoa(n) != v {
		return "", 0, fmt.Errorf("the version in %q must be a positive integer", ref)
	}
	return name, n, nil
}

type Artifact struct {
	Item        string    `json:"item"`
	Name        string    `json:"name"`
	Version     int       `json:"version"`
	Versions    *int      `json:"versions,omitempty"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	SHA256      string    `json:"sha256"`
	By          string    `json:"by"`
	CreatedAt   time.Time `json:"created_at"`
}

type ArtifactListResponse struct {
	Artifacts []Artifact `json:"artifacts"`
}

type ArtifactResponse struct {
	Artifact Artifact   `json:"artifact"`
	Versions []Artifact `json:"versions,omitempty"`
}

func (c *Client) WithTransferTimeout(d time.Duration) *Client {
	cp := *c
	cp.transfer = d
	return &cp
}

func artifactPath(id, name string) string {
	return workItemPath(id) + "/artifacts/" + url.PathEscape(name)
}

func versionQuery(version int) string {
	if version == 0 {
		return ""
	}
	return "?version=" + strconv.Itoa(version)
}

func (c *Client) ListArtifacts(ctx context.Context, id string) ([]Artifact, error) {
	var out ArtifactListResponse
	err := c.do(ctx, http.MethodGet, workItemPath(id)+"/artifacts", nil, &out)
	return out.Artifacts, err
}

func (c *Client) ShowArtifact(ctx context.Context, id, name string) (ArtifactResponse, error) {
	var out ArtifactResponse
	err := c.do(ctx, http.MethodGet, artifactPath(id, name), nil, &out)
	return out, err
}

func (c *Client) RemoveArtifact(ctx context.Context, id, name string, version int) error {
	return c.do(ctx, http.MethodDelete, artifactPath(id, name)+versionQuery(version), nil, nil)
}

func (c *Client) AddArtifact(ctx context.Context, id, name, contentType string, size int64, body io.Reader) (Artifact, error) {
	resp, done, err := c.transferCall(ctx, http.MethodPost, artifactPath(id, name), body, size, contentType)
	if err != nil {
		return Artifact{}, err
	}
	defer done()
	var out ArtifactResponse
	if err := readJSON(resp.Body, &out); err != nil {
		return Artifact{}, err
	}
	return out.Artifact, nil
}

type ArtifactContent struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
	SHA256      string
}

func (c *Client) ReadArtifact(ctx context.Context, id, name string, version int) (ArtifactContent, error) {
	resp, done, err := c.transferCall(ctx, http.MethodGet, artifactPath(id, name)+"/content"+versionQuery(version), nil, 0, "")
	if err != nil {
		return ArtifactContent{}, err
	}
	return ArtifactContent{
		Body:        &cancelOnClose{ReadCloser: resp.Body, done: done},
		Size:        resp.ContentLength,
		ContentType: resp.Header.Get("Content-Type"),
		SHA256:      strings.Trim(resp.Header.Get("ETag"), `"`),
	}, nil
}

type cancelOnClose struct {
	io.ReadCloser
	done func()
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.done()
	return err
}

func (c *Client) transferCall(ctx context.Context, method, path string, body io.Reader, size int64, contentType string) (*http.Response, func(), error) {
	if err := c.Configured(); err != nil {
		return nil, nil, err
	}
	timeout := c.transfer
	if timeout == 0 {
		timeout = DefaultTransferTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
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
	if resp.StatusCode >= 300 {
		defer done()
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, nil, &Error{Status: resp.StatusCode, Category: apperror.Unauthorized, Message: c.reject}
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
		if err != nil {
			return nil, nil, fmt.Errorf("read the utena server's reply: %w", err)
		}
		return nil, nil, decodeError(resp.StatusCode, data)
	}
	return resp, done, nil
}

func readJSON(r io.Reader, out any) error {
	data, err := io.ReadAll(io.LimitReader(r, maxResponse))
	if err != nil {
		return fmt.Errorf("read the utena server's reply: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("read the utena server's reply: %w", err)
	}
	return nil
}
