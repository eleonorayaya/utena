package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func screenWorld(state string) (*world, *workspace.FakeFiles, string) {
	w := newWorld()
	w.blocks = blocksOf("shell", "block:sh", "a1", "block:a1")
	w.screen = "Allow bash? (y/n)\n"
	switch state {
	case "blocked":
		w.statuses["block:a1"] = statusReply(recordJSON("", "blocked", "permission", "Allow bash?"))
	case "none":
		w.statuses["block:a1"] = statusReply()
	default:
		w.statuses["block:a1"] = statusReply(recordJSON("", state, "", ""))
	}
	return w, nil, state
}

func TestAgentLog_PrintsTheScreenAndTypesNothing(t *testing.T) {
	t.Parallel()
	for _, kind := range agentKinds {
		w, _, _ := screenWorld("idle")
		files := recordFiles(map[string]string{"a1": recordOf(kind)})

		code, stdout, stderr, runner := runLifecycle(t, w, files, "agent", "log", "demo.a1")

		assert.Equal(t, 0, code, kind+": "+stderr)
		assert.Equal(t, "Allow bash? (y/n)\n", stdout, kind)
		assert.Empty(t, stderr, kind)
		assert.Empty(t, w.sent(), kind)
		assert.Len(t, callsOf(runner, "capture"), 1, kind)
	}
}

func TestAgentLog_ReachesRexThroughTheWorkspacesHost(t *testing.T) {
	t.Parallel()
	w, _, _ := screenWorld("idle")
	files := recordFiles(map[string]string{"a1": recordOf("claude")})

	code, _, stderr, runner := runLifecycleRemote(t, w, files, "agent", "log", "demo.a1")

	require.Equal(t, 0, code, stderr)
	for _, call := range runner.Calls() {
		assert.Equal(t, []string{"-S", "unix:///x/r.sock"}, call[1:3], call)
	}
}

func TestAgentLogAndAnswer_FailuresExitWithTheirCodes(t *testing.T) {
	t.Parallel()
	for _, sub := range [][]string{{"agent", "log", "demo.zz"}, {"agent", "answer", "demo.zz", "yes\n"}} {
		w, _, _ := screenWorld("blocked")
		code, stdout, stderr, runner := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), sub...)
		assert.Equal(t, 3, code, sub)
		assert.Empty(t, stdout)
		assert.Equal(t, "utena: records: zz is not an agent of demo\n", stderr, sub)
		assert.Empty(t, callsOf(runner, "capture"), sub)
		assert.Empty(t, w.sent(), sub)

	}
	for _, sub := range [][]string{{"agent", "log", "demo.a1"}, {"agent", "answer", "demo.a1", "yes\n"}} {
		w := newWorld() // the pane is not running
		code, _, stderr, _ := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), sub...)
		assert.Equal(t, 3, code, sub)
		assert.Equal(t, "utena: panes: a1 is not running\n", stderr, sub)
		assert.Empty(t, w.sent(), sub)
	}
}

func TestAgentAnswer_TypesTheTextExactlyOnlyWhileBlocked(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"claude"} {
		w, _, _ := screenWorld("blocked")
		files := recordFiles(map[string]string{"a1": recordOf(kind)})

		code, stdout, stderr, _ := runLifecycle(t, w, files, "agent", "answer", "demo.a1", "  yes\n")

		assert.Equal(t, 0, code, kind+": "+stderr)
		assert.Empty(t, stdout, kind)
		assert.Equal(t, []string{"send:  yes\n"}, w.sent(), kind)
	}
}

func TestAgentAnswer_RefusesAnAgentThatIsNotBlockedWithExitOne(t *testing.T) {
	t.Parallel()
	tests := map[string]string{"idle": "idle", "working": "working", "done": "done", "error": "error", "none": "unknown"}
	for state, shown := range tests {
		for _, kind := range []string{"claude"} {
			w, _, _ := screenWorld(state)
			files := recordFiles(map[string]string{"a1": recordOf(kind)})

			code, stdout, stderr, _ := runLifecycle(t, w, files, "agent", "answer", "demo.a1", "yes\n")

			assert.Equal(t, 1, code, state+" "+kind)
			assert.Empty(t, stdout)
			assert.Equal(t, "utena: answer: a1 is not blocked (it is "+shown+"); nothing was typed\n", stderr, state+" "+kind)
			assert.Empty(t, w.sent(), state+" "+kind)
		}
	}
}

