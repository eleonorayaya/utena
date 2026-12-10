package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type claimsWorld struct {
	*projectWorld
	wsHost string
}

func newClaimsWorld(t *testing.T, own, wsHost string) *claimsWorld {
	t.Helper()
	p := newProjectWorld(t, own)
	_, err := p.client.AddWorkspace(context.Background(), "demo", wsHost)
	require.NoError(t, err)
	return &claimsWorld{projectWorld: p, wsHost: wsHost}
}

const unreachableReply = "Error: failed to open database: Dolt server unreachable at 127.0.0.1:34567: dial tcp 127.0.0.1:34567: connect: connection refused"

func (c *claimsWorld) doltDown() { c.shim.Reply("", unreachableReply, 1) }

func (c *claimsWorld) services(runner *rex.FakeRunner, limit time.Duration) services {
	client := rex.NewClient(runner)
	return services{workspace: workspace.NewService(client, &workspace.FakeFiles{}, workspace.FixedSuffix("t0"), limit, c.client, testLocal()), rex: client, utena: c.client}
}

func (c *claimsWorld) run(runner *rex.FakeRunner, args ...string) (int, string, string) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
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

// openCall is the full list of the items that are not closed, which agent rm reads for the goals it leads.
func (c *claimsWorld) openCall() []string {
	return append(c.pre("owner"), "list", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--json", "--limit", "0", "--readonly")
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
