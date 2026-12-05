package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	guideCap = 5000
	// the heads of the two generated lines
	destructiveHead = "Owner, destructive"
	otherHead       = "Other commands"
)

// skillLeftOut are the top-level commands that are not agent groups. A new top-level command fails
// TestSkillGuide_EveryTopLevelCommandIsClassified until it is in skillGroups or here.
var skillLeftOut = []string{"completion", "config", "help", "host", "login", "logout", "repo", "server", "skill", "tui"}

func skillRoot() *cobra.Command {
	return newRoot(io.Discard, io.Discard, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), testEnv())
}

func hasFlag(cmd *cobra.Command, token string) bool {
	switch {
	case token == "--":
		return true
	case strings.HasPrefix(token, "--"):
		name, _, _ := strings.Cut(token[2:], "=")
		return name == "help" || cmd.Flag(name) != nil
	case strings.HasPrefix(token, "-") && len(token) >= 2:
		return token[1] == 'h' || cmd.Flags().ShorthandLookup(token[1:2]) != nil
	}
	return true
}

func TestSkillGuide_EveryCommandAndFlagExists(t *testing.T) {
	t.Parallel()

	refs := guideRefs(skillRoot(), skillGuide)
	if len(refs) < 20 {
		t.Fatalf("only %d utena code spans found in the guide", len(refs))
	}
	for _, ref := range refs {
		if ref.cmd == nil {
			t.Errorf("%q names no command", ref.span)
			continue
		}
		for _, token := range ref.rest {
			if strings.HasPrefix(token, "-") && !hasFlag(ref.cmd, token) {
				t.Errorf("%q: %s has no flag %s", ref.span, ref.cmd.CommandPath(), token)
			}
		}
	}
}

func TestSkillGuide_EveryTopLevelCommandIsClassified(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, c := range root.Commands() {
		if c.Hidden {
			continue
		}
		if !slices.Contains(skillGroups, c.Name()) && !slices.Contains(skillLeftOut, c.Name()) {
			t.Errorf("%q is in neither skillGroups nor skillLeftOut", c.Name())
		}
	}
	have := map[string]bool{"help": true}
	for _, c := range root.Commands() {
		have[c.Name()] = true
	}
	for _, name := range slices.Concat(skillGroups, skillLeftOut) {
		if !have[name] {
			t.Errorf("%q is listed but is not a command", name)
		}
	}
}

func TestSkillGuide_NamesEveryGroupAndCoversEveryLeaf(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	rendered := renderGuide(root)
	named := map[*cobra.Command]bool{}
	for _, ref := range guideRefs(root, skillGuide) {
		named[ref.cmd] = true
	}
	for _, group := range skillGroups {
		if !strings.Contains(skillGuide, "utena "+group) {
			t.Errorf("the guide never says `utena %s`", group)
		}
		g, _, err := root.Find([]string{group})
		if err != nil {
			t.Fatal(err)
		}
		for _, leaf := range leaves(g) {
			path := strings.TrimPrefix(leaf.CommandPath(), "utena ")
			if !named[leaf] && !strings.Contains(rendered, path) {
				t.Errorf("%s is neither in the guide nor in the generated lines", path)
			}
		}
	}
}

func TestSkillGuide_DestructiveLeavesAreOnlyInTheirOwnLine(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	rendered := renderGuide(root)
	head := strings.Index(rendered, otherHead)
	tail := strings.Index(rendered, destructiveHead)
	if head < 0 || tail < head {
		t.Fatalf("the generated lines are missing or out of order:\n%s", rendered)
	}
	other, owner := rendered[head:tail], rendered[tail:]
	for _, group := range skillGroups {
		g, _, _ := root.Find([]string{group})
		for _, leaf := range leaves(g) {
			path := strings.TrimPrefix(leaf.CommandPath(), "utena ")
			if !destructive(leaf) {
				continue
			}
			if strings.Contains(skillGuide, path) {
				t.Errorf("the guide's prose names the destructive command %s", path)
			}
			if strings.Contains(other, path) {
				t.Errorf("%s is in the first list", path)
			}
			if !strings.Contains(owner, path) {
				t.Errorf("%s is not in the destructive list", path)
			}
		}
	}
	for _, name := range []string{"agent rm", "agent stop", "pane rm", "project rm", "work move", "workspace rm", "workspace stop"} {
		if !strings.Contains(owner, name) {
			t.Errorf("%s is not in the destructive list", name)
		}
	}
}

func TestSkillGuide_ProseStaysUnderTheCap(t *testing.T) {
	t.Parallel()

	if len(skillGuide) > guideCap {
		t.Errorf("the guide is %d bytes, the cap is %d", len(skillGuide), guideCap)
	}
}

func TestSkillStub_MatchesTheGolden(t *testing.T) {
	t.Parallel()

	golden, err := os.ReadFile(filepath.Join("testdata", "skill_stub.golden"))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, string(golden), skillStub)
	version, marked := stubVersion(skillStub)
	if !marked || version != 1 {
		t.Errorf("the stub's marker reads %d, %v", version, marked)
	}
}

func skillEnv(home string) environment {
	env := testEnv()
	env.userHomeDir = func() (string, error) { return home, nil }
	return env
}

func runSkill(t *testing.T, home string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runWithEnvironment(context.Background(), append([]string{"skill"}, args...), &stdout, &stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), skillEnv(home))
	return code, stdout.String(), stderr.String()
}

