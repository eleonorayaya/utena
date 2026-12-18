package assignment_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func linkedItem(id string, links ...string) string {
	s := `{"id":"` + id + `","title":"T","status":"open","issue_type":"task","labels":["project:alpha"],"metadata":{"links":[`
	for i, l := range links {
		if i > 0 {
			s += ","
		}
		s += `"` + l + `"`
	}
	return s + `]}}`
}

func TestWorkLinks_TheRouteAddsAndRemovesWithOneUpdateAndAnswers204(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(linkedItem("ut-1.1", "https://a.example/1", "https://a.example/2")), "", 0)

	err := w.c.EditWorkLinks(context.Background(), "ut-1.1", api.WorkLinksRequest{Add: []string{"https://a.example/3", "https://a.example/1"}, Remove: []string{"https://a.example/2"}})

	require.NoError(t, err)
	calls := shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"update", "ut-1.1", "--metadata", `{"links":["https://a.example/1","https://a.example/3"]}`}, calls[1].Args[4:])
}

func TestWorkLinks_TheRouteMapsRefusalsToTheirStatuses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	var apiErr *api.Error

	require.ErrorAs(t, w.c.EditWorkLinks(ctx, "ut-1.1", api.WorkLinksRequest{Add: []string{"ftp://a.example"}}), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	require.ErrorAs(t, w.c.EditWorkLinks(ctx, "ut-1.1", api.WorkLinksRequest{}), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	assert.Empty(t, shim.Calls(), "a bad request makes no bd call")

	shim.ReplyFor("show", "", "Issue ut-9 not found", 1)
	require.ErrorAs(t, w.c.EditWorkLinks(ctx, "ut-9", api.WorkLinksRequest{Add: []string{"https://a.example"}}), &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.Status)
}

func TestWorkLinks_TheCapIs400AndADuplicateIsIgnored(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	var have []string
	for i := 0; i < 20; i++ {
		have = append(have, "https://a.example/"+string(rune('a'+i)))
	}
	shim.ReplyFor("show", items(linkedItem("ut-1.1", have...)), "", 0)

	var apiErr *api.Error
	require.ErrorAs(t, w.c.EditWorkLinks(context.Background(), "ut-1.1", api.WorkLinksRequest{Add: []string{"https://a.example/new"}}), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	require.NoError(t, w.c.EditWorkLinks(context.Background(), "ut-1.1", api.WorkLinksRequest{Add: []string{have[0]}}))
}

func TestWorkLinks_AnUnknownFieldInTheBodyIs400(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	req, err := http.NewRequest(http.MethodPost, w.utena.URL+"/work/ut-1.1/links", strings.NewReader(`{"add":["https://a.example"],"set":[]}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(api.CallerHeader, "owner")
	resp, err := w.utena.HTTP.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Empty(t, w.utena.Work.Shim.Calls())
}

func TestWorkNew_LinksGoIntoTheCreateCallAndABadOneIs400(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyFor("create", "ut-5\n", "", 0)

	id, err := w.c.NewWork(context.Background(), api.NewWorkRequest{Title: "G", Project: "alpha", Links: []string{"https://a.example/1"}})

	require.NoError(t, err)
	assert.Equal(t, "ut-5", id)
	calls := shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"--metadata", `{"links":["https://a.example/1"]}`, "--id=ut-1"}, calls[0].Args[len(calls[0].Args)-3:])

	var apiErr *api.Error
	require.ErrorAs(t, func() error {
		_, err := w.c.NewWork(context.Background(), api.NewWorkRequest{Title: "G", Project: "alpha", Links: []string{"nope"}})
		return err
	}(), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	assert.Len(t, shim.Calls(), 1)
}
