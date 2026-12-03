package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/work"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type claimsWorld struct {
	*projectWorld
	wsHost   string
	srcCalls atomic.Int32
	src      workSource
}

func newClaimsWorld(t *testing.T, own, wsHost string) *claimsWorld {
	t.Helper()
	p := newProjectWorld(t, own)
	_, err := p.client.AddWorkspace(context.Background(), "demo", wsHost)
	require.NoError(t, err)
	c := &claimsWorld{projectWorld: p, wsHost: wsHost}
	c.work.Timeout = "60s"
	c.src = func() (*work.Client, error) {
		c.srcCalls.Add(1)
		return buildWorkClient(p.shim.Path(), c.work, []string{"PATH=" + os.Getenv("PATH")})
	}
	return c
}

func (c *claimsWorld) configPath() string {
	path, ok := c.env.lookup("UTENA_CONFIG")
	require.True(c.t, ok)
	return path
}

func (c *claimsWorld) setWork(section map[string]any) {
	c.t.Helper()
	data, err := os.ReadFile(c.configPath())
	require.NoError(c.t, err)
	var cfg map[string]any
	require.NoError(c.t, json.Unmarshal(data, &cfg))
	cfg["work"] = section
	data, err = json.Marshal(cfg)
	require.NoError(c.t, err)
	require.NoError(c.t, os.WriteFile(c.configPath(), data, 0o600))
}

func (c *claimsWorld) configure() {
	c.t.Helper()
	c.setWork(map[string]any{"dir": c.work.Dir, "shared_dir": c.work.SharedDir, "port": c.work.Port, "timeout": c.work.Timeout})
}

func (c *claimsWorld) prepare() {
	c.t.Helper()
	c.configure()
	require.NoError(c.t, os.MkdirAll(filepath.Join(c.work.Dir, ".beads"), 0o700))
	require.NoError(c.t, os.WriteFile(filepath.Join(c.work.Dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
}

func (c *claimsWorld) missingBd() {
	c.src = func() (*work.Client, error) {
		c.srcCalls.Add(1)
		return nil, fmt.Errorf("find bd: %w", exec.ErrNotFound)
	}
}

func (c *claimsWorld) services(runner *rex.FakeRunner, limit time.Duration) services {
	client := rex.NewClient(runner)
	return services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), limit, c.client, testLocal()), rex: client, record: c.client, work: c.src}
}

func (c *claimsWorld) run(runner *rex.FakeRunner, args ...string) (int, string, string) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return c.runCtx(ctx, runner, args...)
}

func (c *claimsWorld) runCtx(ctx context.Context, runner *rex.FakeRunner, args ...string) (int, string, string) {
	c.t.Helper()
	var stdout, stderr bytes.Buffer
	code := runWithEnvironment(ctx, args, &stdout, &stderr, c.services(runner, longLimit), c.env)
	return code, stdout.String(), stderr.String()
}

func (c *claimsWorld) callsOf(sub string) [][]string {
	var out [][]string
	for _, a := range c.args() {
		if len(a) > 4 && a[4] == sub {
			out = append(out, a)
		}
	}
	return out
}

func heldItem(id, assignee string, labels ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	return fmt.Sprintf(`{"id":%q,"status":"in_progress","assignee":%q,"labels":[%s]}`, id, assignee, strings.Join(quoted, ","))
}

func briefList(items ...string) string { return "[" + strings.Join(items, ",") + "]" }

func (c *claimsWorld) listCall(extra ...string) []string {
	args := append(c.pre("owner"), "list")
	args = append(args, extra...)
	return append(args, "--json", "--limit", "0", "--brief", "--readonly")
}

func (c *claimsWorld) inProgressCall() []string { return c.listCall("--status", "in_progress") }

func (c *claimsWorld) heldByCall(who string) []string {
	return c.listCall("--status", "in_progress", "--assignee", who)
}

func (c *claimsWorld) unclaim(who, id string) []string { return c.call(who, "unclaim", id) }

func (c *claimsWorld) agentNamesIn(ws string) []string {
	list, err := c.client.ListAgents(context.Background(), ws)
	require.NoError(c.t, err)
	out := []string{}
	for _, a := range list {
		out = append(out, a.Name)
	}
	return out
}
