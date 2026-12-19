package work_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// TestTheClientReadsThroughTheAPIShapes runs work.NewClient against a server that speaks the api shapes.
func TestTheClientReadsThroughTheAPIShapes(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		switch r.URL.Path {
		case "/whoami":
			_ = json.NewEncoder(w).Encode(api.WhoamiResponse{Principal: "person:ann"})
		case "/work":
			_ = json.NewEncoder(w).Encode(api.WorkListResponse{Items: []api.WorkItem{{ID: "ut-1"}, {ID: "ut-2"}}})
		case "/work/ut-1/approve":
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := work.NewClient(api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second))
	list, err := c.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, list.Items, 2)
	who, err := c.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "person:ann", who)
	require.NoError(t, c.Approve(t.Context(), "ut-1", "ok"))
	assert.Equal(t, []string{"GET /work?all=true", "GET /whoami", "POST /work/ut-1/approve"}, seen, "one call each")
}
