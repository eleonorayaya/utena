package workspace_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestListEntriesCarryTheEndpointOfTheirHost(t *testing.T) {
	utena := testsupport.NewUtenaServer(t)
	client := api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
	ctx := context.Background()
	_, err := client.AddHost(ctx, "box", "unix:///box")
	require(t, err)
	_, err = client.AddHost(ctx, "farm", "unix:///farm")
	require(t, err)
	_, err = client.AddWorkspace(ctx, "demo", "box")
	require(t, err)
	_, err = client.AddWorkspace(ctx, "other", "farm")
	require(t, err)
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
		return []byte(`{"sessions":[{"session_id":"session:1","label":"demo"}]}`), nil
	}}
	service := workspace.NewService(rex.NewClient(runner), &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), testsupport.PatientTimeout, client, workspace.Local{})

	entries, err := service.List(ctx, "")
	require(t, err)
	assert.Equal(t, []workspace.Entry{
		{Name: "demo", Host: "box", State: workspace.StateRunning, Endpoint: "unix:///box"},
		{Name: "other", Host: "farm", State: workspace.StateStopped, Endpoint: "unix:///farm"},
	}, entries)
}
