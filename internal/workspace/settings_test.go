package workspace_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

// settingsEnv is a host: a HOME with the workspace ws in it.
type settingsEnv struct {
	t    *testing.T
	home string
	ws   string
	dir  string
}

func newSettingsEnv(t *testing.T) *settingsEnv {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	e := &settingsEnv{t: t, home: filepath.Join(root, "home"), ws: "w1"}
	e.dir = filepath.Join(e.home, "utena", "workspaces", e.ws)
	require(t, os.MkdirAll(filepath.Join(e.dir, "docs"), 0o700))
	return e
}

// checkout makes a folder with a .git file (what workspace checkout makes) and these settings (none when empty).
func (e *settingsEnv) checkout(name, settings string) string {
	e.t.Helper()
	dir := filepath.Join(e.dir, name)
	writeSettings(e.t, dir, settings)
	require(e.t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /nowhere\n"), 0o600))
	return dir
}

func (e *settingsEnv) file() string { return filepath.Join(e.dir, ".claude", "settings.json") }

func (e *settingsEnv) run(path string) int {
	e.t.Helper()
	cmd := exec.Command("/bin/sh", "-c", workspace.SettingsScript, "sh", workspace.MergeProgram, e.ws, workspace.SettingsFixed())
	cmd.Env = []string{"HOME=" + e.home, "PATH=" + path}
	err := cmd.Run()
	if err == nil {
		return 0
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		e.t.Fatal(err)
	}
	return exitErr.ExitCode()
}

func (e *settingsEnv) read() map[string]any {
	e.t.Helper()
	data, err := os.ReadFile(e.file())
	require(e.t, err)
	var got map[string]any
	require(e.t, json.Unmarshal(data, &got))
	return got
}

func TestSettingsScript_WritesTheFixedPartTheCheckoutsAndTheirDirectories(t *testing.T) {
	t.Parallel()
	e := newSettingsEnv(t)
	a := e.checkout("aa", `{"permissions":{"allow":["Bash(ls)"]},"env":{"X":"1","DISABLE_TELEMETRY":"0"}}`)
	b := e.checkout("bb", "")
	require(t, os.MkdirAll(filepath.Join(e.dir, "docs", "sub"), 0o700))
	require(t, os.MkdirAll(filepath.Join(e.dir, "clone", ".git"), 0o700))

	if got := e.run(os.Getenv("PATH")); got != 0 {
		t.Fatalf("exit %d", got)
	}

	got := e.read()
	assert.Equal(t, map[string]any{
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":     "1",
		"DISABLE_TELEMETRY":                            "1",
		"CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD": "1",
		"X": "1",
	}, got["env"])
	assert.Equal(t, []string{a, b}, listOf(t, at(t, got, "permissions", "additionalDirectories")), "checkouts only, not docs or a clone")
	assert.Equal(t, []string{"Bash(ls)"}, listOf(t, at(t, got, "permissions", "allow")))
	assert.Equal(t, []any{utenaHook}, at(t, got, "hooks", "SessionStart"))
	assert.Equal(t, "default", got["tui"])
	entries, err := os.ReadDir(filepath.Dir(e.file()))
	require(t, err)
	assert.Len(t, entries, 1, "no temporary file is left")
}

func TestSettingsScript_ReplacesTheFileAndLeavesItWhenTheMergeFails(t *testing.T) {
	t.Parallel()
	e := newSettingsEnv(t)
	require(t, os.MkdirAll(filepath.Dir(e.file()), 0o700))
	require(t, os.WriteFile(e.file(), []byte(`{"old":true}`), 0o600))
	e.checkout("aa", `{"permissions":{"allow":["Bash(ls)"]}}`)

	if got := e.run(os.Getenv("PATH")); got != 0 {
		t.Fatalf("exit %d", got)
	}
	assert.NotContains(t, e.read(), "old")

	// A path with no perl: the file is as the last run left it.
	before, err := os.ReadFile(e.file())
	require(t, err)
	empty := t.TempDir()
	for _, tool := range []string{"sh", "mkdir", "mv", "rm"} {
		path, err := exec.LookPath(tool)
		require(t, err)
		require(t, os.Symlink(path, filepath.Join(empty, tool)))
	}
	assert.Equal(t, 24, e.run(empty))
	after, err := os.ReadFile(e.file())
	require(t, err)
	assert.Equal(t, before, after)
}

func TestSettingsScript_UnknownWorkspaceExits8AndWritesNothing(t *testing.T) {
	t.Parallel()
	e := newSettingsEnv(t)
	require(t, os.RemoveAll(filepath.Join(e.dir, "docs")))
	assert.Equal(t, 8, e.run(os.Getenv("PATH")))
	assert.NoFileExists(t, e.file())
}
