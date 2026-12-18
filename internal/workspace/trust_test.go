package workspace_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/workspace"
)

const sampleFile = "{\n" +
	"  \"numStartups\": 1,\n" +
	"  \"someFloat\": 2.4981807500000004,\n" +
	"  \"projects\": {\n" +
	"    \"/Users/x/other\": {\n" +
	"      \"allowedTools\": [],\n" +
	"      \"hasTrustDialogAccepted\": false,\n" +
	"      \"lastCost\": 0.0123456789012345\n" +
	"    },\n" +
	"    \"/Users/x/trusted\": {\n" +
	"      \"hasTrustDialogAccepted\": true\n" +
	"    }\n" +
	"  }\n" +
	"}\n"

type trustEnv struct {
	t    *testing.T
	root string
	home string
	path string
}

func newTrustEnv(t *testing.T, contents string) *trustEnv {
	t.Helper()
	if _, err := exec.LookPath("perl"); err != nil {
		t.Fatalf("perl is required: %v", err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &trustEnv{t: t, root: root, home: filepath.Join(root, "home"), path: os.Getenv("PATH")}
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		t.Fatal(err)
	}
	if contents != "" {
		e.write(contents)
	}
	return e
}

func (e *trustEnv) file() string { return filepath.Join(e.home, ".claude.json") }

func (e *trustEnv) write(contents string) {
	e.t.Helper()
	if err := os.WriteFile(e.file(), []byte(contents), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *trustEnv) read() string {
	e.t.Helper()
	data, err := os.ReadFile(e.file())
	if err != nil {
		e.t.Fatal(err)
	}
	return string(data)
}

func (e *trustEnv) utena() string {
	e.t.Helper()
	dir := filepath.Join(e.home, "utena")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *trustEnv) run() int {
	e.t.Helper()
	return e.runWithPath(e.path)
}

func (e *trustEnv) runWithPath(path string) int {
	e.t.Helper()
	return e.runWith(path, "", nil)
}

// runWith runs the script for workspace ws (none when empty) with extra environment variables.
func (e *trustEnv) runWith(path, ws string, env []string) int {
	e.t.Helper()
	if !strings.HasPrefix(e.home, e.root) || !strings.HasPrefix(e.root, os.TempDir()) && !strings.HasPrefix(e.root, "/private"+os.TempDir()) {
		e.t.Fatalf("HOME %q is not inside the test's temporary directory", e.home)
	}
	cmd := exec.Command("/bin/sh", "-c", workspace.TrustScript, "sh", workspace.TrustProgram, ws)
	cmd.Env = append([]string{"HOME=" + e.home, "PATH=" + path}, env...)
	err := cmd.Run()
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	e.t.Fatal(err)
	return -1
}

func equal[T any](t *testing.T, want, got T, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %v, got %v %v", want, got, msg)
	}
}

func lines(s string) []string { return strings.Split(s, "\n") }

func TestTrustScript_AddsOneRecordAndKeepsEveryOtherLine(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	dir := e.utena()
	equal(t, 0, e.run())

	old, got := lines(sampleFile), lines(e.read())
	inserted := []string{
		"    \"" + dir + "\": {",
		"      \"hasTrustDialogAccepted\": true",
		"    },",
	}
	k := 3
	equal(t, "  \"projects\": {", old[k])
	want := append(append(append([]string{}, old[:k+1]...), inserted...), old[k+1:]...)
	equal(t, want, got)
	if !strings.Contains(e.read(), "2.4981807500000004") || !strings.Contains(e.read(), "0.0123456789012345") {
		t.Error("a number was rewritten")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(e.read()), &parsed); err != nil {
		t.Fatal(err)
	}
}

func TestTrustScript_KeepsTheFileMode(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	e.utena()
	if err := os.Chmod(e.file(), 0o640); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, e.run())
	info, err := os.Stat(e.file())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, os.FileMode(0o640), info.Mode().Perm())
}

func TestTrustScript_AlreadyTrueLeavesBytesAndMtime(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "")
	dir := e.utena()
	e.write(strings.Replace(sampleFile, "/Users/x/trusted", dir, 1))
	past := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(e.file(), past, past); err != nil {
		t.Fatal(err)
	}
	before := e.read()
	equal(t, 0, e.run())
	equal(t, before, e.read())
	info, err := os.Stat(e.file())
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Errorf("mtime changed: %v", info.ModTime())
	}
}

