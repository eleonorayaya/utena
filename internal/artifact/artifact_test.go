package artifact_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type rig struct {
	t       *testing.T
	url     string
	c       *api.Client
	objects *artifact.FakeObjects
	work    *testsupport.Work
}

func newRig(t *testing.T) *rig { return newRigMode(t, grant.ModeLog) }

func newRigMode(t *testing.T, mode grant.Mode) *rig {
	t.Helper()
	// The items here are made without the event grants a real create writes, so this pins log mode: the checks themselves are tested in internal/e2e, in both modes.
	db := testsupport.NewMigratedDB(t)
	w := testsupport.NewWork(t)
	objects := artifact.NewFakeObjects()
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewHandler(logger, testsupport.Token, testsupport.ControllersWith(db, logger, w.Client, objects, mode)...))
	t.Cleanup(srv.Close)
	c := api.NewClient(srv.URL, testsupport.HTTPClient(srv.URL), testsupport.PatientTimeout, testsupport.PatientTimeout)
	ctx := context.Background()
	_, err := c.AddHost(ctx, "box", "unix:///box")
	require.NoError(t, err)
	_, err = c.AddWorkspace(ctx, "ws-a", "box")
	require.NoError(t, err)
	id := "c-impl"
	_, err = c.AddAgent(ctx, "ws-a", api.CreateAgentRequest{Name: "impl", Kind: "claude", ConversationID: &id})
	require.NoError(t, err)
	w.Shim.ReplyFor("show", `[{"id":"ut-1","title":"T","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
	return &rig{t: t, url: srv.URL, c: c, objects: objects, work: w}
}

func (r *rig) add(name, body string) api.Artifact {
	r.t.Helper()
	a, err := r.c.AddArtifact(context.Background(), "ut-1", name, "text/markdown", int64(len(body)), strings.NewReader(body))
	require.NoError(r.t, err)
	return a
}

func (r *rig) read(name string, version int) string {
	r.t.Helper()
	got, err := r.c.ReadArtifact(context.Background(), "ut-1", name, version)
	require.NoError(r.t, err)
	defer func() { _ = got.Body.Close() }()
	b, err := io.ReadAll(got.Body)
	require.NoError(r.t, err)
	return string(b)
}

func category(t *testing.T, err error) apperror.Category {
	t.Helper()
	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	return apiErr.Category
}

func TestArtifact_AddingANameAgainAddsAVersionAndBothStayReadable(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	first := r.add("plan.md", "# one")
	second := r.add("plan.md", "# two")

	assert.Equal(t, 1, first.Version)
	assert.Equal(t, 2, second.Version)
	assert.Equal(t, "owner", second.By)
	assert.Equal(t, "# one", r.read("plan.md", 1))
	assert.Equal(t, "# two", r.read("plan.md", 0))
	list, err := r.c.ListArtifacts(context.Background(), "ut-1")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, 2, list[0].Version)
	require.NotNil(t, list[0].Versions)
	assert.Equal(t, 2, *list[0].Versions)
	shown, err := r.c.ShowArtifact(context.Background(), "ut-1", "plan.md")
	require.NoError(t, err)
	assert.Len(t, shown.Versions, 2)
}

func TestStore_Artifact_VersionNumbersAreNeverReusedAfterARemove(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	r.add("plan.md", "a")
	r.add("plan.md", "b")

	require.NoError(t, r.c.RemoveArtifact(ctx, "ut-1", "plan.md", 2))
	assert.Equal(t, 3, r.add("plan.md", "c").Version)
	require.NoError(t, r.c.RemoveArtifact(ctx, "ut-1", "plan.md", 0))
	list, err := r.c.ListArtifacts(ctx, "ut-1")
	require.NoError(t, err)
	assert.Empty(t, list)
	assert.Equal(t, 4, r.add("plan.md", "d").Version)
	assert.Len(t, r.objects.Keys(), 1)
}

func TestStore_Artifact_ConcurrentAddsOfOneNameGetDistinctNumbers(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	const n = 6
	versions := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := fmt.Sprint(i)
			a, err := r.c.AddArtifact(context.Background(), "ut-1", "log.txt", "text/plain", int64(len(body)), strings.NewReader(body))
			if assert.NoError(t, err) {
				versions[i] = a.Version
			}
		}()
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{1, 2, 3, 4, 5, 6}, versions)
}

func TestArtifact_RefusalsStoreNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()

	big := int64(testsupport.ArtifactMaxSize + 1)
	_, err := r.c.AddArtifact(ctx, "ut-1", "big.bin", "", big, io.LimitReader(zeros{}, big))
	assert.Equal(t, apperror.Conflict, category(t, err))

	r.work.Shim.ReplyFor("show", "", "Error: no issue found matching ut-9", 1)
	_, err = r.c.AddArtifact(ctx, "ut-9", "x.md", "text/markdown", 1, strings.NewReader("x"))
	assert.Equal(t, apperror.NotFound, category(t, err))

	_, err = r.c.AddArtifact(ctx, "ut-1", "bad@name", "", 1, strings.NewReader("x"))
	assert.Equal(t, apperror.Invalid, category(t, err))
	_, err = r.c.AddArtifact(ctx, "ut-1", "x.md", "not a type;;", 1, strings.NewReader("x"))
	assert.Equal(t, apperror.Invalid, category(t, err))

	assert.Empty(t, r.objects.Calls())
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestStore_Artifact_AFailedPutLeavesNoRow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.objects.FailPut(errors.New("bucket down"))

	_, err := r.c.AddArtifact(context.Background(), "ut-1", "x.md", "text/markdown", 1, strings.NewReader("x"))

	assert.Equal(t, apperror.Unavailable, category(t, err))
	list, err := r.c.ListArtifacts(context.Background(), "ut-1")
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestArtifact_RemoveIsRefusedToAnAgentAndFinishesWhenRunAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	r.add("plan.md", "a")

	err := r.c.As("ws-a", "impl", "").RemoveArtifact(ctx, "ut-1", "plan.md", 0)
	assert.Equal(t, apperror.Invalid, category(t, err))

	r.objects.FailDelete(errors.New("bucket down"))
	err = r.c.RemoveArtifact(ctx, "ut-1", "plan.md", 0)
	assert.Equal(t, apperror.Unavailable, category(t, err))
	assert.Equal(t, "a", r.read("plan.md", 0))

	r.objects.FailDelete(nil)
	require.NoError(t, r.c.RemoveArtifact(ctx, "ut-1", "plan.md", 0))
	_, err = r.c.ShowArtifact(ctx, "ut-1", "plan.md")
	assert.Equal(t, apperror.NotFound, category(t, err))
	assert.Empty(t, r.objects.Keys())
}

func TestArtifact_AnAgentAddsUnderItsOwnName(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	body := "evidence"
	a, err := r.c.As("ws-a", "impl", "").AddArtifact(context.Background(), "ut-1", "evidence.txt", "text/plain", int64(len(body)), strings.NewReader(body))
	require.NoError(t, err)
	assert.Equal(t, "ws-a.impl", a.By)
}

func (r *rig) raw(method, path string, body io.Reader, size int64) *http.Response {
	r.t.Helper()
	req, err := http.NewRequest(method, r.url+path, body)
	require.NoError(r.t, err)
	req.ContentLength = size
	resp, err := testsupport.HTTPClient(r.url).Do(req)
	require.NoError(r.t, err)
	r.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestArtifactController_ContentHeadersAndRequestChecks(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	a := r.add("plan.md", "# hi")

	resp := r.raw(http.MethodGet, "/work/ut-1/artifacts/plan.md/content", nil, 0)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "text/markdown", resp.Header.Get("Content-Type"))
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "sandbox", resp.Header.Get("Content-Security-Policy"))
	assert.Equal(t, `attachment; filename="plan.md"`, resp.Header.Get("Content-Disposition"))
	assert.Equal(t, `"`+a.SHA256+`"`, resp.Header.Get("ETag"))

	assert.Equal(t, http.StatusBadRequest, r.raw(http.MethodGet, "/work/ut-1/artifacts/plan.md/content?version=x", nil, 0).StatusCode)
	assert.Equal(t, http.StatusNotFound, r.raw(http.MethodGet, "/work/ut-1/artifacts/plan.md/content?version=9", nil, 0).StatusCode)
	assert.Equal(t, http.StatusBadRequest, r.raw(http.MethodPost, "/work/ut-1/artifacts/chunked.md", bytes.NewReader([]byte("x")), -1).StatusCode)
}

func TestArtifactController_ABodyShorterThanItsLengthIsRefusedAndStoresNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	conn, err := net.Dial("tcp", strings.TrimPrefix(r.url, "http://"))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = fmt.Fprintf(conn, "POST /work/ut-1/artifacts/x.txt HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\nContent-Type: text/plain\r\nContent-Length: 10\r\n\r\nshort", testsupport.Token)
	require.NoError(t, err)
	require.NoError(t, conn.(*net.TCPConn).CloseWrite())

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Empty(t, r.objects.Keys())
	list, err := r.c.ListArtifacts(context.Background(), "ut-1")
	require.NoError(t, err)
	assert.Empty(t, list)
}
