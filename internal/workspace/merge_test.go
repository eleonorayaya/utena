package workspace_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

// mergeEnv holds checkouts under one temporary root. Folder names are the checkout names.
type mergeEnv struct {
	t    *testing.T
	root string
	home string
}

func newMergeEnv(t *testing.T) *mergeEnv {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	return &mergeEnv{t: t, root: root, home: filepath.Join(root, "home")}
}

// writeSettings writes text as dir's .claude/settings.json (none when it is empty).
func writeSettings(t *testing.T, dir, text string) {
	t.Helper()
	require(t, os.MkdirAll(filepath.Join(dir, ".claude"), 0o700))
	if text != "" {
		require(t, os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(text), 0o600))
	}
}

// checkout makes the checkout name under the root with those settings and returns its path.
func (e *mergeEnv) checkout(name, settings string) string {
	e.t.Helper()
	dir := filepath.Join(e.root, name)
	writeSettings(e.t, dir, settings)
	return dir
}

// utenaHook is the entry merge.pl adds after every checkout's own SessionStart hooks.
var utenaHook = map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "utena hook session-start"}}}

// withoutUtenaHook is settings without utena's own SessionStart entry, so a test of something else need not
// repeat it. It fails the test when the entry is missing or not last.
func withoutUtenaHook(t testing.TB, settings map[string]any) map[string]any {
	t.Helper()
	hooks, _ := settings["hooks"].(map[string]any)
	start, _ := hooks["SessionStart"].([]any)
	if len(start) == 0 || !assert.ObjectsAreEqual(utenaHook, start[len(start)-1]) {
		t.Fatalf("utena's SessionStart hook is not the last one in %v", settings)
	}
	if len(start) > 1 {
		hooks["SessionStart"] = start[:len(start)-1]
	} else if delete(hooks, "SessionStart"); len(hooks) == 0 {
		delete(settings, "hooks")
	}
	return settings
}

// settingsFile is where merge.pl is told to write.
func (e *mergeEnv) settingsFile() string {
	return filepath.Join(e.root, "ws", ".claude", "settings.json")
}

// merge runs the embedded merge program and returns the decoded file without the fixed part (the env, utena's hook,
// the checkouts as additional directories and the rules that deny writing the file itself), and stderr.
func (e *mergeEnv) merge(dirs ...string) (map[string]any, string) {
	e.t.Helper()
	got, stderr := e.mergeRaw(dirs...)
	return e.withoutFixed(got, dirs), stderr
}

func (e *mergeEnv) withoutFixed(got map[string]any, dirs []string) map[string]any {
	e.t.Helper()
	got = withoutUtenaHook(e.t, got)
	delete(got, "env")
	perm, _ := got["permissions"].(map[string]any)
	sorted := slices.Sorted(slices.Values(dirs))
	if len(sorted) == 0 {
		sorted = []string{}
	}
	extra := listOf(e.t, perm["additionalDirectories"])
	assert.Equal(e.t, sorted, extra[len(extra)-len(sorted):], "every checkout is an additional directory, after the checkouts' own")
	if len(extra) == len(sorted) {
		delete(perm, "additionalDirectories")
	} else {
		perm["additionalDirectories"] = perm["additionalDirectories"].([]any)[:len(extra)-len(sorted)]
	}
	deny := listOf(e.t, perm["deny"])
	assert.Equal(e.t, "Edit(/"+e.settingsFile()+")", deny[len(deny)-1], "the file denies writing itself")
	if len(deny) == 1 {
		delete(perm, "deny")
	} else {
		perm["deny"] = perm["deny"].([]any)[:len(deny)-1]
	}
	if len(perm) == 0 {
		delete(got, "permissions")
	}
	filesystem := at(e.t, got, "sandbox", "filesystem").(map[string]any)
	denyWrite := listOf(e.t, filesystem["denyWrite"])
	assert.Equal(e.t, e.settingsFile(), denyWrite[len(denyWrite)-1], "the sandbox denies writing the file")
	if len(denyWrite) == 1 {
		delete(filesystem, "denyWrite")
	} else {
		filesystem["denyWrite"] = filesystem["denyWrite"].([]any)[:len(denyWrite)-1]
	}
	if len(filesystem) == 0 {
		delete(got["sandbox"].(map[string]any), "filesystem")
	}
	if len(got["sandbox"].(map[string]any)) == 0 {
		delete(got, "sandbox")
	}
	return got
}