func TestTrustScript_FalseBecomesTrueWithOtherFieldsKept(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "")
	dir := e.utena()
	e.write(strings.Replace(sampleFile, "/Users/x/other", dir, 1))
	equal(t, 0, e.run())
	want := strings.Replace(strings.Replace(sampleFile, "/Users/x/other", dir, 1), "\"hasTrustDialogAccepted\": false", "\"hasTrustDialogAccepted\": true", 1)
	equal(t, want, e.read())
}

func TestTrustScript_RecordWithoutTheFieldGetsItAndOtherFalsesStay(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "")
	dir := e.utena()
	body := strings.Replace(sampleFile, "      \"allowedTools\": [],\n      \"hasTrustDialogAccepted\": false,\n", "      \"allowedTools\": [],\n", 1)
	body = strings.Replace(body, "/Users/x/other", dir, 1)
	other := strings.Replace(body, "  }\n}\n", "    ,\n    \"/Users/x/falsy\": {\n      \"hasTrustDialogAccepted\": false\n    }\n  }\n}\n", 1)
	e.write(other)
	equal(t, 0, e.run())
	got := e.read()
	if !strings.Contains(got, "\""+dir+"\": {\n      \"hasTrustDialogAccepted\": true,\n      \"allowedTools\": []") {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(got, "\"/Users/x/falsy\": {\n      \"hasTrustDialogAccepted\": false\n    }") {
		t.Errorf("another false record changed: %q", got)
	}
}

func TestTrustScript_EmptyRecordGetsTheField(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "")
	dir := e.utena()
	e.write("{\n  \"projects\": {\n    \"" + dir + "\": {},\n    \"/Users/x/falsy\": {\n      \"hasTrustDialogAccepted\": false\n    }\n  }\n}\n")
	equal(t, 0, e.run())
	equal(t, "{\n  \"projects\": {\n    \""+dir+"\": {\n      \"hasTrustDialogAccepted\": true\n    },\n    \"/Users/x/falsy\": {\n      \"hasTrustDialogAccepted\": false\n    }\n  }\n}\n", e.read())
}

func TestTrustScript_EmptyProjectsWorks(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "{\n  \"numStartups\": 1,\n  \"projects\": {}\n}\n")
	dir := e.utena()
	equal(t, 0, e.run())
	equal(t, "{\n  \"numStartups\": 1,\n  \"projects\": {\n    \""+dir+"\": {\n      \"hasTrustDialogAccepted\": true\n    }\n  }\n}\n", e.read())
}

func TestTrustScript_UnexpectedShapesLeaveTheFileUnchanged(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"no projects key": "{\n  \"numStartups\": 1\n}\n",
		"junk":            "this is not json",
		"minified":        "{\"projects\":{\"/Users/x/a\":{\"hasTrustDialogAccepted\":true}}}",
		"not an object":   "{\n  \"projects\": {\n    \"DIR\": null\n  }\n}\n",
		"projects a list": "{\n  \"projects\": []\n}\n",
	} {
		e := newTrustEnv(t, "")
		dir := e.utena()
		e.write(strings.ReplaceAll(body, "DIR", dir))
		before := e.read()
		equal(t, 21, e.run(), name)
		equal(t, before, e.read(), name)
	}
}

func TestTrustScript_MissingFileIsExit20AndIsNotCreated(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, "")
	e.utena()
	equal(t, 20, e.run())
	if _, err := os.Stat(e.file()); !os.IsNotExist(err) {
		t.Errorf("file was created: %v", err)
	}
}

func TestTrustScript_UnwritableFolderIsExit22WithNothingLeft(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	e.utena()
	if err := os.Chmod(e.home, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(e.home, 0o700) })
	code := e.run()
	if err := os.Chmod(e.home, 0o700); err != nil {
		t.Fatal(err)
	}
	equal(t, 22, code)
	equal(t, sampleFile, e.read())
	entries, err := os.ReadDir(e.home)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "utena.") {
			t.Errorf("temp file left: %s", entry.Name())
		}
	}
}

func TestTrustScript_MissingUtenaFolderIsExit8(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	equal(t, 8, e.run())
	equal(t, sampleFile, e.read())
}

