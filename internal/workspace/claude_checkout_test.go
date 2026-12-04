package workspace_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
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

// launched is what the stub claude was given, split into the parts the tests compare.
type launched struct {
	settings map[string]any
	dirs     []string
	rest     []string
}

func (e *wrapperEnv) launched(n int) launched {
	e.t.Helper()
	args := e.claudeArgs(n)
	var out launched
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--settings" && i+1 < len(args):
			if out.settings != nil {
				e.t.Fatalf("more than one --settings in %v", args)
			}
			if err := json.Unmarshal([]byte(args[i+1]), &out.settings); err != nil {
				e.t.Fatalf("--settings %q: %v", args[i+1], err)
			}
			i++
		case args[i] == "--add-dir" && i+1 < len(args):
			out.dirs = append(out.dirs, args[i+1])
			i++
		default:
			out.rest = append(out.rest, args[i])
		}
	}
	sort.Strings(out.dirs)
	return out
}

func (f checkoutFixture) settings(dir, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func scriptFor(kind string) (string, []string, []string) {
	if kind == "launch" {
		script, args := workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", checkoutOpts())
		return script, args, []string{"--session-id", "conv-1", "--model", "m", "--x", "--", "start"}
	}
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", checkoutOpts())
	return script, args, []string{"--model", "m", "--x", "--resume", "conv-1"}
}

func TestClaudeScripts_StartInTheRootWithOneSettingsAndOneAddDirPerCheckout(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		setup func(f checkoutFixture) []string
	}{
		"no checkout": {func(checkoutFixture) []string { return nil }},
		"one worktree": {func(f checkoutFixture) []string {
			return []string{f.worktree("demo", "api", "api")}
		}},
		"worktrees beside docs, a dot folder and a user-made clone": {func(f checkoutFixture) []string {
			f.dir("demo", "docs")
			f.dir("demo", ".utena")
			f.clone("demo", "mine")
			return []string{f.worktree("demo", "api", "api")}
		}},
		"two worktrees": {func(f checkoutFixture) []string {
			return []string{f.worktree("demo", "web", "web"), f.worktree("demo", "api", "api")}
		}},
		"three worktrees": {func(f checkoutFixture) []string {
			return []string{f.worktree("demo", "a", "a"), f.worktree("demo", "b", "b"), f.worktree("demo", "c", "c")}
		}},
	}
	for name, tc := range cases {
		for _, kind := range []string{"launch", "resume"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				e := newWrapperEnv(t, "run 0\n", "0\n")
				want := tc.setup(e.fixture())
				sort.Strings(want)
				script, args, rest := scriptFor(kind)

				assert.Equal(t, 0, e.run(script, args))

				got := e.launched(1)
				assert.Equal(t, map[string]any{"tui": "default"}, got.settings)
				assert.Equal(t, want, got.dirs)
				assert.Equal(t, rest, got.rest)
				assert.Equal(t, []string{e.ws}, e.cwds())
			})
		}
	}
}

func TestClaudeScripts_EveryCheckoutsSettingsReachClaudeAsOneValue(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	f := e.fixture()
	f.settings(f.worktree("demo", "api", "api"), `{"permissions":{"allow":["Bash(a)"]},"sandbox":{"excludedCommands":["docker *"]}}`)
	f.settings(f.worktree("demo", "web", "web"), `{"permissions":{"allow":["Bash(b)"]},"sandbox":{"excludedCommands":["git *"]}}`)
	script, args, _ := scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	got := e.launched(1)
	assert.Equal(t, []any{"Bash(a)", "Bash(b)"}, got.settings["permissions"].(map[string]any)["allow"])
	assert.Equal(t, []any{"docker *", "git *"}, got.settings["sandbox"].(map[string]any)["excludedCommands"])
	assert.Equal(t, "default", got.settings["tui"])
}

func TestClaudeScripts_ARelativeRulePathPointsAtItsOwnCheckout(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	f := e.fixture()
	api := f.worktree("demo", "api", "api")
	f.settings(api, `{"permissions":{"deny":["Read(./secret.txt)"]},"sandbox":{"filesystem":{"allowWrite":["./out"]}}}`)
	script, args, _ := scriptFor("resume")

	assert.Equal(t, 0, e.run(script, args))

	got := e.launched(1)
	assert.Equal(t, []any{"Read(/" + api + "/secret.txt)"}, got.settings["permissions"].(map[string]any)["deny"])
	assert.Equal(t, []any{api + "/out"}, got.settings["sandbox"].(map[string]any)["filesystem"].(map[string]any)["allowWrite"])
}

func TestClaudeScripts_ASettingsFileThatIsNotAnObjectIsReportedAndTheOthersApply(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	f := e.fixture()
	f.settings(f.worktree("demo", "api", "api"), "{,")
	f.settings(f.worktree("demo", "web", "web"), `{"permissions":{"allow":["Bash(b)"]}}`)
	script, args, _ := scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []any{"Bash(b)"}, e.launched(1).settings["permissions"].(map[string]any)["allow"])
}

func TestClaudeScripts_TheCheckoutsAreReadAgainAtTheFallbackAndAtAWake(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 1\nrun 0\n", "0\n")
	api := e.fixture().worktree("demo", "api", "api")
	script, args, _ := scriptFor("resume")

	assert.Equal(t, 0, e.run(script, args))

	for n := 1; n <= 2; n++ {
		got := e.launched(n)
		assert.Equal(t, []string{api}, got.dirs, "call %d", n)
		assert.Equal(t, map[string]any{"tui": "default"}, got.settings, "call %d", n)
	}
	assert.Contains(t, e.claudeArgs(1), "--resume")
	assert.Contains(t, e.claudeArgs(2), "--session-id")

	e = newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	f := e.fixture()
	api = f.worktree("demo", "api", "api")
	script, args, _ = scriptFor("launch")
	f.settings(api, `{"model":"late"}`)

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{api}, e.launched(2).dirs)
	assert.Equal(t, "late", e.launched(2).settings["model"])
}

func TestClaudeScripts_NoPerlGivesThePlainValueAndALine(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	api := e.fixture().worktree("demo", "api", "api")
	e.noPerl = true
	script, args, _ := scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	got := e.launched(1)
	assert.Equal(t, map[string]any{"tui": "default"}, got.settings)
	assert.Equal(t, []string{api}, got.dirs)
	assert.Contains(t, e.output, "the checkouts' settings are not applied")
}

func TestClaudeWrapper_AParkRequestIsFoundInTheRootAndTheWakeStartsThereToo(t *testing.T) {
	t.Parallel()
	for name, build := range wrapperScripts() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
			api := e.fixture().worktree("demo", "api", "api")
			script, args := build()

			assert.Equal(t, 0, e.run(script, args))

			assert.Equal(t, []string{e.ws, e.ws}, e.cwds())
			assert.NoFileExists(t, e.request())
			second := e.claudeArgs(2)
			assert.Equal(t, []string{"--add-dir", api}, second[2:4])
			assert.Equal(t, []string{"--resume", "conv-1", "--", "wake it"}, second[len(second)-4:])
		})
	}
}

func TestClaudeWrapper_AParkRequestFromAWorkspaceWithNoCheckoutAddsNothing(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "park 143\nrun 0\n", "0\n")
	script, args, _ := scriptFor("launch")

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, []string{e.ws, e.ws}, e.cwds())
	assert.NoFileExists(t, e.request())
	assert.NotContains(t, e.claudeArgs(2), "--add-dir")
}