// mergeRaw is merge with the file as the program wrote it.
func (e *mergeEnv) mergeRaw(dirs ...string) (map[string]any, string) {
	e.t.Helper()
	require(e.t, os.MkdirAll(filepath.Dir(e.settingsFile()), 0o700))
	cmd := exec.Command("perl", append([]string{"-e", workspace.MergeProgram, workspace.SettingsFixed(), e.settingsFile()}, dirs...)...)
	cmd.Env = append(os.Environ(), "HOME="+e.home)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		e.t.Fatalf("%v: %s", err, stderr.String())
	}
	assert.Empty(e.t, stdout.String(), "the program prints nothing")
	data, err := os.ReadFile(e.settingsFile())
	require(e.t, err)
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		e.t.Fatalf("%v: %s", err, data)
	}
	return got, stderr.String()
}

func listOf(t *testing.T, value any) []string {
	t.Helper()
	list, ok := value.([]any)
	if !ok {
		t.Fatalf("%v is not a list", value)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.(string))
	}
	return out
}

func at(t *testing.T, value any, path ...string) any {
	t.Helper()
	for _, key := range path {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("no object at %v", key)
		}
		value = object[key]
	}
	return value
}

func TestMergeProgram_UtenasSessionStartHookComesAfterTheCheckoutsOwn(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"mine"}]}]}}`)
	b := e.checkout("bb", "")

	got, stderr := e.mergeRaw(a, b)

	start := at(t, got, "hooks", "SessionStart").([]any)
	assert.Len(t, start, 2)
	assert.Equal(t, "mine", at(t, start[0], "hooks").([]any)[0].(map[string]any)["command"])
	assert.Equal(t, utenaHook, start[1])
	assert.Empty(t, stderr)

	alone, _ := e.mergeRaw()
	assert.Equal(t, []any{utenaHook}, at(t, alone, "hooks", "SessionStart"), "with no checkout too")
}

func TestMergeProgram_NoCheckoutIsJustTheTuiSetting(t *testing.T) {
	t.Parallel()
	got, stderr := newMergeEnv(t).merge()
	assert.Equal(t, map[string]any{"tui": "default"}, got)
	assert.Empty(t, stderr)
}

func TestMergeProgram_ListsAreUnionedAndNeverDropped(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"permissions":{"allow":["Bash(a)","Bash(shared)"],"deny":["Bash(da)"]},"sandbox":{"enabled":false,"excludedCommands":["docker *","shared *"],"network":{"allowedDomains":["a.example"]}}}`)
	b := e.checkout("bb", `{"permissions":{"allow":["Bash(shared)","Bash(b)"],"deny":["Bash(db)"]},"sandbox":{"enabled":true,"excludedCommands":["shared *","git *"],"network":{"allowedDomains":["b.example"]}}}`)

	got, stderr := e.merge(a, b)

	assert.Equal(t, []string{"docker *", "shared *", "git *"}, listOf(t, at(t, got, "sandbox", "excludedCommands")))
	assert.Equal(t, []string{"Bash(a)", "Bash(shared)", "Bash(b)"}, listOf(t, at(t, got, "permissions", "allow")))
	assert.Equal(t, []string{"Bash(da)", "Bash(db)"}, listOf(t, at(t, got, "permissions", "deny")))
	assert.Equal(t, []string{"a.example", "b.example"}, listOf(t, at(t, got, "sandbox", "network", "allowedDomains")))
	assert.Equal(t, true, at(t, got, "sandbox", "enabled"), "the three safety scalars are the only stricter-wins")
	assert.Equal(t, "utena: settings conflict on sandbox.enabled: aa has false, bb has true; using true (safety rule)\n", stderr)
}

