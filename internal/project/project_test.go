package project_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type harness struct {
	t     *testing.T
	utena *testsupport.UtenaServer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, utena: testsupport.NewUtenaServer(t)}
	for _, name := range []string{"box", "lab"} {
		require.NoError(t, h.utena.DB.Gorm().Create(&model.Host{Name: name, Endpoint: "unix:///" + name}).Error)
	}
	h.utena.AddRepo(t, "api", "/r/api")
	h.utena.AddRepo(t, "web", "/r/web")
	h.utena.Work.Shim.ReplyFor("count", `{"groups":[],"total":0}`, "", 0)
	return h
}

func (h *harness) do(method, path, body string) (int, string) {
	h.t.Helper()
	req, err := http.NewRequest(method, h.utena.URL+path, strings.NewReader(body))
	require.NoError(h.t, err)
	resp, err := h.utena.HTTP.Do(req)
	require.NoError(h.t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(h.t, err)
	return resp.StatusCode, string(data)
}

func (h *harness) create(host, body string) (int, string) {
	h.t.Helper()
	return h.do(http.MethodPost, "/hosts/"+host+"/projects", body)
}

func (h *harness) count(table string) int64 {
	h.t.Helper()
	var n int64
	require.NoError(h.t, h.utena.DB.Gorm().Table(table).Count(&n).Error)
	return n
}

func message(t *testing.T, body string) (apperror.Category, string) {
	t.Helper()
	var b apperror.Body
	require.NoError(t, json.Unmarshal([]byte(body), &b), body)
	return b.Error.Category, b.Error.Message
}

func TestController_CreatesAProjectWithAndWithoutRepos(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.create("box", `{"name":"alpha","repos":["web","api"]}`)
	assert.Equal(t, http.StatusCreated, status, body)
	assert.JSONEq(t, `{"project":{"name":"alpha","prefix":"alpha","host":"box","repos":["api","web"]}}`, body)

	status, body = h.create("box", `{"name":"tools","repos":[]}`)
	assert.Equal(t, http.StatusCreated, status, body)
	assert.JSONEq(t, `{"project":{"name":"tools","prefix":"tools","host":"box","repos":[]}}`, body)

	status, body = h.create("box", `{"name":"bare"}`)
	assert.Equal(t, http.StatusCreated, status, body)
	assert.Equal(t, int64(3), h.count("projects"))
	assert.Equal(t, int64(2), h.count("project_repos"))
}

func TestController_ATakenNameIsAConflictOnAnyHost(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)

	status, body = h.create("box", `{"name":"alpha","repos":["api"]}`)
	assert.Equal(t, http.StatusConflict, status, body)
	cat, msg := message(t, body)
	assert.Equal(t, apperror.Conflict, cat)
	assert.Contains(t, msg, "alpha")
	status, body = h.create("lab", `{"name":"alpha"}`)
	assert.Equal(t, http.StatusConflict, status, body)
	_, msg = message(t, body)
	assert.Contains(t, msg, "another host")
	status, body = h.create("lab", `{"name":"beta"}`)
	assert.Equal(t, http.StatusCreated, status, body)
	assert.Equal(t, int64(2), h.count("projects"))
	assert.Equal(t, int64(0), h.count("project_repos"), "a refused create writes no links")
}

func TestController_RefusesBadInputWithNothingWritten(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	tests := map[string]struct {
		host   string
		body   string
		status int
		msg    string
	}{
		"empty name":    {"box", `{"name":""}`, http.StatusBadRequest, "NAME"},
		"upper case":    {"box", `{"name":"Alpha"}`, http.StatusBadRequest, "NAME"},
		"space":         {"box", `{"name":"a b"}`, http.StatusBadRequest, "NAME"},
		"colon":         {"box", `{"name":"a:b"}`, http.StatusBadRequest, "NAME"},
		"comma":         {"box", `{"name":"a,b"}`, http.StatusBadRequest, "NAME"},
		"leading dash":  {"box", `{"name":"-a"}`, http.StatusBadRequest, "NAME"},
		"too long":      {"box", `{"name":"` + strings.Repeat("a", 64) + `"}`, http.StatusBadRequest, "NAME"},
		"unknown host":  {"nowhere", `{"name":"alpha"}`, http.StatusBadRequest, "host nowhere is not on the utena server"},
		"bad host name": {"Bad_Host", `{"name":"alpha"}`, http.StatusBadRequest, "NAME"},
		"unknown repo":  {"box", `{"name":"alpha","repos":["api","ghost"]}`, http.StatusNotFound, "repo ghost is not known"},
		"unknown field": {"box", `{"name":"alpha","extra":1}`, http.StatusBadRequest, "name and repos"},
		"not an object": {"box", `[]`, http.StatusBadRequest, "name and repos"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			status, body := h.create(tc.host, tc.body)
			assert.Equal(t, tc.status, status, body)
			_, msg := message(t, body)
			assert.Contains(t, msg, tc.msg)
		})
	}
	assert.Equal(t, int64(0), h.count("projects"))
	assert.Equal(t, int64(0), h.count("project_repos"))
}

