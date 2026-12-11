package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

var tokenLine = regexp.MustCompile("(?m)^export UTENA_AGENT_TOKEN='([0-9a-f]+)'$")

// addTokenModes registers a case for a server that logs a wrong agent token and for one that refuses it.
// Grants are pinned to log: what is tested is the token, not a grant.
func addTokenModes(name string, run func(t *testing.T, e *env, enforce bool)) {
	for _, mode := range []string{"log", "enforce"} {
		casesMu.Lock()
		cases = append(cases, testCase{
			name:     name + " [" + mode + "]",
			settings: testsupport.Settings{Permissions: "log", AgentTokens: mode},
			run:      func(t *testing.T, e *env) { run(t, e, mode == "enforce") },
		})
		casesMu.Unlock()
	}
}

// agentOn makes agent name with session id in workspace ws on the seeded host.
func agentOn(t *testing.T, e *env, ws, name, session string) {
	t.Helper()
	var host model.Host
	require.NoError(t, e.Server.DB.Gorm().Where("name = ?", hostName).First(&host).Error)
	var w model.Workspace
	if err := e.Server.DB.Gorm().Where("name = ?", ws).First(&w).Error; err != nil {
		w = model.Workspace{Name: ws, HostID: host.ID}
		require.NoError(t, e.Server.DB.Gorm().Create(&w).Error)
	}
	require.NoError(t, e.Server.DB.Gorm().Create(&model.Agent{WorkspaceID: w.ID, Name: name, Kind: "claude", SessionID: session}).Error)
}

// hookToken runs the Claude Code SessionStart hook for session as the harness would and returns the token it wrote.
func hookToken(t *testing.T, e *env, session string) (string, Result) {
	t.Helper()
	file := filepath.Join(e.tmp, fmt.Sprintf("claude-env-%s-%d", session, e.hooks))
	e.hooks++
	e.Env("CLAUDE_ENV_FILE", file)
	defer delete(e.extra, "CLAUDE_ENV_FILE")
	res := e.RunIn(`{"session_id":"`+session+`","hook_event_name":"SessionStart","source":"startup"}`, "hook", "session-start")
	require.Equal(t, 0, res.Code, "a hook never fails: %s", res.Stderr)
	text, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return "", res
	}
	require.NoError(t, err)
	m := tokenLine.FindStringSubmatch(string(text))
	require.NotNil(t, m, "the env file is %q", text)
	return m[1], res
}

// as runs work ls as agent ws.name with token (none when empty).
func as(e *env, ws, name, token string) Result {
	e.Env("UTENA_WORKSPACE", ws)
	e.Env("UTENA_AGENT", name)
	if token != "" {
		e.Env("UTENA_AGENT_TOKEN", token)
	} else {
		delete(e.extra, "UTENA_AGENT_TOKEN")
	}
	defer func() {
		delete(e.extra, "UTENA_WORKSPACE")
		delete(e.extra, "UTENA_AGENT")
		delete(e.extra, "UTENA_AGENT_TOKEN")
	}()
	return e.Run("work", "ls")
}

func init() {
	addTokenModes("agent token: the hook gives an agent a token it never typed, and a call carries it, until the agent is removed", func(t *testing.T, e *env, enforce bool) {
		agentOn(t, e, "ws1", "a", "sess-a")
		agentOn(t, e, "ws1", "b", "sess-b")

		tokenA, res := hookToken(t, e, "sess-a")
		require.NotEmpty(t, tokenA, res.Stderr)
		tokenB, _ := hookToken(t, e, "sess-b")
		require.NotEmpty(t, tokenB)

		assert.Equal(t, 0, as(e, "ws1", "a", tokenA).Code, "its own token")
		assert.NotContains(t, e.Log.String(), "agent token")

		for name, token := range map[string]string{"none": "", "another agent's": tokenB, "forged": strings.Repeat("0", 64)} {
			res := as(e, "ws1", "a", token)
			if enforce {
				assert.Equal(t, 4, res.Code, name)
				assert.Contains(t, res.Stderr, "agent ws1.a: token missing or wrong", name)
			} else {
				assert.Equal(t, 0, res.Code, "%s: %s", name, res.Stderr)
			}
		}
		if enforce {
			assert.Contains(t, e.Log.String(), "agent ws1.a: token missing or wrong")
		} else {
			assert.Contains(t, e.Log.String(), "agent token")
			assert.Contains(t, e.Log.String(), "agent=ws1.a")
			assert.Contains(t, e.Log.String(), "outcome=missing")
			assert.Contains(t, e.Log.String(), "outcome=wrong")
		}

		person := e.Run("work", "ls")
		assert.Equal(t, 0, person.Code, "no header behaves as before: %s", person.Stderr)

		require.NoError(t, e.client().RemoveAgent(context.Background(), "ws1", "a"))
		gone, hookRes := hookToken(t, e, "sess-a")
		assert.Empty(t, gone)
		assert.Contains(t, hookRes.Stderr, "utena: hook: session sess-a is not an agent's")
		assert.NotEqual(t, 0, as(e, "ws1", "a", tokenA).Code, "the removed agent's token is no use")
	})

	addTokenModes("agent token: recording a new session makes the old token fail", func(t *testing.T, e *env, enforce bool) {
		agentOn(t, e, "ws1", "a", "sess-1")
		old, _ := hookToken(t, e, "sess-1")
		require.NotEmpty(t, old)
		require.Equal(t, 0, as(e, "ws1", "a", old).Code)

		require.NoError(t, e.client().RecordAgentSession(context.Background(), "ws1", "a", "sess-2"))

		res := as(e, "ws1", "a", old)
		if enforce {
			assert.Equal(t, 4, res.Code)
		} else {
			assert.Equal(t, 0, res.Code)
			assert.Contains(t, e.Log.String(), "outcome=wrong")
		}
		fresh, _ := hookToken(t, e, "sess-2")
		assert.Equal(t, 0, as(e, "ws1", "a", fresh).Code)
	})

	add("agent token: a hook for a session no agent holds writes nothing and exits 0", func(t *testing.T, e *env) {
		token, res := hookToken(t, e, "nobody")

		assert.Empty(t, token)
		assert.Equal(t, "utena: hook: session nobody is not an agent's\n", res.Stderr)
	})

	add("agent token: hook token prints the token for OpenCode's plugin", func(t *testing.T, e *env) {
		agentOn(t, e, "ws1", "a", "ses_x")

		res := e.Run("hook", "token", "ses_x")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Regexp(t, "^[0-9a-f]{64}\n$", res.Stdout)
	})
}

func (e *env) client() *api.Client {
	return api.NewClient(e.Server.URL, e.Server.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
}
