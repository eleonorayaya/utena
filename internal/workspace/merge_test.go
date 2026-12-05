package workspace_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

// mergeEnv holds checkouts under one temporary root. Folder names are the checkout names.
type mergeEnv struct {
	t    *testing.T
	root string
}

func newMergeEnv(t *testing.T) *mergeEnv {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	return &mergeEnv{t: t, root: root}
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

// merge runs the embedded merge program on the given checkouts and returns the decoded value and stderr.
func (e *mergeEnv) merge(dirs ...string) (map[string]any, string) {
	e.t.Helper()
	cmd := exec.Command("perl", append([]string{"-e", workspace.MergeProgram}, dirs...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		e.t.Fatalf("%v: %s", err, stderr.String())
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		e.t.Fatalf("%v: %s", err, stdout.String())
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
