package repo_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type harness struct {
	t     *testing.T
	utena *testsupport.UtenaServer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return &harness{t: t, utena: testsupport.NewUtenaServer(t)}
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

func (h *harness) add(name, url string) (int, string) {
	h.t.Helper()
	data, err := json.Marshal(api.AddRepoRequest{Name: name, URL: url})
	require.NoError(h.t, err)
	return h.do(http.MethodPost, "/repos", string(data))
}

func (h *harness) put(workspace, name string) (int, string) {
	h.t.Helper()
	return h.do(http.MethodPut, "/workspaces/"+workspace+"/checkouts/"+name, "")
}

func (h *harness) clear(workspace string) (int, string) {
	h.t.Helper()
	return h.do(http.MethodDelete, "/workspaces/"+workspace+"/checkouts", "")
}

func (h *harness) rm(name string) (int, string) {
	h.t.Helper()
	return h.do(http.MethodDelete, "/repos/"+name, "")
}

func category(t *testing.T, body string) (string, string) {
	t.Helper()
	var out struct {
		Error struct {
			Category string `json:"category"`
			Message  string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &out), body)
	return out.Error.Category, out.Error.Message
}

func TestController_AddCreatesAndAnswers201(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.add("api", "https://h/o/api.git")

	assert.Equal(t, http.StatusCreated, status)
	assert.JSONEq(t, `{"repo":{"name":"api","url":"https://h/o/api.git"}}`, body)
	assert.Equal(t, []string{"api"}, h.utena.RepoNames(t))
}

func TestController_AddTwiceIs409AndKeepsTheFirstURL(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "https://h/o/api.git")

	status, body := h.add("api", "https://h/o/other.git")

	assert.Equal(t, http.StatusConflict, status)
	cat, msg := category(t, body)
	assert.Equal(t, "conflict", cat)
	assert.Equal(t, "repo api already exists", msg)
	_, list := h.do(http.MethodGet, "/repos", "")
	assert.JSONEq(t, `{"repos":[{"name":"api","url":"https://h/o/api.git"}]}`, list)
}

func TestController_AddAllowsTwoNamesWithOneURL(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	s1, _ := h.add("one", "https://h/o/r.git")
	s2, _ := h.add("two", "https://h/o/r.git")

	assert.Equal(t, http.StatusCreated, s1)
	assert.Equal(t, http.StatusCreated, s2)
}

func TestController_AddRejectsBadNamesAndURLsAndWritesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ok := "https://h/o/r.git"

	for name, tc := range map[string][2]string{
		"dotdot name":         {"..", ok},
		"name with dotdot":    {"a..b", ok},
		"docs":                {"docs", ok},
		"leading dash":        {"-x", ok},
		"empty name":          {"", ok},
		"slash in name":       {"a/b", ok},
		"name too long":       {strings.Repeat("a", 64), ok},
		"url x":               {"good", "x"},
		"url with a space":    {"good", "https://h/my repo"},
		"url leading dash":    {"good", "-oProxy=x://y"},
		"url with a newline":  {"good", "https://h/a\nb"},
		"url with a tab":      {"good", "https://h/a\tb"},
		"empty url":           {"good", ""},
		"url relative path":   {"good", "./r"},
		"url scp with a dash": {"good", "-u@h:r"},
	} {
		status, body := h.add(tc[0], tc[1])
		assert.Equal(t, http.StatusBadRequest, status, name)
		cat, _ := category(t, body)
		assert.Equal(t, "invalid", cat, name)
	}
	assert.Empty(t, h.utena.RepoNames(t))
}

func TestController_AddAcceptsEveryURLForm(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	for i, u := range []string{"https://h/o/r.git", "ssh://git@h:22/o/r", "git@h:o/r.git", "/abs/r", "file:///abs/r"} {
		status, body := h.add("r"+string(rune('a'+i)), u)
		assert.Equal(t, http.StatusCreated, status, u+" "+body)
	}
}