func TestSkillShow_PrintsTheGuideAndTheGeneratedLines(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runSkill(t, t.TempDir(), "show")
	equal(t, 0, code, stderr)
	equal(t, "", stderr)
	if !strings.HasPrefix(stdout, "# utena: what it is for") {
		t.Errorf("stdout starts %q", stdout[:40])
	}
	for _, want := range []string{otherHead, destructiveHead, "agent park", "agent rm"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q", want)
		}
	}
}

func TestSkillShow_NeedsNoServerAndRefusesJSON(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	env := environment{lookup: func(string) (string, bool) { return "", false }, userConfigDir: func() (string, error) { return "", os.ErrNotExist }}
	code := runWithEnvironment(context.Background(), []string{"skill", "show"}, &stdout, &stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), env)
	equal(t, 0, code, stderr.String())

	code, out, errOut := runSkill(t, t.TempDir(), "show", "--json")
	equal(t, 2, code)
	equal(t, "", out)
	if !strings.Contains(errOut, "unknown flag: --json") {
		t.Error(errOut)
	}
}

func TestRootHelp_PointsAtSkillShow(t *testing.T) {
	t.Parallel()

	code, stdout, _ := runCLI(t, &rex.FakeRunner{}, "--help")
	equal(t, 0, code)
	for _, want := range []string{"Drive coding agents that run in Rex panes.", "Run 'utena skill show' for what utena is for and when to use it."} {
		if !strings.Contains(stdout, want) {
			t.Errorf("root help lacks %q", want)
		}
	}
}

func stubFile(home string) string {
	return filepath.Join(home, ".config", "opencode", "skills", "utena", "SKILL.md")
}

func TestSkillSetup_WritesOnlyTheOpenCodeStub(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	code, _, stderr := runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	data, err := os.ReadFile(stubFile(home))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, skillStub, string(data))

	var written []string
	_ = filepath.WalkDir(home, func(path string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			written = append(written, filepath.ToSlash(strings.TrimPrefix(path, home+string(filepath.Separator))))
		}
		return nil
	})
	equal(t, []string{".config/opencode/skills/utena/SKILL.md"}, written)
}

func TestSkillSetup_IsIdempotentAndRewritesAnOlderStub(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	runSkill(t, home, "setup")
	code, _, stderr := runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	if !strings.Contains(stderr, "up to date") {
		t.Error(stderr)
	}

	older := strings.Replace(skillStub, `utena-stub: "1"`, `utena-stub: "0"`, 1)
	if err := os.WriteFile(stubFile(home), []byte(older), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	data, _ := os.ReadFile(stubFile(home))
	equal(t, skillStub, string(data))

	newer := strings.Replace(skillStub, `utena-stub: "1"`, `utena-stub: "9"`, 1)
	if err := os.WriteFile(stubFile(home), []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runSkill(t, home, "setup")
	equal(t, 0, code)
	data, _ = os.ReadFile(stubFile(home))
	equal(t, newer, string(data))
}

func TestSkillSetupAndRemove_RefuseAFileWithoutTheMarker(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(stubFile(home)), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := "my own skill\n"
	if err := os.WriteFile(stubFile(home), []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runSkill(t, home, "setup")
	equal(t, 1, code)
	equal(t, "", stdout)
	if !strings.Contains(stderr, "was not made by utena; remove it first") {
		t.Error(stderr)
	}
	data, _ := os.ReadFile(stubFile(home))
	equal(t, mine, string(data))

	code, _, stderr = runSkill(t, home, "remove")
	equal(t, 1, code)
	if !strings.Contains(stderr, "was not made by utena") {
		t.Error(stderr)
	}
	data, _ = os.ReadFile(stubFile(home))
	equal(t, mine, string(data))
}

func TestSkillRemove_RemovesOnlyAMarkedFileAndItsEmptyFolder(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	code, _, stderr := runSkill(t, home, "remove")
	equal(t, 0, code, stderr)
	if !strings.Contains(stderr, "nothing to remove") {
		t.Error(stderr)
	}

	runSkill(t, home, "setup")
	code, _, stderr = runSkill(t, home, "remove")
	equal(t, 0, code, stderr)
	if _, err := os.Stat(stubFile(home)); !os.IsNotExist(err) {
		t.Errorf("the stub is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(stubFile(home))); !os.IsNotExist(err) {
		t.Errorf("the empty folder is still there: %v", err)
	}
}

func TestSkillSetup_LeavesNoTemporaryFileAndFailsCleanly(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	runSkill(t, home, "setup")
	entries, err := os.ReadDir(filepath.Dir(stubFile(home)))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, 1, len(entries))

	blocked := t.TempDir()
	if err := os.MkdirAll(filepath.Join(blocked, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blocked, ".config", "opencode"), []byte("a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runSkill(t, blocked, "setup")
	equal(t, 1, code)
	if !strings.Contains(stderr, "utena: skill: ") {
		t.Error(stderr)
	}
}

func TestSkill_BadCommandLinesExitTwo(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"setup", "x"}, {"remove", "x"}, {"show", "x"}, {"bogus"}, {}} {
		code, _, _ := runSkill(t, t.TempDir(), args...)
		equal(t, 2, code, "%q", args)
	}
}