func TestMergeProgram_ARelativePathInARuleBecomesTheCheckoutsAbsolutePath(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"permissions":{"deny":["Read(./secret.txt)","Bash(./run.sh)","Read(//etc/x)","Read(~/x)"],"allow":["Edit(./src/**)","Bash(touch ./f)"]},"sandbox":{"filesystem":{"allowWrite":["./out","."],"denyRead":["/etc/y","~/z"]}}}`)
	b := e.checkout("bb", `{"permissions":{"deny":["Read(./secret.txt)"]},"sandbox":{"filesystem":{"allowWrite":["./out"]}}}`)

	got, stderr := e.merge(a, b)

	assert.Equal(t, []string{
		"Read(/" + a + "/secret.txt)", "Bash(./run.sh)", "Read(//etc/x)", "Read(~/x)", "Read(/" + b + "/secret.txt)",
	}, listOf(t, at(t, got, "permissions", "deny")), "a Bash rule is a command, not a path; absolute and home paths stay")
	assert.Equal(t, []string{"Edit(/" + a + "/src/**)", "Bash(touch ./f)"}, listOf(t, at(t, got, "permissions", "allow")))
	assert.Equal(t, []string{a + "/out", a, b + "/out"}, listOf(t, at(t, got, "sandbox", "filesystem", "allowWrite")))
	assert.Equal(t, []string{"/etc/y", "~/z"}, listOf(t, at(t, got, "sandbox", "filesystem", "denyRead")))
	assert.Empty(t, stderr, "the same relative path in two checkouts is not a conflict")
}

func TestMergeProgram_TheProjectDirectoryVariableIsTheCheckoutsOwn(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/h.sh ${CLAUDE_PROJECT_DIR} $CLAUDE_PROJECT_DIRX"}]}]}}`)
	b := e.checkout("bb", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo $CLAUDE_PROJECT_DIR"}]}]}}`)

	got, _ := e.merge(a, b)

	groups := at(t, got, "hooks", "SessionStart").([]any)
	if len(groups) != 2 {
		t.Fatalf("groups %v", groups)
	}
	assert.Equal(t, `"`+a+`"/h.sh `+a+` $CLAUDE_PROJECT_DIRX`, at(t, groups[0], "hooks").([]any)[0].(map[string]any)["command"])
	assert.Equal(t, "echo "+b, at(t, groups[1], "hooks").([]any)[0].(map[string]any)["command"])
}

func TestMergeProgram_ConflictsPickTheFirstCheckoutExceptThreeSafetyKeys(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"model":"one","tui":"fullscreen","permissions":{"defaultMode":"bypassPermissions","disableBypassPermissionsMode":"allow"},"sandbox":{"enabled":false}}`)
	b := e.checkout("bb", `{"model":"two","permissions":{"defaultMode":"default","disableBypassPermissionsMode":"disable"},"sandbox":{"enabled":true}}`)

	got, stderr := e.merge(b, a)

	assert.Equal(t, "default", at(t, got, "tui"))
	assert.Equal(t, "one", at(t, got, "model"))
	assert.Equal(t, "default", at(t, got, "permissions", "defaultMode"))
	assert.Equal(t, "disable", at(t, got, "permissions", "disableBypassPermissionsMode"))
	assert.Equal(t, true, at(t, got, "sandbox", "enabled"))
	assert.Equal(t, `utena: settings conflict on model: aa has "one", bb has "two"; using "one" (first checkout's)
utena: settings conflict on permissions.defaultMode: aa has "bypassPermissions", bb has "default"; using "default" (safety rule)
utena: settings conflict on permissions.disableBypassPermissionsMode: aa has "allow", bb has "disable"; using "disable" (safety rule)
utena: settings conflict on sandbox.enabled: aa has false, bb has true; using true (safety rule)
`, stderr)
}

func TestMergeProgram_ALoneWeakSettingIsKept(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"permissions":{"defaultMode":"bypassPermissions"},"sandbox":{"enabled":false}}`)
	b := e.checkout("bb", `{}`)

	got, stderr := e.merge(a, b)

	assert.Equal(t, "bypassPermissions", at(t, got, "permissions", "defaultMode"))
	assert.Equal(t, false, at(t, got, "sandbox", "enabled"))
	assert.Empty(t, stderr)
}

