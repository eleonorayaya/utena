package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

var nonAlnum = regexp.MustCompile("[^A-Za-z0-9]")

// projects is Claude's projects folder of the wrapper env's HOME (the default CLAUDE_CONFIG_DIR).
func (e *wrapperEnv) projects() string { return filepath.Join(e.home, ".claude", "projects") }

// folder is the folder Claude keeps the conversations of a directory in.
func (e *wrapperEnv) folder(dir string) string {
	return filepath.Join(e.projects(), nonAlnum.ReplaceAllString(dir, "-"))
}

func (e *wrapperEnv) conversation(dir, id, text string) string {
	e.t.Helper()
	folder := e.folder(dir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		e.t.Fatal(err)
	}
	path := filepath.Join(folder, id+".jsonl")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMoveProgram_AResumeMovesAConversationStartedInACheckoutToTheRootsFolder(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\nrun 0\n", "0\n")
	api := e.fixture().worktree("demo", "api", "api")
	from := e.conversation(api, "conv-1", "old")
	sub := filepath.Join(e.folder(api), "conv-1")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, e.run(script, args))

	to := filepath.Join(e.folder(e.ws), "conv-1.jsonl")
	assert.Equal(t, "old", fileText(t, to))
	assert.NoFileExists(t, from)
	assert.DirExists(t, filepath.Join(e.folder(e.ws), "conv-1"))
	assert.NoDirExists(t, sub)

	assert.Equal(t, 0, e.run(script, args), "a second resume changes nothing")
	assert.Equal(t, "old", fileText(t, to))
}

func TestMoveProgram_AFirstLaunchMovesNothing(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	api := e.fixture().worktree("demo", "api", "api")
	from := e.conversation(api, "conv-1", "old")
	script, args := workspace.Claude{}.Launch("demo", "impl", "start", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, e.run(script, args))

	assert.FileExists(t, from)
	assert.NoDirExists(t, e.folder(e.ws))
}

func TestMoveProgram_NeverOverwritesAndFindsTheFileInTheSecondCheckout(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\nrun 0\n", "0\n")
	f := e.fixture()
	api := f.worktree("demo", "api", "api")
	f.worktree("demo", "web", "web")
	atRoot := e.conversation(e.ws, "conv-1", "root's")
	inAPI := e.conversation(api, "conv-1", "api's")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, "root's", fileText(t, atRoot))
	assert.Equal(t, "api's", fileText(t, inAPI), "both files stay when the destination exists")

	other := newWrapperEnv(t, "run 0\n", "0\n")
	f = other.fixture()
	f.worktree("demo", "api", "api")
	web := f.worktree("demo", "web", "web")
	moved := other.conversation(web, "conv-1", "web's")
	script, args = workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, other.run(script, args))

	assert.NoFileExists(t, moved)
	assert.Equal(t, "web's", fileText(t, filepath.Join(other.folder(other.ws), "conv-1.jsonl")))
}

func TestMoveProgram_ACheckoutNameWithADotAnUnderscoreAndALetterOutsideAsciiIsFound(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	odd := e.fixture().worktree("demo", "my.repo_é", "odd")
	e.conversation(odd, "conv-1", "odd's")
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, e.run(script, args))

	assert.Equal(t, "odd's", fileText(t, filepath.Join(e.folder(e.ws), "conv-1.jsonl")))
}

func TestMoveProgram_ARunWithNothingToMoveOrNoPerlChangesNothingAndStillResumes(t *testing.T) {
	t.Parallel()
	e := newWrapperEnv(t, "run 0\n", "0\n")
	api := e.fixture().worktree("demo", "api", "api")
	from := e.conversation(api, "conv-1", "old")
	e.noPerl = true
	script, args := workspace.Claude{}.Resume("demo", "impl", "conv-1", workspace.LaunchOptions{})

	assert.Equal(t, 0, e.run(script, args))

	assert.FileExists(t, from)
	assert.Contains(t, e.claudeArgs(1), "--resume")

	e = newWrapperEnv(t, "run 0\n", "0\n")
	assert.Equal(t, 0, e.run(script, args), "no projects folder, no checkout")
	assert.NoDirExists(t, e.projects())
}

func TestMoveProgram_TheEmbeddedFileRunsOnItsOwnWithNoCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out, err := exec.Command("perl", "-e", workspace.MoveProgram, dir, "conv-1", dir).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	assert.Empty(t, string(out))
}
