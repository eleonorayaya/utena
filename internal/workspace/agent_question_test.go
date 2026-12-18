package workspace_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestListAgentsGivesABlockedAgentItsQuestionFromTheRexRecord(t *testing.T) {
	utena := testsupport.NewUtenaServer(t)
	client := api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
	ctx := context.Background()
	_, err := client.AddHost(ctx, "box", "unix:///box")
	require(t, err)
	_, err = client.AddWorkspace(ctx, "demo", "box")
	require(t, err)
	for _, name := range []string{"impl", "lead"} {
		_, err = client.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: name, Kind: "claude"})
		require(t, err)
	}
	runner := &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		switch {
		case slices.Contains(args, "program_status") && slices.Contains(args, "block:impl"):
			return []byte(`{"records":[{"state":"blocked","kind":"permission","msg":"approve Fetch"}]}`), nil
		case slices.Contains(args, "program_status"):
			return []byte(`{"records":[{"state":"idle"}]}`), nil
		case slices.Contains(args, "block"):
			return []byte(`{"blocks":[{"block_id":"block:impl","label":"impl"},{"block_id":"block:lead","label":"lead"}]}`), nil
		}
		return []byte(`{"sessions":[{"session_id":"session:1","label":"demo"}]}`), nil
	}}
	service := workspace.NewService(rex.NewClient(runner), &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), testsupport.PatientTimeout, client, workspace.Local{})

	entries, err := service.ListAgents(ctx, "", "demo")
	require(t, err)
	assert.Equal(t, []workspace.AgentEntry{
		{Name: "impl", Kind: "claude", State: "blocked", Question: "permission approve Fetch"},
		{Name: "lead", Kind: "claude", State: "idle"},
	}, entries)
}