func TestMergeProgram_TheOrderOfTheArgumentsDoesNotMatter(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"model":"one","permissions":{"allow":["Bash(a)"]}}`)
	b := e.checkout("bb", `{"model":"two","permissions":{"allow":["Bash(b)"]}}`)

	forward, _ := e.merge(a, b)
	backward, _ := e.merge(b, a)

	assert.Equal(t, forward, backward)
	assert.Equal(t, "one", at(t, forward, "model"))
}

func TestMergeProgram_AnUnusableFileIsSkippedWithALineAndTheOthersApply(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", "{,")
	b := e.checkout("bb", `{"permissions":{"allow":["Bash(b)"]}}`)
	none := e.checkout("cc", "")

	got, stderr := e.merge(a, b, none)

	assert.Equal(t, []string{"Bash(b)"}, listOf(t, at(t, got, "permissions", "allow")))
	assert.Equal(t, "utena: "+a+"/.claude/settings.json is not applied (not a JSON object)\n", stderr)
}

func TestMergeProgram_EveryRewrittenFormIsMadeAbsoluteForEachRuleKindAndFilesystemList(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"permissions":{"allow":["Write(./w)"],"deny":["MultiEdit(./m)"],"ask":["NotebookEdit(./n.ipynb)","Edit(./e)","Read(./r)"]},"sandbox":{"filesystem":{"allowWrite":["./aw"],"denyWrite":["./dw"],"allowRead":["./ar"],"denyRead":["./dr"]}}}`)

	got, stderr := e.merge(a)

	assert.Equal(t, []string{"Write(/" + a + "/w)"}, listOf(t, at(t, got, "permissions", "allow")))
	assert.Equal(t, []string{"MultiEdit(/" + a + "/m)"}, listOf(t, at(t, got, "permissions", "deny")))
	assert.Equal(t, []string{"NotebookEdit(/" + a + "/n.ipynb)", "Edit(/" + a + "/e)", "Read(/" + a + "/r)"}, listOf(t, at(t, got, "permissions", "ask")))
	for key, want := range map[string]string{"allowWrite": "aw", "denyWrite": "dw", "allowRead": "ar", "denyRead": "dr"} {
		assert.Equal(t, []string{a + "/" + want}, listOf(t, at(t, got, "sandbox", "filesystem", key)), key)
	}
	assert.Empty(t, stderr)
}

func TestMergeProgram_OnlyALeadingDotSlashIsRewrittenEveryOtherFormStaysAsWritten(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	rules := []string{
		"Read(secrets/**)", "Read(*.env)", "Read(**/.env)", "Read(/secrets/**)", "Read(//abs/x)", "Read(~/x)",
		"Read(../up)", "Read(.env)", "Read(.)", "Bash(./run.sh)", "WebFetch(domain:example.com)", "Read",
	}
	paths := []string{"out", "/abs/out", "~/out", "../up", ".hidden", "*.tmp", "**/cache", "a/./b"}
	a := e.checkout("aa", `{"permissions":{"deny":["`+strings.Join(rules, `","`)+`"]},"sandbox":{"filesystem":{"allowWrite":["`+strings.Join(paths, `","`)+`"]}}}`)

	got, _ := e.merge(a)

	assert.Equal(t, rules, listOf(t, at(t, got, "permissions", "deny")), "these still resolve against the root")
	assert.Equal(t, paths, listOf(t, at(t, got, "sandbox", "filesystem", "allowWrite")), "these still resolve against the root")
}

