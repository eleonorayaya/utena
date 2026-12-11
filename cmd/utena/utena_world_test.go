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
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var seededHosts = [][2]string{
	{"sock", "unix:///x/r.sock"},
	{"h", "h"},
	{"host-a", "hostA"},
	{"host-b", "hostB"},
}

type utenaWorld struct {
	t      *testing.T
	utena  *testsupport.UtenaServer
	client *api.Client
	env    environment
}

// know makes each name a person the server has seen sign in.
func (w *utenaWorld) know(names ...string) {
	w.t.Helper()
	for _, n := range names {
		require.NoError(w.t, w.utena.DB.Gorm().Create(&model.Person{Name: n, FirstSeen: time.Now(), LastSeen: time.Now()}).Error)
	}
}

func newUtenaWorld(t *testing.T, ownHost string, workspaces ...string) *utenaWorld {
	t.Helper()
	return newUtenaWorldWork(t, ownHost, testsupport.WorkOptions{}, workspaces...)
}

func newUtenaWorldWork(t *testing.T, ownHost string, wo testsupport.WorkOptions, workspaces ...string) *utenaWorld {
	t.Helper()
	// The items here are made without the event grants a real create writes, so this pins log mode: the checks themselves are tested in internal/e2e, in both modes.
	utena := testsupport.NewUtenaServerOn(t, testsupport.Settings{Permissions: "log"}, testsupport.NewWorkWith(t, wo))
	client := newTestClient(utena.URL, testsupport.PatientTimeout)
	ctx := context.Background()
	for _, h := range seededHosts {
		require.NoError(t, utena.DB.Gorm().Create(&model.Host{Name: h[0], Endpoint: h[1]}).Error)
	}
	for _, name := range workspaces {
		host := "host-a"
		for _, seeded := range seededHosts {
			if seeded[0] == ownHost {
				host = ownHost
			}
		}
		_, err := client.AddWorkspace(ctx, name, host)
		require.NoError(t, err)
	}
	body := `{"client":{"server":"` + utena.URL + `"`
	if ownHost != "" {
		body += `,"host":"` + ownHost + `"`
	}
	body += "}}"
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return &utenaWorld{t: t, utena: utena, client: client, env: configEnv(path)}
}

// placeOn moves the workspace's row to a host, as if it had been created there.
func (r *utenaWorld) placeOn(ws, host string) {
	r.t.Helper()
	ctx := context.Background()
	require.NoError(r.t, r.client.RemoveWorkspace(ctx, ws))
	_, err := r.client.AddWorkspace(ctx, ws, host)
	require.NoError(r.t, err)
}

func (r *utenaWorld) addAgent(ws, name, kind, id string) {
	r.t.Helper()
	req := api.CreateAgentRequest{Name: name, Kind: kind}
	if id != "" {
		req.ConversationID = &id
	}
	_, err := r.client.AddAgent(context.Background(), ws, req)
	require.NoError(r.t, err)
}

func (r *utenaWorld) seedFrom(ws string, files *workspace.FakeFiles) {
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

func (r *utenaWorld) agentRows() []string {
	r.t.Helper()
	var rows []string
	require.NoError(r.t, r.utena.DB.Gorm().Raw("SELECT w.name || '/' || a.name || ':' || a.kind || ':' || coalesce(a.conversation_id, '<null>') || ':' || CAST(a.launch AS text) FROM agents a JOIN workspaces w ON w.id = a.workspace_id ORDER BY 1").Scan(&rows).Error)
	return rows
}

func (r *utenaWorld) workspaceRows() []string {
	r.t.Helper()
	var rows []string
	require.NoError(r.t, r.utena.DB.Gorm().Raw("SELECT w.name || '@' || h.name FROM workspaces w JOIN hosts h ON h.id = w.host_id ORDER BY 1").Scan(&rows).Error)
	return rows
}
