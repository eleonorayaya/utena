package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

// rosterOf is a utena client whose server lists the given agents, whatever the workspace. The
// server lives as long as the test binary.
func rosterOf(agents ...api.Agent) *api.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(api.AgentListResponse{Agents: agents})
	}))
	return api.NewClient(srv.URL, testsupport.HTTPClient(srv.URL), time.Minute, time.Minute)
}

// sendRoster is the roster of the panes agentBlocks labels as agents. Their kind is none that reads a reply from the screen.
var sendRoster = sync.OnceValue(func() *api.Client {
	return rosterOf(api.Agent{Name: "a1", Kind: "stub"}, api.Agent{Name: "a2", Kind: "stub"})
})