func TestMergeProgram_EveryListKindIsUnionedAcrossTwoCheckouts(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"permissions":{"allow":["A1"],"deny":["D1"],"ask":["K1"],"additionalDirectories":["/x/1"]},"sandbox":{"excludedCommands":["c1"],"network":{"allowedDomains":["d1"]},"filesystem":{"allowWrite":["/w/1"],"denyWrite":["/dw/1"],"allowRead":["/r/1"],"denyRead":["/dr/1"]}},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"s1"}]}],"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"p1"}]}]}}`)
	b := e.checkout("bb", `{"permissions":{"allow":["A2"],"deny":["D2"],"ask":["K2"],"additionalDirectories":["/x/2"]},"sandbox":{"excludedCommands":["c2"],"network":{"allowedDomains":["d2"]},"filesystem":{"allowWrite":["/w/2"],"denyWrite":["/dw/2"],"allowRead":["/r/2"],"denyRead":["/dr/2"]}},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"s2"}]}],"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"q2"}]}]}}`)

	got, stderr := e.merge(a, b)

	for _, path := range [][]string{
		{"permissions", "allow"},
		{"permissions", "deny"},
		{"permissions", "ask"},
		{"permissions", "additionalDirectories"},
		{"sandbox", "excludedCommands"},
		{"sandbox", "network", "allowedDomains"},
		{"sandbox", "filesystem", "allowWrite"},
		{"sandbox", "filesystem", "denyWrite"},
		{"sandbox", "filesystem", "allowRead"},
		{"sandbox", "filesystem", "denyRead"},
	} {
		assert.Len(t, listOf(t, at(t, got, path...)), 2, "%v", path)
	}
	assert.Len(t, at(t, got, "hooks", "SessionStart"), 2)
	assert.Len(t, at(t, got, "hooks", "PreToolUse"), 1)
	assert.Len(t, at(t, got, "hooks", "PostToolUse"), 1)
	assert.Empty(t, stderr)
}

