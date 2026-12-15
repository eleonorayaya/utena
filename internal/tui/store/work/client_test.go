package work_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// TestTheClientReadsAndApprovesThroughTheAPIShapes runs work.NewClient against a server that speaks the api
// shapes: a list of everything (one call), who the caller is, a task, an approval.
func TestTheClientReadsAndApprovesThroughTheAPIShapes(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	var approved api.WorkFeedbackRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/work" && r.URL.Query().Get("approver") == "me":
			_ = json.NewEncoder(w).Encode(api.WorkListResponse{Items: []api.WorkItem{{ID: "ut-1", Type: "task", Approver: "person:ann"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/work" && r.URL.Query().Get("creator") == "me":
			_ = json.NewEncoder(w).Encode(api.WorkListResponse{})
		case r.Method == http.MethodGet && r.URL.Path == "/work":
			_ = json.NewEncoder(w).Encode(api.WorkListResponse{Items: []api.WorkItem{{ID: "ut-1", Type: "task"}, {ID: "ut-2", Type: "goal"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/work/ut-1":
			_ = json.NewEncoder(w).Encode(api.WorkShowResponse{Item: api.WorkItem{ID: "ut-1", Title: "One"}})
		case r.Method == http.MethodPost && r.URL.Path == "/work/ut-1/approve":
			_ = json.NewDecoder(r.Body).Decode(&approved)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := work.NewClient(api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second))
	list, err := c.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, list.Items, 2)
	mu.Lock()
	assert.Equal(t, []string{"GET /work?all=true"}, seen, "one call to read the list")
	mu.Unlock()

	who, err := c.Me(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "person:ann", who)

	show, err := c.Show(t.Context(), "ut-1")
	require.NoError(t, err)
	assert.Equal(t, "One", show.Item.Title)

	require.NoError(t, c.Approve(t.Context(), "ut-1", "looks right"))
	assert.Equal(t, "looks right", approved.Reason)
}
