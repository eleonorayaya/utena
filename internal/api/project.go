package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type Project struct {
	Name    string   `json:"name"`
	Prefix  string   `json:"prefix"`
	Host    string   `json:"host"`
	Repos   []string `json:"repos"`
	Base    string   `json:"base,omitempty"`
	Open    *int     `json:"open,omitempty"`
	Ready   *int     `json:"ready,omitempty"`
	Blocked *int     `json:"blocked,omitempty"`
}

type CreateProjectRequest struct {
	Name   string   `json:"name"`
	Prefix string   `json:"prefix,omitempty"`
	Repos  []string `json:"repos"`
	Base   string   `json:"base,omitempty"`
}

// EditProjectRequest changes a project; a field left out stays as it is, and a base of "" clears it.
type EditProjectRequest struct {
	Base *string `json:"base,omitempty"`
}

type ProjectResponse struct {
	Project Project `json:"project"`
}

type ProjectListResponse struct {
	Projects  []Project `json:"projects"`
	WorkError string    `json:"work_error,omitempty"`
}

var projectNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func ValidateProjectName(name string) error {
	if !projectNamePattern.MatchString(name) {
		return fmt.Errorf("NAME %q must match %s", name, projectNamePattern)
	}
	return nil
}

const UtenaProjectName, UtenaProjectPrefix = "utena", "ut"

var (
	projectPrefixPattern     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)
	projectPrefixCounterTail = regexp.MustCompile(`-[0-9]+$`)
)

func ValidateProjectPrefix(prefix string) error {
	if !projectPrefixPattern.MatchString(prefix) {
		return fmt.Errorf("PREFIX %q must match %s", prefix, projectPrefixPattern)
	}
	if strings.HasSuffix(prefix, "-") || projectPrefixCounterTail.MatchString(prefix) {
		return fmt.Errorf("PREFIX %q must not end in - or in -NUMBER", prefix)
	}
	return nil
}

// FallbackProjectPrefix picks a valid prefix for a project whose name is not one: the name cut to
// fit, else p and the first number that taken does not refuse.
func FallbackProjectPrefix(name string, taken func(prefix string) bool) string {
	cand := name
	if len(cand) > 20 {
		cand = cand[:20]
	}
	for cand != "" && ValidateProjectPrefix(cand) != nil {
		if strings.HasSuffix(cand, "-") {
			cand = strings.TrimRight(cand, "-")
		} else if loc := projectPrefixCounterTail.FindStringIndex(cand); loc != nil {
			cand = cand[:loc[0]]
		} else {
			break
		}
	}
	if cand != "" && ValidateProjectPrefix(cand) == nil && !taken(cand) {
		return cand
	}
	for n := 1; ; n++ {
		if p := fmt.Sprintf("p%d", n); !taken(p) {
			return p
		}
	}
}

func DefaultProjectPrefix(name string) string {
	if name == UtenaProjectName {
		return UtenaProjectPrefix
	}
	return name
}

func projectsPath(host string) (string, error) {
	path, err := hostPath(host)
	if err != nil {
		return "", err
	}
	return path + "/projects", nil
}

func (c *Client) AddProject(ctx context.Context, host, name, prefix, base string, repos []string) (Project, error) {
	path, err := projectsPath(host)
	if err != nil {
		return Project{}, err
	}
	var out ProjectResponse
	err = c.do(ctx, http.MethodPost, path, CreateProjectRequest{Name: name, Prefix: prefix, Repos: repos, Base: base}, &out)
	return out.Project, err
}

func (c *Client) EditProject(ctx context.Context, host, name string, req EditProjectRequest) (Project, error) {
	path, err := projectsPath(host)
	if err != nil {
		return Project{}, err
	}
	var out ProjectResponse
	err = c.do(ctx, http.MethodPatch, path+"/"+url.PathEscape(name), req, &out)
	return out.Project, err
}

func (c *Client) ListProjects(ctx context.Context, host string) ([]Project, error) {
	path, err := projectsPath(host)
	if err != nil {
		return nil, err
	}
	var out ProjectListResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

func (c *Client) ListProjectsWithCounts(ctx context.Context, host string) (ProjectListResponse, error) {
	path, err := projectsPath(host)
	if err != nil {
		return ProjectListResponse{}, err
	}
	var out ProjectListResponse
	err = c.do(ctx, http.MethodGet, path+"?counts=true", nil, &out)
	return out, err
}

func (c *Client) RemoveProject(ctx context.Context, host, name string) error {
	path, err := projectsPath(host)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, path+"/"+url.PathEscape(name), nil, nil)
}
