package workspace_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

const settingsJSON = `{"tui":"default"}`

func (e *wrapperEnv) fixture() checkoutFixture { return checkoutFixture{t: e.t, home: e.home} }

func (e *wrapperEnv) cwds() []string {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.dir, "cwd"))
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (e *wrapperEnv) claudeArgs(n int) []string {
	e.t.Helper()
	var args []string
	in := false
	for _, line := range strings.Split(e.log(), "\n") {
		switch {
		case strings.HasPrefix(line, "claude "):
			in = line == "claude "+string(rune('0'+n))
		case in && strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			args = append(args, line[1:len(line)-1])
		case strings.HasPrefix(line, "utena ") || strings.HasPrefix(line, "sleep "):
			in = false
		}
	}
	return args
}

func checkoutOpts() workspace.LaunchOptions {
	return workspace.LaunchOptions{Model: "m", Args: []string{"--x"}}
}

func TestClaudeScripts_StartInTheOneLinkedCheckoutAndAddTheRoot(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		setup    func(f checkoutFixture)
		checkout string
	}{
		"no checkout":  {func(checkoutFixture) {}, ""},
		"one worktree": {func(f checkoutFixture) { f.worktree("demo", "api", "api") }, "api"},
		"one worktree beside docs and a dot folder": {func(f checkoutFixture) {
			f.dir("demo", "docs")
			f.dir("demo", ".utena")
			f.worktree("demo", "api", "api")
		}, "api"},
		"two worktrees": {func(f checkoutFixture) {
			f.worktree("demo", "api", "api")
			f.worktree("demo", "web", "web")
		}, ""},
		"a user-made clone only": {func(f checkoutFixture) { f.clone("demo", "mine") }, ""},
		"a worktree beside a user-made clone": {func(f checkoutFixture) {
			f.clone("demo", "mine")
			f.worktree("demo", "api", "api")
		}, "api"},
	}
	for name, tc := range cases {
		for _, kind := range []string{"launch", "resume"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				e := newWrapperEnv(t, "run 0\n", "0\n")
				tc.setup(e.fixture())
				var script string
				var args, want []string
				root := e.ws
				flag := []string{}
				if tc.checkout != "" {
					flag = []string{"--add-dir", root}
				}
				if kind == "launch" {
					script, args = workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", checkoutOpts())
					want = append(append([]string{"--settings", settingsJSON}, flag...), "--session-id", "conv-1", "--model", "m", "--x", "--", "start")
				} else {
					script, args = workspace.Claude{}.Resume("demo", "impl", "conv-1", checkoutOpts())
					want = append(append([]string{"--settings", settingsJSON, "--model", "m", "--x"}, flag...), "--resume", "conv-1")
				}

				assert.Equal(t, 0, e.run(script, args))

				assert.Equal(t, want, e.claudeArgs(1))
				wantCwd := root
				if tc.checkout != "" {
					wantCwd = filepath.Join(root, tc.checkout)
				}
				assert.Equal(t, []string{wantCwd}, e.cwds())
			})
		}
	}
}

func TestClaudeResumeScript_TheFallbackSessionAlsoAddsTheRoot(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 1\nrun 0\n", "0\n")
	e.fixture().worktree("demo", "api", "api")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", checkoutOpts())

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{"--settings", settingsJSON, "--model", "m", "--x", "--add-dir", e.ws, "--resume", "conv-1"}, e.claudeArgs(1))
	assert.Equal(t, []string{"--settings", settingsJSON, "--model", "m", "--x", "--add-dir", e.ws, "--session-id", "conv-1"}, e.claudeArgs(2))
}

func TestClaudeWrapper_AParkRequestIsFoundInTheRootFromACheckoutAndTheWakeKeepsTheRoot(t *testing.T) {
	t.Parallel()
	for name, build := range wrapperScripts() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
			checkout := e.fixture().worktree("demo", "api", "api")
			script, args := build()

			assert.Equal(t, 0, e.run(script, args))

			assert.Equal(t, []string{checkout, checkout}, e.cwds())
			assert.NoFileExists(t, e.request())
			second := e.claudeArgs(2)
			i := indexOf(second, "--add-dir")
			if i < 0 {
				t.Fatalf("no --add-dir in %v", second)
			}
			assert.Equal(t, []string{"--add-dir", e.ws, "--resume", "conv-1", "--", "wake it"}, second[i:])
		})
	}
}

func TestClaudeWrapper_AParkRequestFromARootWorkspaceStillWorksAndAddsNothing(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	script, args := workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", checkoutOpts())

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{e.ws, e.ws}, e.cwds())
	assert.NoFileExists(t, e.request())
	assert.NotContains(t, e.claudeArgs(2), "--add-dir")
}

func indexOf(list []string, item string) int {
	for i, v := range list {
		if v == item {
			return i
		}
	}
	return -1
}