func TestController_RepeatsOfARepoCountOnce(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.create("box", `{"name":"alpha","repos":["api","api","web","api"]}`)

	assert.Equal(t, http.StatusCreated, status, body)
	assert.JSONEq(t, `{"project":{"name":"alpha","prefix":"alpha","host":"box","repos":["api","web"]}}`, body)
	assert.Equal(t, int64(2), h.count("project_repos"))
}

func TestStore_AFailureWritingTheLinksLeavesNoProjectRow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	var box model.Host
	require.NoError(t, h.utena.DB.Gorm().Where("name = ?", "box").Take(&box).Error)
	store := project.NewStore(h.utena.DB)

	err := store.Create(context.Background(), &model.Project{Name: "alpha", HostID: box.ID}, []string{"no-such-repo-id"})

	require.Error(t, err)
	assert.Equal(t, int64(0), h.count("projects"))
	assert.Equal(t, int64(0), h.count("project_repos"))
}

func TestController_ListIsPerHostAndSorted(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, c := range []struct{ host, body string }{
		{"box", `{"name":"zeta","repos":["web"]}`},
		{"box", `{"name":"alpha","repos":["web","api"]}`},
		{"box", `{"name":"mid"}`},
		{"lab", `{"name":"other"}`},
	} {
		status, body := h.create(c.host, c.body)
		require.Equal(t, http.StatusCreated, status, body)
	}

	status, body := h.do(http.MethodGet, "/hosts/box/projects", "")

	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"projects":[{"name":"alpha","prefix":"alpha","host":"box","repos":["api","web"]},{"name":"mid","prefix":"mid","host":"box","repos":[]},{"name":"zeta","prefix":"zeta","host":"box","repos":["web"]}]}`, body)
	status, body = h.do(http.MethodGet, "/hosts/lab/projects", "")
	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"projects":[{"name":"other","prefix":"other","host":"lab","repos":[]}]}`, body)
}