func TestMergeProgram_AListAgainstAStringKeepsTheFirstCheckoutsValue(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"sandbox":{"excludedCommands":["docker *"]}}`)
	b := e.checkout("bb", `{"sandbox":{"excludedCommands":"git *"}}`)

	got, _ := e.merge(a, b)
	assert.Equal(t, []string{"docker *"}, listOf(t, at(t, got, "sandbox", "excludedCommands")))

	got, _ = e.merge(b, a)
	assert.Equal(t, []string{"docker *"}, listOf(t, at(t, got, "sandbox", "excludedCommands")), "the first in byte order wins, whatever the argument order")
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// bareRepo makes a bare repo with one commit at HOME/utena/repos/NAME.git, as the checkout script does.
func (e *mergeEnv) bareRepo(name string) string {
	e.t.Helper()
	src := filepath.Join(e.root, "src-"+name)
	require(e.t, os.MkdirAll(src, 0o700))
	gitRun(e.t, src, "init", "-q")
	gitRun(e.t, src, "commit", "-q", "--allow-empty", "-m", "first")
	repos := filepath.Join(e.home, "utena", "repos")
	require(e.t, os.MkdirAll(repos, 0o700))
	bare := filepath.Join(repos, name+".git")
	gitRun(e.t, src, "clone", "-q", "--bare", src, bare)
	return bare
}

// worktree makes the checkout dir as a worktree of the bare repo, with settings (none when empty).
func (e *mergeEnv) worktree(bare, name, settings string) (dir, gitdir string) {
	e.t.Helper()
	dir = filepath.Join(e.root, name)
	gitRun(e.t, bare, "worktree", "add", "-q", "--detach", dir)
	writeSettings(e.t, dir, settings)
	return dir, filepath.Join(bare, "worktrees", name)
}

func gitEntries(t *testing.T, got map[string]any) (allow, deny []string) {
	t.Helper()
	return listOf(t, at(t, got, "sandbox", "filesystem", "allowWrite")), listOf(t, at(t, got, "sandbox", "filesystem", "denyWrite"))
}

func TestMergeProgram_AWorktreeOfASharedRepoGetsItsGitDirWritableWithHooksAndConfigDenied(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	bare := e.bareRepo("proj")
	dir, gitdir := e.worktree(bare, "aa", `{"sandbox":{"filesystem":{"allowWrite":["./out"],"denyWrite":["./secret"]}}}`)

	got, stderr := e.merge(dir)

	allow, deny := gitEntries(t, got)
	assert.Equal(t, []string{dir + "/out", bare}, allow)
	assert.Equal(t, []string{dir + "/secret", bare + "/hooks", bare + "/config", gitdir + "/config.worktree"}, deny)
	assert.Empty(t, stderr)
}

func TestMergeProgram_ANonAsciiHomeGivesTheRealPathsNotDoubleEncodedOnes(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	e.home = filepath.Join(e.root, "hömé")
	bare := e.bareRepo("proj")
	dir, gitdir := e.worktree(bare, "aa", "")

	got, stderr := e.merge(dir)

	allow, deny := gitEntries(t, got)
	assert.Equal(t, []string{bare}, allow)
	assert.Equal(t, []string{bare + "/hooks", bare + "/config", gitdir + "/config.worktree"}, deny)
	assert.Empty(t, stderr)
}

func TestMergeProgram_AWorktreeWithNoSettingsFileGetsTheSameEntries(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	bare := e.bareRepo("proj")
	dir, gitdir := e.worktree(bare, "aa", "")

	got, stderr := e.merge(dir)

	allow, deny := gitEntries(t, got)
	assert.Equal(t, []string{bare}, allow)
	assert.Equal(t, []string{bare + "/hooks", bare + "/config", gitdir + "/config.worktree"}, deny)
	assert.Empty(t, stderr)
}

func TestMergeProgram_APlainFolderAndAPlainCloneGetNothing(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	folder := e.checkout("aa", `{"model":"m"}`)
	clone := e.checkout("bb", "")
	gitRun(t, clone, "init", "-q")

	got, stderr := e.merge(folder, clone)

	assert.Equal(t, map[string]any{"model": "m", "tui": "default"}, got)
	assert.Empty(t, stderr)
}

func TestMergeProgram_ATamperedGitFileNeverWidensTheSandboxOutsideTheReposTree(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	bare := e.bareRepo("proj")
	outside := filepath.Join(e.root, "elsewhere")
	require(t, os.MkdirAll(filepath.Join(outside, "worktrees", "x"), 0o700))

	t.Run("pointing outside the repos tree", func(t *testing.T) {
		dir, _ := e.worktree(bare, "aa", "")
		require(t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+e.home+"\n"), 0o600))
		got, stderr := e.merge(dir)
		assert.Equal(t, map[string]any{"tui": "default"}, got)
		assert.Contains(t, stderr, "utena: "+dir+": git dir not allowed (outside ")
	})

	t.Run("a decoy gitdir whose commondir names another directory", func(t *testing.T) {
		decoy := filepath.Join(e.root, "decoy")
		require(t, os.MkdirAll(decoy, 0o700))
		require(t, os.WriteFile(filepath.Join(decoy, "commondir"), []byte(e.home+"\n"), 0o600))
		dir, _ := e.worktree(bare, "bb", "")
		require(t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+decoy+"\n"), 0o600))
		got, stderr := e.merge(dir)
		assert.Equal(t, map[string]any{"tui": "default"}, got)
		assert.Contains(t, stderr, "git dir not allowed")
	})

	t.Run("a symlink under worktrees to outside", func(t *testing.T) {
		dir, _ := e.worktree(bare, "cc", "")
		link := filepath.Join(bare, "worktrees", "link")
		require(t, os.Symlink(filepath.Join(outside, "worktrees", "x"), link))
		require(t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+link+"\n"), 0o600))
		got, stderr := e.merge(dir)
		assert.Equal(t, map[string]any{"tui": "default"}, got)
		assert.Contains(t, stderr, "git dir not allowed")
	})

	t.Run("a rewritten commondir in the real gitdir changes nothing", func(t *testing.T) {
		dir, gitdir := e.worktree(bare, "dd", "")
		require(t, os.WriteFile(filepath.Join(gitdir, "commondir"), []byte(e.home+"\n"), 0o600))
		got, stderr := e.merge(dir)
		allow, deny := gitEntries(t, got)
		assert.Equal(t, []string{bare}, allow)
		assert.Equal(t, []string{bare + "/hooks", bare + "/config", gitdir + "/config.worktree"}, deny)
		assert.Empty(t, stderr)
	})

	t.Run("not one gitdir line, or no HOME tree", func(t *testing.T) {
		dir, _ := e.worktree(bare, "ee", "")
		require(t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: a\ngitdir: b\n"), 0o600))
		_, stderr := e.merge(dir)
		assert.Contains(t, stderr, "git dir not allowed (.git is not one gitdir line)")

		dir2, _ := e.worktree(bare, "ff", "")
		e.home = filepath.Join(e.root, "nohome")
		got, stderr := e.merge(dir2)
		assert.Equal(t, map[string]any{"tui": "default"}, got)
		assert.Contains(t, stderr, "git dir not allowed (HOME has no utena/repos)")
	})
}

func TestMergeProgram_TwoWorktreesOfOneRepoShareOneSetOfEntries(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	bare := e.bareRepo("proj")
	a, gitA := e.worktree(bare, "aa", "")
	b, gitB := e.worktree(bare, "bb", "")

	got, stderr := e.merge(a, b)

	allow, deny := gitEntries(t, got)
	assert.Equal(t, []string{bare}, allow)
	assert.Equal(t, []string{bare + "/hooks", bare + "/config", gitA + "/config.worktree", gitB + "/config.worktree"}, deny)
	assert.Empty(t, stderr)
}

func TestMergeProgram_TheFixedPartsEnvWinsItsHooksFollowAndCheckoutsAreAdditionalDirectories(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	a := e.checkout("aa", `{"env":{"A":"1","DISABLE_TELEMETRY":"0"},"permissions":{"additionalDirectories":["/extra"],"deny":["Bash(x)"]}}`)
	b := e.checkout("bb", "")

	got, _ := e.mergeRaw(b, a)

	assert.Equal(t, map[string]any{
		"A": "1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":     "1",
		"DISABLE_TELEMETRY":                            "1",
		"CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD": "1",
	}, got["env"])
	assert.Equal(t, []string{"/extra", a, b}, listOf(t, at(t, got, "permissions", "additionalDirectories")))
	assert.Equal(t, []string{"Bash(x)", "Edit(/" + e.settingsFile() + ")"}, listOf(t, at(t, got, "permissions", "deny")))
	assert.Equal(t, []string{e.settingsFile()}, listOf(t, at(t, got, "sandbox", "filesystem", "denyWrite")))
	assert.Equal(t, "default", got["tui"])
}

func TestMergeProgram_ALeftoverTemporaryFileIsNeverLeftAndAnUnwritableFolderExitsTwentyTwo(t *testing.T) {
	t.Parallel()
	e := newMergeEnv(t)
	e.mergeRaw()
	entries, err := os.ReadDir(filepath.Dir(e.settingsFile()))
	require(t, err)
	assert.Len(t, entries, 1)

	cmd := exec.Command("perl", "-e", workspace.MergeProgram, workspace.SettingsFixed(), filepath.Join(e.root, "nowhere", "settings.json"))
	err = cmd.Run()
	var exitErr *exec.ExitError
	if assert.ErrorAs(t, err, &exitErr) {
		assert.Equal(t, 22, exitErr.ExitCode())
	}
}
