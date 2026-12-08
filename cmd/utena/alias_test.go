package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestRenamedCommands_TheOldNameWorksAndWarnsOnceOnStderr(t *testing.T) {
	t.Parallel()

	t.Run("agent run", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		code, stdout, stderr := runWith(t, w.runner(), &workspace.FakeFiles{}, longLimit, "agent", "run", "-w", "demo", "agent1")
		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "agent1\n", stdout)
		assert.Equal(t, "utena: agent run is now agent new\n", stderr)
	})
	t.Run("repo add", func(t *testing.T) {
		t.Parallel()
		utena, client := utenaClient(t)
		code, stdout, stderr := runRepoOn(client, "add", "api", "https://h/o/api.git")
		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "", stdout)
		assert.Equal(t, "utena: repo add is now repo new\n", stderr)
		assert.Equal(t, []string{"api"}, utena.RepoNames(t))
	})
	t.Run("host add", func(t *testing.T) {
		t.Parallel()
		utenaServer := startUtenaServer(t, nil)
		res := runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "add", "here", "unix:///x/r.sock")
		assert.Equal(t, 0, res.code, res.stderr.String())
		assert.Equal(t, "utena: host add is now host new\n", res.stderr.String())
		assert.Equal(t, []string{"here"}, utenaServer.names(t))
	})
}

func TestRenamedCommands_TheNewNameDoesNotWarn(t *testing.T) {
	t.Parallel()
	_, client := utenaClient(t)
	code, _, stderr := runRepoOn(client, "new", "api", "https://h/o/api.git")
	assert.Equal(t, 0, code)
	assert.Equal(t, "", stderr)
}

func TestRenamedCommands_TheOldNamesAreHiddenFromHelp(t *testing.T) {
	t.Parallel()
	for group, names := range map[string][2]string{"agent": {"run", "new"}, "host": {"add", "new"}, "repo": {"add", "new"}} {
		code, stdout, stderr := runWithEnv(t, envWith(t, nil), group, "--help")
		require.Equal(t, 0, code, stderr)
		assert.Contains(t, stdout, "  "+names[1]+" ", group)
		assert.NotContains(t, stdout, "  "+names[0]+" ", group)
	}
}

func TestRenamedFlags_TheOldFlagsAreHiddenFromHelp(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ sub, old string }{
		"send": {"send", "--for"},
		"wait": {"wait", "--for"},
		"park": {"park", "--then"},
	}
	for name, tc := range tests {
		code, stdout, stderr := runWithEnv(t, envWith(t, nil), "agent", tc.sub, "--help")
		require.Equal(t, 0, code, name+": "+stderr)
		assert.NotContains(t, stdout, tc.old, name)
	}
	for _, sub := range []string{"send", "wait"} {
		_, stdout, _ := runWithEnv(t, envWith(t, nil), "agent", sub, "--help")
		assert.Contains(t, stdout, "--timeout", sub)
	}
}

func TestAgentSendWait_ForIsAHiddenAliasOfTimeout(t *testing.T) {
	t.Parallel()
	tw := newTimeoutWorld("working", appClaude, nil)
	code, stdout, stderr := tw.run(t, "wait", subArgs("wait", "--for", "300ms", "--stuck", "0")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "timeout\nmsg: no end of turn within 300ms\n", stdout)
	assert.Equal(t, "utena: --for is now --timeout\n", stderr)

	tw = newTimeoutWorld("working", appClaude, nil)
	code, _, stderr = tw.run(t, "send", subArgs("send", "--for", "300ms", "--stuck", "0")...)
	assert.Equal(t, 5, code, stderr)
	assert.Equal(t, "utena: --for is now --timeout\n", stderr)
}

func TestAgentSendWait_ForAndTimeoutTogetherOrAZeroForExitTwo(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--for", "1s", "--timeout", "1s"}, {"--for", "0"}, {"--for", "-1s"}} {
		tw := newTimeoutWorld("idle", appClaude, nil)
		code, stdout, stderr := tw.run(t, "wait", subArgs("wait", args...)...)
		assert.Equal(t, 2, code, "%v: %s", args, stderr)
		assert.Empty(t, stdout)
	}
}

func TestAgentPark_ThenIsAHiddenAliasOfThePositionalPrompt(t *testing.T) {
	t.Parallel()
	pw := newParkWorld(t)
	pw.exits(false)

	code, stdout, stderr, runner := pw.run("agent", "park", "-w", "ws", "c1", "--then", "wake up", "--", "--ready")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "c1\n", stdout)
	assert.Contains(t, stderr, "utena: agent park --then is now the positional PROMPT\n")
	runs := scriptRuns(runner)
	require.Len(t, runs, 1)
	assert.Equal(t, "wake up", runs[0][len(runs[0])-1])
}

func TestAgentPark_APromptGivenTwiceOrNotAtAllExitsTwo(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"both":    {"agent", "park", "-w", "ws", "c1", "go", "--then", "go", "--", "--ready"},
		"neither": {"agent", "park", "-w", "ws", "c1", "--", "--ready"},
	} {
		pw := newParkWorld(t)
		code, _, _, runner := pw.run(args...)
		assert.Equal(t, 2, code, name)
		assert.Empty(t, scriptRuns(runner), name)
	}
}