func TestController_ListOfAnEmptyHostIsAnEmptyArrayAndAnUnknownHostIs404(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.do(http.MethodGet, "/hosts/box/projects", "")
	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"projects":[]}`, body)

	status, _ = h.do(http.MethodGet, "/hosts/nowhere/projects", "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestController_DeleteIs204ThenNotFoundAndRemovesTheLinks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha","repos":["api","web"]}`)
	require.Equal(t, http.StatusCreated, status, body)
	status, body = h.create("lab", `{"name":"beta","repos":["api"]}`)
	require.Equal(t, http.StatusCreated, status, body)

	status, body = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	assert.Equal(t, http.StatusNoContent, status, body)
	assert.Equal(t, int64(1), h.count("projects"), "the other host's project stays")
	assert.Equal(t, int64(1), h.count("project_repos"))

	status, body = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	assert.Equal(t, http.StatusNotFound, status)
	cat, _ := message(t, body)
	assert.Equal(t, apperror.NotFound, cat)
	status, _ = h.do(http.MethodDelete, "/hosts/nowhere/projects/alpha", "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestController_AHostWithAProjectAndARepoAProjectUsesCannotBeRemoved(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha","repos":["api"]}`)
	require.Equal(t, http.StatusCreated, status, body)

	status, body = h.do(http.MethodDelete, "/hosts/box", "")
	assert.Equal(t, http.StatusConflict, status, body)
	_, msg := message(t, body)
	assert.Equal(t, "host has workspaces or projects", msg)

	status, body = h.do(http.MethodDelete, "/repos/api", "")
	assert.Equal(t, http.StatusConflict, status, body)
	_, msg = message(t, body)
	assert.Equal(t, "repo api is used by a project", msg)

	status, _ = h.do(http.MethodDelete, "/repos/web", "")
	assert.Equal(t, http.StatusNoContent, status, "an unused repo can still go")
	status, _ = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	require.Equal(t, http.StatusNoContent, status)
	status, _ = h.do(http.MethodDelete, "/repos/api", "")
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = h.do(http.MethodDelete, "/hosts/box", "")
	assert.Equal(t, http.StatusNoContent, status)
}

const (
	countReply = `{"groups":[{"count":1,"group":"closed"},{"count":2,"group":"open"}],"total":3}`
	readyReply = `[{"id":"a","issue_type":"task"}]`
)

func TestController_ListCountsAreOptInAndComeFromBd(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)
	h.utena.Work.Shim.ReplyFor("count", countReply, "", 0)
	h.utena.Work.Shim.ReplyFor("ready", readyReply, "", 0)
	h.utena.Work.Shim.ReplyFor("blocked", "[]", "", 0)

	status, body = h.do(http.MethodGet, "/hosts/box/projects", "")
	assert.Equal(t, http.StatusOK, status)
	assert.NotContains(t, body, "open")
	assert.Empty(t, h.utena.Work.Shim.Calls(), "a plain list never calls bd")

	status, body = h.do(http.MethodGet, "/hosts/box/projects?counts=true", "")
	assert.Equal(t, http.StatusOK, status, body)
	var got api.ProjectListResponse
	require.NoError(t, json.Unmarshal([]byte(body), &got))
	require.Len(t, got.Projects, 1)
	assert.Equal(t, 2, *got.Projects[0].Open)
	assert.Equal(t, 1, *got.Projects[0].Ready)
	assert.Equal(t, 0, *got.Projects[0].Blocked)
	assert.Empty(t, got.WorkError)
}

func TestController_ListCountsOfThreeProjectsRunSideBySideInProjectOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		status, body := h.create("box", `{"name":"`+name+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
	}
	shim := h.utena.Work.Shim
	shim.Rendezvous(4, 10*time.Second)
	shim.ReplyWhen([]string{"count", "-l", "project:alpha"}, `{"groups":[{"count":1,"group":"open"}],"total":1}`, "", 0)
	shim.ReplyWhen([]string{"count", "-l", "project:beta"}, `{"groups":[{"count":2,"group":"open"}],"total":2}`, "", 0)
	shim.ReplyWhen([]string{"count", "-l", "project:gamma"}, `{"groups":[{"count":3,"group":"open"}],"total":3}`, "", 0)
	shim.ReplyFor("ready", readyReply, "", 0)
	shim.ReplyFor("blocked", "[]", "", 0)

	status, body := h.do(http.MethodGet, "/hosts/box/projects?counts=true", "")

	assert.Equal(t, http.StatusOK, status, body)
	var got api.ProjectListResponse
	require.NoError(t, json.Unmarshal([]byte(body), &got))
	require.Len(t, got.Projects, 3)
	for i, p := range got.Projects {
		assert.Equal(t, i+1, *p.Open, p.Name)
		assert.Equal(t, 1, *p.Ready, p.Name)
	}
	assert.Len(t, shim.Calls(), 9)
	assert.Equal(t, 4, shim.MaxOverlap())
}

func TestController_ListCountsThatBdCannotAnswerAreAWorkErrorWithNoCounts(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)
	h.utena.Work.Shim.ReplyFor("count", "", "Error: Dolt server unreachable at 127.0.0.1:1", 1)

	status, body = h.do(http.MethodGet, "/hosts/box/projects?counts=true", "")

	assert.Equal(t, http.StatusOK, status, body)
	var got api.ProjectListResponse
	require.NoError(t, json.Unmarshal([]byte(body), &got))
	assert.Contains(t, got.WorkError, "not reachable")
	require.Len(t, got.Projects, 1)
	assert.Nil(t, got.Projects[0].Open)
}

func TestController_DeleteIsRefusedWhileItemsAreOpenAndWhenBdCannotBeRead(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)

	h.utena.Work.Shim.ReplyFor("count", countReply, "", 0)
	status, body = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	assert.Equal(t, http.StatusConflict, status, body)
	_, msg := message(t, body)
	assert.Equal(t, "project alpha still has 2 open items", msg)

	h.utena.Work.Shim.ReplyFor("count", "", "Error: Dolt server unreachable at 127.0.0.1:1", 1)
	status, body = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	assert.Equal(t, http.StatusServiceUnavailable, status, body)
	assert.Contains(t, body, "nothing removed")
	assert.Equal(t, int64(1), h.count("projects"))
}