func TestController_AddRejectsAMalformedBody(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	for _, body := range []string{"", "nope", `{"name":"a","url":"/x","extra":1}`, `[]`} {
		status, resp := h.do(http.MethodPost, "/repos", body)
		assert.Equal(t, http.StatusBadRequest, status, body)
		cat, _ := category(t, resp)
		assert.Equal(t, "invalid", cat, body)
	}
	assert.Empty(t, h.utena.RepoNames(t))
}

func TestController_ListIsEmptyWithNoRepos(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.do(http.MethodGet, "/repos", "")

	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"repos":[]}`, body)
}

func TestStore_Controller_ListSortsByNameInByteOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, name := range []string{"b", "a", "B", "A", "a-b", "a.b", "a1"} {
		h.add(name, "/r/"+name)
	}

	status, body := h.do(http.MethodGet, "/repos", "")

	assert.Equal(t, http.StatusOK, status)
	var out api.ListReposResponse
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	var names []string
	for _, r := range out.Repos {
		names = append(names, r.Name)
	}
	assert.Equal(t, []string{"A", "B", "a", "a-b", "a.b", "a1", "b"}, names)
}

func TestController_RemoveOfAnUnknownNameIs404(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.rm("nope")

	assert.Equal(t, http.StatusNotFound, status)
	cat, msg := category(t, body)
	assert.Equal(t, "not_found", cat)
	assert.Equal(t, "repo nope is not known", msg)
}

func TestController_RemoveDeletesAnUnusedRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	h.add("web", "/r/web")

	status, body := h.rm("api")

	assert.Equal(t, http.StatusNoContent, status)
	assert.Empty(t, body)
	assert.Equal(t, []string{"web"}, h.utena.RepoNames(t))
}

func TestStore_Controller_RemoveIsRefusedWhileWorkspacesUseTheRepoNamingThemSorted(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	h.add("web", "/r/web")
	for _, ws := range []string{"b", "a"} {
		status, _ := h.put(ws, "api")
		require.Equal(t, http.StatusOK, status)
	}

	status, body := h.rm("api")

	assert.Equal(t, http.StatusConflict, status)
	cat, msg := category(t, body)
	assert.Equal(t, "conflict", cat)
	assert.Equal(t, "repo api is used by workspaces: a, b", msg)
	assert.Equal(t, []string{"api", "web"}, h.utena.RepoNames(t))

	status, _ = h.clear("a")
	require.Equal(t, http.StatusNoContent, status)
	_, body = h.rm("api")
	_, msg = category(t, body)
	assert.Equal(t, "repo api is used by workspaces: b", msg)

	status, _ = h.clear("b")
	require.Equal(t, http.StatusNoContent, status)
	status, _ = h.rm("api")
	assert.Equal(t, http.StatusNoContent, status)
	assert.Equal(t, []string{"web"}, h.utena.RepoNames(t))
}

func TestController_RemoveNamesWorkspacesInByteOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	for _, ws := range []string{"a-b", "a1", "ab", "a"} {
		h.put(ws, "api")
	}

	_, body := h.rm("api")

	_, msg := category(t, body)
	assert.Equal(t, "repo api is used by workspaces: a, a-b, a1, ab", msg)
}

func TestController_RemoveSaysUsedByAProjectWhenNoCheckoutsRemain(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	h.put("a", "api")
	root := h.utena.DB.Gorm().Session(&gorm.Session{NewDB: true})
	require.NoError(t, h.utena.DB.Gorm().Callback().Delete().After("gorm:delete").Register("test:clear", func(tx *gorm.DB) {
		if tx.Statement.Table == "repos" && tx.Error != nil {
			require.NoError(t, root.Exec("DELETE FROM checkouts").Error)
		}
	}))

	status, body := h.rm("api")

	assert.Equal(t, http.StatusConflict, status)
	cat, msg := category(t, body)
	assert.Equal(t, "conflict", cat)
	assert.Equal(t, "repo api is used by a project", msg)
}

func TestController_PutRecordsTheCheckoutAndReturnsTheRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "https://h/o/api.git")

	status, body := h.put("demo", "api")

	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"repo":{"name":"api","url":"https://h/o/api.git"}}`, body)
	assert.Equal(t, []string{"demo/api"}, h.utena.Rows(t))
}