func TestAgentLogAndAnswer_BadCommandLinesExitTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()
	tests := [][]string{
		{"agent", "log"},
		{"agent", "log", "demo"},
		{"agent", "log", "Bad.a1"},
		{"agent", "log", "demo.a1", "extra"},
		{"agent", "log", "demo.a1", "--json"},
		{"agent", "answer"},
		{"agent", "answer", "demo.a1"},
		{"agent", "answer", "demo.a1", ""},
		{"agent", "answer", "demo.a1", "a", "b"},
		{"agent", "answer", "demo", "yes"},
		{"agent", "answer", "demo.Bad", "yes"},
	}
	for _, args := range tests {
		w, _, _ := screenWorld("blocked")
		code, stdout, stderr, runner := runLifecycle(t, w, recordFiles(map[string]string{"a1": recordOf("claude")}), args...)
		assert.Equal(t, 2, code, "%q: %s", args, stderr)
		assert.Empty(t, stdout, args)
		assert.NotEmpty(t, stderr, args)
		assert.Empty(t, runner.Calls(), args)
	}
}

func TestPane_IsAStubThatExitsTwoNamingTheReplacement(t *testing.T) {
	t.Parallel()
	want := "utena: pane was removed; read an agent's screen with agent log WS.NAME and answer a blocked agent with agent answer WS.NAME TEXT\n"
	for _, args := range [][]string{
		{"pane"},
		{"pane", "capture", "-w", "demo", "-b", "a1"},
		{"pane", "send", "-w", "demo", "-S", "h", "-b", "a1", "yes"},
		{"pane", "run", "-w", "demo", "--label", "x", "--", "sh"},
		{"pane", "ls", "--json"},
		{"pane", "rm", "--help"},
	} {
		runner := &rex.FakeRunner{}
		code, stdout, stderr := runApp(t.Context(), testEnv(), runner, &workspace.FakeFiles{}, args...)

		assert.Equal(t, 2, code, args)
		assert.Empty(t, stdout, args)
		assert.Equal(t, want, stderr, args)
		assert.Empty(t, runner.Calls(), args)
	}
}

func TestPane_IsHiddenFromHelp(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runWithEnv(t, envWith(t, nil), "--help")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "  pane ")
	assert.Contains(t, stdout, "agent")
}

// An OpenCode agent reports no Rex status: its blocked state is a pending permission or question
// on its own server.
func openCodeAnswer(t *testing.T, set func(o *fakeOpenCode), text string) (*ocFollow, int, string, string) {
	t.Helper()
	f := newOCFollow(t)
	f.w.status = statusReply()
	f.oc.set(set)
	code, stdout, stderr := f.cli("answer", "demo.a1", text)
	return f, code, stdout, stderr
}

func TestAgentAnswerOpenCode_TypesTheTextOnlyWhileItsServerSaysBlocked(t *testing.T) {
	t.Parallel()
	asks := map[string]func(o *fakeOpenCode){
		"permission": func(o *fakeOpenCode) {
			o.sessions = `[{"id":"` + rootSession + `"}]`
			o.status = busyStatus(rootSession)
			o.permissions = `[{"id":"per_1","sessionID":"` + rootSession + `","permission":"bash","patterns":["uname"]}]`
		},
		"question": func(o *fakeOpenCode) {
			o.sessions = `[{"id":"` + rootSession + `"}]`
			o.questions = `[{"id":"que_1","sessionID":"` + rootSession + `","questions":[{"header":"Which?"}]}]`
		},
	}
	for name, set := range asks {
		f, code, stdout, stderr := openCodeAnswer(t, set, "  yes\n")
		assert.Equal(t, 0, code, name+": "+stderr)
		assert.Empty(t, stdout, name)
		assert.Equal(t, []string{"send:  yes\n"}, f.w.sent(), name)
		f.noStatusOrCaptureRead()
	}
}

func TestAgentAnswerOpenCode_RefusesAnAgentThatIsNotBlockedAndTypesNothing(t *testing.T) {
	t.Parallel()
	tests := map[string]func(o *fakeOpenCode){
		"idle": func(o *fakeOpenCode) {},
		"working": func(o *fakeOpenCode) {
			o.sessions = `[{"id":"` + rootSession + `"}]`
			o.status = busyStatus(rootSession)
		},
	}
	for state, set := range tests {
		f, code, stdout, stderr := openCodeAnswer(t, set, "yes\n")
		assert.Equal(t, 1, code, state)
		assert.Empty(t, stdout, state)
		assert.Equal(t, "utena: answer: a1 is not blocked (it is "+state+"); nothing was typed\n", stderr, state)
		assert.Empty(t, f.w.sent(), state)
		f.noStatusOrCaptureRead()
	}
}
