package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/record"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var seededHosts = [][2]string{
	{"sock", "unix:///x/r.sock"},
	{"h", "h"},
	{"host-a", "hostA"},
	{"host-b", "hostB"},
}

type recWorld struct {
	t      *testing.T
	rec    *testsupport.RecordServer
	client *api.Client
	env    environment
}

func newRecWorld(t *testing.T, ownHost string, workspaces ...string) *recWorld {
	t.Helper()
	rec := testsupport.NewRecordServer(t)
	client := newTestClient(rec.URL, 10*time.Second)
	ctx := context.Background()
	for _, h := range seededHosts {
		require.NoError(t, rec.DB.Gorm().Create(&record.Host{Name: h[0], Endpoint: h[1]}).Error)
	}
	for _, name := range workspaces {
		_, err := client.AddWorkspace(ctx, name, "host-a")
		require.NoError(t, err)
	}
	body := `{"client":{"server":"` + rec.URL + `"`
	if ownHost != "" {
		body += `,"host":"` + ownHost + `"`
	}
	body += "}}"
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return &recWorld{t: t, rec: rec, client: client, env: configEnv(path)}
}

func (r *recWorld) addAgent(ws, name, kind, id string) {
	r.t.Helper()
	req := api.CreateAgentRequest{Name: name, Kind: kind}
	if id != "" {
		req.ConversationID = &id
	}
	_, err := r.client.AddAgent(context.Background(), ws, req)
	require.NoError(r.t, err)
}

func (r *recWorld) seedFrom(ws string, files *workspace.FakeFiles) {
	r.t.Helper()
	for _, name := range files.Entries {
		kind, id := "", ""
		for _, line := range strings.Split(strings.TrimSpace(files.Contents[lifecycleStage+"/agents/"+name]), "\n") {
			if v, ok := strings.CutPrefix(line, "kind="); ok {
				kind = v
			}
			if v, ok := strings.CutPrefix(line, "id="); ok {
				id = v
			}
		}
		if kind != "claude" && kind != "opencode" || kind == "claude" && id == "" {
			continue
		}
		r.addAgent(ws, name, kind, id)
	}
}

func (r *recWorld) agentRows() []string {
	r.t.Helper()
	var rows []string
	require.NoError(r.t, r.rec.DB.Gorm().Raw("SELECT w.name || '/' || a.name || ':' || a.kind || ':' || coalesce(a.conversation_id, '<null>') || ':' || CAST(a.launch AS text) FROM agents a JOIN workspaces w ON w.id = a.workspace_id ORDER BY 1").Scan(&rows).Error)
	return rows
}

func (r *recWorld) workspaceRows() []string {
	r.t.Helper()
	var rows []string
	require.NoError(r.t, r.rec.DB.Gorm().Raw("SELECT w.name || '@' || h.name FROM workspaces w JOIN hosts h ON h.id = w.host_id ORDER BY 1").Scan(&rows).Error)
	return rows
}