func TestController_PutTwiceLeavesOneRow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")

	s1, _ := h.put("demo", "api")
	s2, _ := h.put("demo", "api")

	assert.Equal(t, http.StatusOK, s1)
	assert.Equal(t, http.StatusOK, s2)
	assert.Equal(t, []string{"demo/api"}, h.utena.Rows(t))
}

func TestController_PutForAnUnknownRepoIs404AndLeavesNoRow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.put("demo", "nope")

	assert.Equal(t, http.StatusNotFound, status)
	cat, msg := category(t, body)
	assert.Equal(t, "not_found", cat)
	assert.Equal(t, "repo nope is not known", msg)
	assert.Empty(t, h.utena.Rows(t))
}

func TestStore_Controller_PutIs404WhenTheRepoIsDeletedBetweenTheLookupAndTheInsert(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	root := h.utena.DB.Gorm().Session(&gorm.Session{NewDB: true})
	deleted := 0
	require.NoError(t, h.utena.DB.Gorm().Callback().Create().Before("gorm:begin_transaction").Register("test:delete-repo", func(tx *gorm.DB) {
		if tx.Statement.Table == "checkouts" {
			res := root.Exec("DELETE FROM repos")
			require.NoError(t, res.Error)
			deleted += int(res.RowsAffected)
		}
	}))

	status, body := h.put("demo", "api")

	assert.Equal(t, 1, deleted)
	assert.Equal(t, http.StatusNotFound, status)
	cat, _ := category(t, body)
	assert.Equal(t, "not_found", cat)
	assert.Empty(t, h.utena.Rows(t))
}

func TestController_PutRejectsABadWorkspaceName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")

	for _, ws := range []string{"Upper", "-x", "a_b", strings.Repeat("a", 64), "a%20b"} {
		status, body := h.put(ws, "api")
		assert.Equal(t, http.StatusBadRequest, status, ws)
		cat, _ := category(t, body)
		assert.Equal(t, "invalid", cat, ws)
	}
	assert.Empty(t, h.utena.Rows(t))
}

func TestController_ClearRemovesEveryRowOfTheWorkspaceOnly(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	h.add("web", "/r/web")
	h.put("a", "api")
	h.put("a", "web")
	h.put("b", "api")

	status, body := h.clear("a")

	assert.Equal(t, http.StatusNoContent, status)
	assert.Empty(t, body)
	assert.Equal(t, []string{"b/api"}, h.utena.Rows(t))
}

func TestController_ClearWithNoRowsIs204(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, _ := h.clear("x")

	assert.Equal(t, http.StatusNoContent, status)
}

func TestController_ClearRejectsABadWorkspaceName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.clear("Bad")

	assert.Equal(t, http.StatusBadRequest, status)
	cat, _ := category(t, body)
	assert.Equal(t, "invalid", cat)
}

func TestStore_Checkout_UpsertWithANonexistentRepoIDReturnsTheSentinel(t *testing.T) {
	t.Parallel()
	utena := testsupport.NewUtenaServer(t)

	err := repo.NewCheckoutStore(utena.DB).Upsert(context.Background(), "demo", "no-such-repo-id")

	assert.ErrorIs(t, err, repo.ErrNotFound)
	assert.Empty(t, utena.Rows(t))
}

func TestStore_DeleteOfARepoWithACheckoutReturnsTheInUseSentinel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add("api", "/r/api")
	h.put("demo", "api")

	err := repo.NewStore(h.utena.DB).Delete(context.Background(), "api")

	assert.ErrorIs(t, err, repo.ErrInUse)
	assert.Equal(t, []string{"api"}, h.utena.RepoNames(t))
}

func TestStore_DeleteOfAnUnknownNameReturnsTheNotFoundSentinel(t *testing.T) {
	t.Parallel()
	utena := testsupport.NewUtenaServer(t)

	err := repo.NewStore(utena.DB).Delete(context.Background(), "nope")

	assert.ErrorIs(t, err, repo.ErrNotFound)
}
