package workspace_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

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

func scriptFor(kind string) (string, []string, []string) {
	if kind == "launch" {
		script, args := workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", checkoutOpts())
		return script, args, []string{"--session-id", "conv-1", "--model", "m", "--x", "--", "start"}
	}
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", checkoutOpts())
	return script, args, []string{"--model", "m", "--x", "--resume", "conv-1"}
}

// The checkouts' settings, their directories and the env vars are in the workspace's settings file (settings.sh),
// so claude gets none of them on its command line or in its environment.
func TestClaudeScripts_StartInTheRootWithPlainArguments(t *testing.T) {
	t.Parallel()
	cases := map[string]func(f checkoutFixture){
		"no checkout": func(checkoutFixture) {},
		"worktrees beside docs, a dot folder and a user-made clone": func(f checkoutFixture) {
			f.dir("demo", "docs")
			f.dir("demo", ".utena")
			f.clone("demo", "mine")
			f.worktree("demo", "api", "api")
		},
		"two worktrees": func(f checkoutFixture) {
			f.worktree("demo", "web", "web")
			f.worktree("demo", "api", "api")
		},
	}
	for name, setup := range cases {
		for _, kind := range []string{"launch", "resume"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				e := newWrapperEnv(t, "run 0\n", "0\n")
				setup(e.fixture())
				script, args, rest := scriptFor(kind)

				assert.Equal(t, 0, e.run(script, args))

				assert.Equal(t, rest, e.claudeArgs(1))
				assert.Contains(t, e.log(), "env   \n", "no env var is set by the launch")
				assert.Equal(t, []string{e.ws}, e.cwds())
			})
		}
	}
}

func TestClaudeScripts_TheFallbackAndAWakeAreAsPlain(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 1\nrun 0\n", "0\n")
	e.fixture().worktree("demo", "api", "api")
	script, args, _ := scriptFor("resume")

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{"--model", "m", "--x", "--resume", "conv-1"}, e.claudeArgs(1))
	assert.Equal(t, []string{"--model", "m", "--x", "--session-id", "conv-1"}, e.claudeArgs(2))

	e = newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	e.fixture().worktree("demo", "api", "api")
	script, args, _ = scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{e.ws, e.ws}, e.cwds())
	assert.NoFileExists(t, e.request())
	assert.Equal(t, []string{"--model", "m", "--x", "--resume", "conv-1", "--", "wake it"}, e.claudeArgs(2))
}
