package work_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func str(s string) *string { return &s }

// TestEditCallsTheAPIInTheOrderOfTheCLI runs work.NewClient against a server that speaks the api shapes.
func TestEditCallsTheAPIInTheOrderOfTheCLI(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.Path+" "+string(body))
		_ = json.NewEncoder(w).Encode(struct{}{})
	}))
	defer srv.Close()
	c := work.NewClient(api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second))
	edit := func(e work.EditMsg) []string {
		seen = nil
		require.NoError(t, c.Edit(t.Context(), e))
		return seen
	}

	assert.Equal(t, []string{`POST /work/ut-1/title {"title":"New"}`}, edit(work.EditMsg{ID: "ut-1", Title: str("New")}))
	assert.Equal(t, []string{`POST /work/ut-1/text {"description":"why"}`}, edit(work.EditMsg{ID: "ut-1", Description: str("why")}))
	assert.Equal(t, []string{
		`POST /work/ut-1/text {"description":"why","acceptance":"done"}`,
		`POST /work/ut-1/title {"title":"New"}`,
	}, edit(work.EditMsg{ID: "ut-1", Title: str("New"), Description: str("why"), Acceptance: str("done")}), "text first, then title")
}

func TestEditIsInFlightUntilTheServerAnswersAndThenTheListIsReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Title: "Old"}}})
	e := work.EditMsg{ID: "g1", Title: str("New")}
	s, first := work.New(fake).Edit(e)
	assert.True(t, s.InFlight("g1"))
	s, second := s.Edit(e)
	assert.Nil(t, second, "no second call while one is in flight")

	answer := first()
	assert.Equal(t, work.Edited{ID: "g1"}, answer)
	s, cmd := s.Update(answer)
	assert.False(t, s.InFlight("g1"))
	require.NotNil(t, cmd)
	s, _ = s.Update(cmd())
	assert.Equal(t, "New", s.Items()[0].Title)
	assert.Equal(t, []string{"edit g1 title=New", "list"}, fake.Calls())
}

func TestAFailedEditReachesTheCallerAndTheListIsNotReadAgain(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Title: "Old"}}})
	fake.EditErr = errors.New("refused")
	s, cmd := work.New(fake).Edit(work.EditMsg{ID: "g1", Title: str("New")})
	msg, ok := cmd().(work.Edited)
	require.True(t, ok)
	assert.EqualError(t, msg.Err, "refused")
	s, cmd = s.Update(msg)
	assert.Nil(t, cmd)
	assert.False(t, s.InFlight("g1"))
	assert.Equal(t, []string{"edit g1 title=New"}, fake.Calls())
}