func TestTrustScript_NoPerlIsExit24(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	e.utena()
	equal(t, 24, e.runWithPath(t.TempDir()))
	equal(t, sampleFile, e.read())
}

func TestTrustScript_KeyIsTheResolvedPath(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	real := filepath.Join(e.root, "elsewhere")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(e.home, "utena")); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, e.run())
	if !strings.Contains(e.read(), "\""+real+"\": {") || strings.Contains(e.read(), e.home+"/utena\"") {
		t.Errorf("got %q", e.read())
	}
}

func TestTrustScript_AWriterRewritingBetweenRunsNeverLosesEitherChange(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	const runs = 25
	for i := range runs {
		e.utena()
		code := e.run()
		if code != 0 && code != 23 {
			t.Fatalf("run %d: exit %d", i, code)
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(e.read()), &parsed); err != nil {
			t.Fatalf("run %d: not valid json: %v", i, err)
		}
		if code == 0 {
			projects := parsed["projects"].(map[string]any)
			record, _ := projects[filepath.Join(e.home, "utena")].(map[string]any)
			if record["hasTrustDialogAccepted"] != true {
				t.Fatalf("run %d: record lost", i)
			}
		}
		if i > 0 {
			equal[any](t, float64(i), parsed["writerCount"], "the writer's change survived")
		}
		parsed["writerCount"] = float64(i + 1)
		delete(parsed["projects"].(map[string]any), filepath.Join(e.home, "utena"))
		data, err := json.MarshalIndent(parsed, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		tmp := e.file() + ".writer"
		if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, e.file()); err != nil {
			t.Fatal(err)
		}
	}
}

// checkout makes a folder in workspace ws the way workspace checkout does: a .git file.
func (e *trustEnv) checkout(ws, name string) string {
	e.t.Helper()
	dir := filepath.Join(e.utena(), "workspaces", ws, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /x\n"), 0o600); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *trustEnv) trusted(dir string) bool {
	e.t.Helper()
	var parsed struct {
		Projects map[string]struct {
			Trusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(e.read()), &parsed); err != nil {
		e.t.Fatal(err)
	}
	return parsed.Projects[dir].Trusted
}

func TestTrustScript_TrustsEachCheckoutOfTheWorkspaceOnly(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	a, b, other := e.checkout("ws", "repo-a"), e.checkout("ws", "repo-b"), e.checkout("elsewhere", "repo-c")
	if err := os.MkdirAll(filepath.Join(e.utena(), "workspaces", "ws", "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, e.runWith(e.path, "ws", nil))
	equal(t, true, e.trusted(a))
	equal(t, true, e.trusted(b))
	equal(t, true, e.trusted(e.utena()))
	equal(t, true, e.trusted(filepath.Join(e.utena(), "workspaces", "ws")))
	equal(t, false, e.trusted(other))
	equal(t, false, e.trusted(filepath.Join(e.utena(), "workspaces", "ws", "docs")))
	before := e.read()
	equal(t, 0, e.runWith(e.path, "ws", nil))
	equal(t, before, e.read())
}

func TestTrustScript_TrustsTheWorkspaceRootWithoutCheckoutsAndNotAMissingOne(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	root := filepath.Join(e.utena(), "workspaces", "empty")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, e.runWith(e.path, "empty", nil))
	equal(t, true, e.trusted(root))
	equal(t, 0, e.runWith(e.path, "missing", nil))
	equal(t, false, e.trusted(filepath.Join(e.utena(), "workspaces", "missing")))
}

func TestTrustScript_ClaudeConfigDirHoldsTheFile(t *testing.T) {
	t.Parallel()

	e := newTrustEnv(t, sampleFile)
	a := e.checkout("ws", "repo-a")
	cfg := filepath.Join(e.root, "cfg")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, ".claude.json"), []byte(sampleFile), 0o600); err != nil {
		t.Fatal(err)
	}
	equal(t, 0, e.runWith(e.path, "ws", []string{"CLAUDE_CONFIG_DIR=" + cfg}))
	equal(t, sampleFile, e.read())
	data, err := os.ReadFile(filepath.Join(cfg, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\""+a+"\": {") || !strings.Contains(string(data), "\""+filepath.Join(e.utena(), "workspaces", "ws")+"\": {") {
		t.Errorf("got %q", data)
	}
}
