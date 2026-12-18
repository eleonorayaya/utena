package workspace_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/execfile"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	stubClaude = `#!/bin/sh
n=$(cat "$T/claude.n" 2>/dev/null || echo 0)
n=$((n+1))
echo "$n" >"$T/claude.n"
pwd -P >>"$T/cwd"
{
	echo "claude $n"
	echo "env $CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC $DISABLE_TELEMETRY $CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD"
	for a in "$@"; do printf '[%s]\n' "$a"; done
} >>"$T/log"
line=$(sed -n "${n}p" "$T/claude.plan")
set -- $line
case $1 in
park) printf '%s\n' 'a' 'b c' 'wake it' >"$HOME/utena/workspaces/demo/.utena/park/impl" ;;
esac
exit "$2"
`
	stubUtena = `#!/bin/sh
n=$(cat "$T/utena.n" 2>/dev/null || echo 0)
n=$((n+1))
echo "$n" >"$T/utena.n"
{
	echo "utena $n"
	for a in "$@"; do printf '[%s]\n' "$a"; done
} >>"$T/log"
exit "$(sed -n "${n}p" "$T/utena.plan")"
`
	stubSleep = `#!/bin/sh
echo "sleep $1" >>"$T/log"
`
)

type wrapperEnv struct {
	t    *testing.T
	dir  string
	home string
	ws   string
	// noPerl puts a perl that always fails first on the script's PATH; output is what the last run printed.
	noPerl bool
	output string
}

func newWrapperEnv(t *testing.T, claudePlan, utenaPlan string) *wrapperEnv {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &wrapperEnv{t: t, dir: dir, home: filepath.Join(dir, "home")}
	e.ws = filepath.Join(e.home, "utena", "workspaces", "demo")
	if err := os.MkdirAll(filepath.Join(e.ws, ".utena", "park"), 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"claude": stubClaude, "utena": stubUtena, "sleep": stubSleep} {
		if err := execfile.Write(filepath.Join(bin, name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "claude.plan"), []byte(claudePlan), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "utena.plan"), []byte(utenaPlan), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *wrapperEnv) request() string { return filepath.Join(e.ws, ".utena", "park", "impl") }

func (e *wrapperEnv) run(script string, args []string) int {
	e.t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	if e.noPerl {
		if err := execfile.Write(filepath.Join(e.dir, "bin", "perl"), []byte("#!/bin/sh\nexit 127\n")); err != nil {
			e.t.Fatal(err)
		}
	}
	cmd.Env = []string{"HOME=" + e.home, "T=" + e.dir, "PATH=" + filepath.Join(e.dir, "bin") + ":/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	e.output = string(out)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		e.t.Logf("output: %s", out)
		return 0
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	}
	e.t.Fatalf("sh: %v: %s", err, out)
	return -1
}

func (e *wrapperEnv) log() string {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.dir, "log"))
	if err != nil {
		return ""
	}
	return string(data)
}

func wrapperScripts() map[string]func() (string, []string) {
	opts := workspace.LaunchOptions{Model: "m"}
	return map[string]func() (string, []string){
		"launch": func() (string, []string) { return workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", opts) },
		"resume": func() (string, []string) { return workspace.Claude{}.Resume("demo", "impl", "conv-1", opts) },
	}
}

func TestClaudeWrapper_WithNoRequestItRunsClaudeOnceAndExitsWithItsCode(t *testing.T) {
	t.Parallel()
	for name, build := range wrapperScripts() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newWrapperEnv(t, "run 0\n", "0\n")
			script, args := build()

			code := e.run(script, args)

			assert.Equal(t, 0, code)
			assert.Equal(t, 1, strings.Count(e.log(), "claude "))
			assert.NotContains(t, strings.ReplaceAll(e.log(), "utena hook session-start", ""), "utena ", "no utena call but the hook claude is given")
		})
	}
}

func TestClaudeWrapper_ClaudeFailingWithNoRequestIsTodaysBehaviour(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 7\nrun 5\n", "0\n")
	script, args := workspace.Claude{}.Launch("demo", "impl", "", "conv-1", workspace.LaunchOptions{})

	code := e.run(script, args)

	assert.Equal(t, 7, code)
	assert.Equal(t, 1, strings.Count(e.log(), "claude "))
}

func TestClaudeResumeWrapper_AFailedResumeWithNoRequestFallsBackToANewSession(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 1\nrun 0\n", "0\n")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	code := e.run(script, args)

	assert.Equal(t, 0, code)
	assert.Equal(t, 2, strings.Count(e.log(), "claude "))
	assert.Contains(t, e.log(), "[--resume]")
	assert.Contains(t, e.log(), "[--session-id]")
}

func TestClaudeWrapper_ARequestWaitsForWatchThenResumesWithThePrompt(t *testing.T) {
	t.Parallel()
	for name, build := range wrapperScripts() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
			script, args := build()

			code := e.run(script, args)

			assert.Equal(t, 0, code)
			log := e.log()
			assert.Equal(t, 2, strings.Count(log, "claude "), "the fallback must not start a second claude before the wait: %s", log)
			assert.Contains(t, log, "utena 1\n[work]\n[watch]\n[--once]\n[a]\n[b c]\n")
			second := log[strings.Index(log, "claude 2"):]
			assert.Contains(t, second, "[--resume]\n[conv-1]")
			assert.Contains(t, second, "[--]\n[wake it]\n")
			assert.Less(t, strings.Index(log, "utena 1"), strings.Index(log, "claude 2"))
			assert.NoFileExists(t, e.request())
		})
	}
}

func TestClaudeWrapper_AWatchThatExitsFourOrFiveIsRetriedAfterAPause(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "4\n5\n0\n")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	code := e.run(script, args)

	assert.Equal(t, 0, code)
	log := e.log()
	assert.Equal(t, 3, utenaCalls(log))
	assert.Equal(t, 2, strings.Count(log, "sleep 30"))
	assert.Contains(t, log, "[wake it]")
	assert.NotContains(t, log, "park: work watch exited")
}

func TestClaudeWrapper_AWatchThatFailsResumesTheAgentWithTheFailureInThePrompt(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "2\n")
	script, args := workspace.Claude{}.Launch("demo", "impl", "", "conv-1", workspace.LaunchOptions{})

	code := e.run(script, args)

	assert.Equal(t, 0, code)
	assert.Contains(t, e.log(), "[park: work watch exited 2; the condition was not met. wake it]")
	assert.Equal(t, 2, strings.Count(e.log(), "claude "))
}

func TestClaudeWrapper_QuotesAndSpacesArriveAsSingleArgumentsWithoutEval(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})
	hostile := "it's \"q\" $(touch " + filepath.Join(e.dir, "pwned") + ") `x`"
	stub := strings.Replace(stubClaude, "'wake it'", "'it'\\''s \"q\" $(touch "+filepath.Join(e.dir, "pwned")+") `x`'", 1)
	if err := execfile.Write(filepath.Join(e.dir, "bin", "claude"), []byte(stub)); err != nil {
		t.Fatal(err)
	}

	code := e.run(script, args)

	assert.Equal(t, 0, code)
	assert.Contains(t, e.log(), "[--]\n["+hostile+"]\n")
	assert.Contains(t, e.log(), "[b c]\n")
	assert.NoFileExists(t, filepath.Join(e.dir, "pwned"))
}

func TestClaudeWrapper_AStaleRequestIsRemovedAtStart(t *testing.T) {
	t.Parallel()
	for name, build := range wrapperScripts() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newWrapperEnv(t, "run 0\n", "0\n")
			if err := os.WriteFile(e.request(), []byte("x\nold\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			script, args := build()

			code := e.run(script, args)

			assert.Equal(t, 0, code)
			assert.Equal(t, 1, strings.Count(e.log(), "claude "))
			assert.NotContains(t, strings.ReplaceAll(e.log(), "utena hook session-start", ""), "utena ", "no utena call but the hook claude is given")
			assert.NoFileExists(t, e.request())
		})
	}
}

func TestClaudeWrapper_AParkedAgentCanParkAgainAfterTheWake(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\npark 143\nrun 0\n", "0\n0\n")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	code := e.run(script, args)

	assert.Equal(t, 0, code)
	assert.Equal(t, 3, strings.Count(e.log(), "claude "))
	assert.Equal(t, 2, utenaCalls(e.log()))
}

func TestClaude_ScriptArgumentsAreWorkspaceNamePromptIDTheProgramsThenOptions(t *testing.T) {
	t.Parallel()

	_, launch := workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", workspace.LaunchOptions{Model: "m", Args: []string{"--verbose"}})
	_, resume := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{Model: "m", Args: []string{"--verbose"}})

	assert.Equal(t, []string{"demo", "impl", "start", "conv-1", workspace.MergeProgram, workspace.MoveProgram, "--model", "m", "--verbose"}, launch)
	assert.Equal(t, []string{"demo", "impl", "conv-1", workspace.MergeProgram, workspace.MoveProgram, "--model", "m", "--verbose"}, resume)
}

// utenaCalls counts the calls of the utena stub in a log, not the hook that is one of claude's arguments.
func utenaCalls(log string) int {
	return strings.Count(strings.ReplaceAll(log, "utena hook session-start", ""), "utena ")
}
