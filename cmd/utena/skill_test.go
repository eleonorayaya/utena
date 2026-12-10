package main

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// otherAllowed are the owned commands each skill may leave to its generated "Other commands" line. A new
// command is not in it, so it has to be taught in the prose or put here by a person who decided that.
var otherAllowed = map[string][]string{
	"work":   {"artifact get", "artifact new", "artifact rm", "artifact show", "work release", "work unassign", "work resume", "work tag", "work done", "work approve", "work send-back"},
	"agents": {"agent resume", "agent stop", "workspace ls"},
}

func skillRoot() *cobra.Command {
	return newRoot(io.Discard, io.Discard, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), testEnv())
}

func skillName(s skillDef) string {
	if s.arg == "" {
		return "index"
	}
	return s.arg
}

// currentFlag is a flag that exists and is neither hidden nor deprecated: a renamed flag kept only for old scripts does not count.
func currentFlag(f *pflag.Flag) bool {
	return f != nil && !f.Hidden && f.Deprecated == ""
}

func hasFlag(cmd *cobra.Command, token string) bool {
	switch {
	case token == "--":
		return true
	case strings.HasPrefix(token, "--"):
		name, _, _ := strings.Cut(token[2:], "=")
		return name == "help" || currentFlag(cmd.Flag(name))
	case strings.HasPrefix(token, "-") && len(token) >= 2:
		return token[1] == 'h' || currentFlag(cmd.Flags().ShorthandLookup(token[1:2]))
	}
	return true
}

// ownerOf returns the skill that owns the leaf, or nil. It fails the test for a leaf with no owner and not left out, or with two.
func ownerOf(t *testing.T, root, leaf *cobra.Command) *skillDef {
	t.Helper()
	path := leafPath(root, leaf)
	matches := func(entry string) bool { return path == entry || strings.HasPrefix(path, entry+" ") }
	var owners []*skillDef
	count := 0
	for i := range skills {
		for _, entry := range skills[i].owns {
			if matches(entry) {
				owners = append(owners, &skills[i])
				count++
			}
		}
	}
	for _, entry := range skillLeftOut {
		if matches(entry) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%s is claimed %d times by the skills and skillLeftOut; it needs exactly one owner", path, count)
	}
	if len(owners) == 1 {
		return owners[0]
	}
	return nil
}

func TestSkillTable_EveryLeafHasOneOwner(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, leaf := range leaves(root) {
		ownerOf(t, root, leaf)
	}
	for _, entry := range slices.Concat(skillLeftOut, func() []string {
		var all []string
		for _, s := range skills {
			all = append(all, s.owns...)
		}
		return all
	}()) {
		found, left, err := root.Find(strings.Fields(entry))
		if entry != "help" && (err != nil || len(left) != 0 || found == root) {
			t.Errorf("%q is listed but is not a command", entry)
		}
	}
}

func TestSkillTable_DescriptionsAreOneStringAndNameNoRole(t *testing.T) {
	t.Parallel()

	overview := readText(t, filepath.Join("..", "..", "plugins", "utena-team", "skills", "team", "SKILL.md"))
	roles := regexp.MustCompile(`(?m)^- \*\*([A-Za-z]+)\*\*:`).FindAllStringSubmatch(overview, -1)
	if len(roles) == 0 {
		t.Fatal("no roles found in the team skill's Who does what")
	}
	for _, s := range skills {
		if s.description == "" || len(s.description) > 1024 {
			t.Errorf("%s: the description is %d bytes; OpenCode allows 1024", skillName(s), len(s.description))
		}
		for _, role := range roles {
			if name := strings.ToLower(role[1]); strings.Contains(strings.ToLower(s.description), name) {
				t.Errorf("%s: the description names the role %q", skillName(s), name)
			}
		}
	}
}

// descriptionRefs are the "GROUP a/b/c" lists in a description: each name must be a current command of the group.
var descriptionRefs = regexp.MustCompile(`\b([a-z]+) ([a-z-]+(?:/[a-z-]+)+)`)

func TestSkillTable_DescriptionsNameCurrentCommands(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		for _, ref := range guideRefs(root, s.description) {
			if ref.cmd == nil {
				t.Errorf("%s: the description names no current command: %q", skillName(s), ref.span)
			}
		}
		for _, m := range descriptionRefs.FindAllStringSubmatch(s.description, -1) {
			group, _, err := root.Find([]string{m[1]})
			if err != nil || group == root || hiddenCommand(group) {
				t.Errorf("%s: the description lists %q, but %s is not a current command group", skillName(s), m[0], m[1])
				continue
			}
			for _, name := range strings.Split(m[2], "/") {
				if sub, _, err := group.Find([]string{name}); err != nil || sub == group || hiddenCommand(sub) {
					t.Errorf("%s: the description names %s %s, which is not a current command", skillName(s), m[1], name)
				}
			}
		}
		for _, c := range root.Commands() {
			if hiddenCommand(c) && regexp.MustCompile(`\b`+c.Name()+`\b`).MatchString(s.description) {
				t.Errorf("%s: the description names %q, a removed or hidden command", skillName(s), c.Name())
			}
		}
	}
}

func TestGuideRefs_ACapitalisedTokenAfterAGroupNamesNoCommand(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, span := range []string{"utena agent Frobnicate WS.NAME", "utena work ID", "utena workspace Frob"} {
		refs := guideRefs(root, "Run `"+span+"`.")
		if len(refs) != 1 || refs[0].cmd != nil {
			t.Errorf("%q resolved to a command", span)
		}
	}
	if refs := guideRefs(root, "Run `utena agent log WS.NAME`."); len(refs) != 1 || refs[0].cmd == nil {
		t.Error("a real command after a group does not resolve")
	}
}

func TestSkillGuide_EveryCommandAndFlagExists(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		refs := guideRefs(root, skillText(s))
		if len(refs) == 0 {
			t.Errorf("%s: no utena command in the text", skillName(s))
		}
		for _, ref := range refs {
			if ref.cmd == nil {
				t.Errorf("%s: %q names no current command (unknown, or a hidden alias)", skillName(s), ref.span)
				continue
			}
			for _, token := range ref.rest {
				if token == "--" {
					break
				}
				if strings.HasPrefix(token, "-") && !hasFlag(ref.cmd, token) {
					t.Errorf("%s: %q: %s has no flag %s", skillName(s), ref.span, ref.cmd.CommandPath(), token)
				}
			}
		}
	}
}

// otherProgramFlags are flags of programs other than utena that a guide names in a bare span.
var otherProgramFlags = []string{"--strict-mcp-config", "--mcp-config"}

// anyFlag reports whether some command of the tree has the flag token (--name, --name=v or -x).
func anyFlag(root *cobra.Command, token string) bool {
	found := false
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		found = found || hasFlag(c, token)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	return found
}

func TestSkillGuide_BareFlagSpansAreFlagsOfSomeCommand(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		for _, m := range codeSpan.FindAllStringSubmatch(skillText(s), -1) {
			if !strings.HasPrefix(m[1], "-") || strings.HasPrefix(m[1], "utena ") {
				continue
			}
			for _, tok := range splitSpan(m[1]) {
				if strings.HasPrefix(tok.text, "-") && !tok.quoted && !anyFlag(root, tok.text) && !slices.Contains(otherProgramFlags, tok.text) {
					t.Errorf("%s: the span %q has %s, which no command has", skillName(s), m[1], tok.text)
				}
			}
		}
	}
}

func TestGuideRefs_ReadsSpansAndBlocks(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	text := "Run `utena work show ID` and `utena nope`.\n\n    utena agent send -w WS --bogus NAME 'x'; echo ok\n    sh -c 'utena work watch --once & w=$!'\n\nSee `utena skill show work` and `utena skill show nosuch`.\n"
	var got []string
	for _, ref := range guideRefs(root, text) {
		name := "<none>"
		if ref.cmd != nil {
			name = ref.cmd.CommandPath()
		}
		got = append(got, name)
	}
	equal(t, []string{"utena work show", "<none>", "utena skill show", "<none>", "utena agent send", "utena work watch"}, got)
	for _, ref := range guideRefs(root, text) {
		if ref.cmd != nil && ref.cmd.CommandPath() == "utena agent send" && !slices.Contains(ref.rest, "--bogus") {
			t.Errorf("the block reference lost its flag: %v", ref.rest)
		}
	}
}

func sectionOf(text string, pos int) string {
	head := strings.LastIndex(text[:pos], "\n## ")
	if head < 0 {
		return ""
	}
	line := text[head+1:]
	if end := strings.Index(line, "\n"); end >= 0 {
		line = line[:end]
	}
	return line
}

func TestSkillGuide_DestructiveLeavesOnlyInGuardedSectionsOrTheirLine(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		text := skillText(s)
		for _, ref := range guideRefs(root, text) {
			if ref.cmd == nil || !destructive(ref.cmd) {
				continue
			}
			if heading := sectionOf(text, ref.pos); !strings.Contains(heading, guardWords) {
				t.Errorf("%s: %q names the destructive %s under %q, which does not say %q", skillName(s), ref.span, leafPath(root, ref.cmd), heading, guardWords)
			}
		}
		rendered := renderGuide(root, s)
		named := map[*cobra.Command]bool{}
		for _, ref := range guideRefs(root, text) {
			named[ref.cmd] = true
		}
		for _, leaf := range ownedLeaves(root, s) {
			if !destructive(leaf) {
				continue
			}
			line := ""
			if at := strings.Index(rendered, destructiveHead+" "); at >= 0 {
				line = rendered[at:]
			}
			if !named[leaf] && !strings.Contains(line, leafPath(root, leaf)) {
				t.Errorf("%s: %s is neither named under a guarded heading nor in the destructive line", skillName(s), leafPath(root, leaf))
			}
		}
	}
}

// destructiveHead is the head of the generated line of destructive commands.
const destructiveHead = "For a person, destructive"

func TestSkillGuide_DestructiveAnnotationBackstop(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	var marked []string
	for _, leaf := range leaves(root) {
		path := leafPath(root, leaf)
		if destructive(leaf) {
			marked = append(marked, path)
		}
		if slices.Contains([]string{"rm", "stop", "move", "cancel", "revoke"}, leaf.Name()) && !destructive(leaf) {
			t.Errorf("%s is named like a destructive command but has no destructive annotation", path)
		}
	}
	slices.Sort(marked)
	equal(t, []string{"agent rm", "agent stop", "artifact rm", "grant rm", "host rm", "project rm", "repo rm", "work cancel", "work move", "workspace rm", "workspace stop"}, marked)
}

func TestSkillGuide_EveryOwnedLeafIsNamedOrGenerated(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		rendered := renderGuide(root, s)
		for _, leaf := range ownedLeaves(root, s) {
			if path := leafPath(root, leaf); !strings.Contains(rendered, path) {
				t.Errorf("%s: %s is neither in the text nor in the generated lines", skillName(s), path)
			}
		}
	}
}

func TestSkillGuide_GeneratedOtherLineIsRatcheted(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		rendered := renderGuide(root, s)
		start := strings.Index(rendered, "Other commands")
		if start < 0 {
			continue
		}
		line, _, _ := strings.Cut(rendered[start:], "\n")
		_, list, _ := strings.Cut(line, ": ")
		for _, path := range strings.Split(list, ", ") {
			if !slices.Contains(otherAllowed[skillName(s)], path) {
				t.Errorf("%s: %s is left to the generated line; teach it in the text, or add it to otherAllowed in this test", skillName(s), path)
			}
		}
	}
}

func TestSkillGuide_ProseStaysUnderTheCaps(t *testing.T) {
	t.Parallel()

	for _, s := range skills {
		size := len(s.prose)
		if s.arg == "" {
			size = len(skillText(s))
		}
		if size > s.cap {
			t.Errorf("%s is %d bytes, the cap is %d", skillName(s), size, s.cap)
		}
	}
}

func TestSkillGuide_NoBulletJoinedMidLine(t *testing.T) {
	t.Parallel()

	joined := regexp.MustCompile("[.`)]- [A-Z`]")
	for _, s := range skills {
		for i, line := range strings.Split(skillText(s), "\n") {
			if loc := joined.FindStringIndex(line); loc != nil && strings.HasPrefix(line, "- ") {
				t.Errorf("%s line %d has a bullet joined mid-line near %q: put it on its own line", skillName(s), i+1, line[loc[0]:min(loc[1]+20, len(line))])
			}
		}
	}
}

func TestSkillGuide_NeverCallsAPersonTheOwner(t *testing.T) {
	t.Parallel()

	owner := regexp.MustCompile(`(?i)\bowner\b`)
	for _, s := range skills {
		text := skillText(s)
		assert.Falsef(t, owner.MatchString(text), "%s calls a person the owner", skillName(s))
		for _, gone := range []string{"sign-off", "--answer", "-w WS NAME", "--to "} {
			assert.NotContainsf(t, text, gone, "%s", skillName(s))
		}
	}
}

func TestSkillGuide_ExitCodesMatchTheCode(t *testing.T) {
	t.Parallel()

	equal(t, 5, workspace.ExitTimeout)
	equal(t, 6, workspace.ExitBlocked)
	equal(t, 7, workspace.ExitFailed)
	equal(t, 2, workspace.ExitUsage)
	mention := regexp.MustCompile(`(?i)\bexits? (\d+)`)
	known := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 20, 97, 128, 255}
	for _, s := range skills {
		for _, m := range mention.FindAllStringSubmatch(skillText(s), -1) {
			if n, _ := strconv.Atoi(m[1]); !slices.Contains(known, n) {
				t.Errorf("%s: the text mentions exit %d, which no command returns", skillName(s), n)
			}
		}
	}
}

func TestSkillGuide_EnvVarsExist(t *testing.T) {
	t.Parallel()

	var source strings.Builder
	for _, dir := range []string{"../../cmd", "../../internal"} {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, _ error) error {
			if d != nil && !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				if data, err := os.ReadFile(path); err == nil {
					source.Write(data)
				}
			}
			return nil
		})
	}
	env := regexp.MustCompile(`UTENA_[A-Z_]+`)
	for _, s := range skills {
		for _, name := range env.FindAllString(skillText(s), -1) {
			if !strings.Contains(source.String(), name) {
				t.Errorf("%s: the text names %s, which no code reads or sets", skillName(s), name)
			}
		}
	}
}

func shippedText() map[string]string {
	out := map[string]string{"preamble": skillPreamble, "stub template": skillStubTemplate}
	for _, s := range skills {
		out[skillName(s)] = s.prose
		out["plugin "+skillName(s)] = pluginSkill(s)
		out["stub "+skillName(s)] = skillStub(s)
	}
	return out
}

func TestSkillShipped_NoPrivateDetails(t *testing.T) {
	t.Parallel()

	host := regexp.MustCompile(`\b[a-z0-9][a-z0-9-]*(?:\.[a-z0-9-]+)*\.(?:com|net|org|io|dev|ai|app|local|lan|home|internal|sh|run|me|co|xyz)\b`)
	address := regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	for name, text := range shippedText() {
		for _, bad := range []string{"/Users/", "/home/", "@"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
		for _, h := range host.FindAllString(text, -1) {
			if h != "github.com" && h != "example.com" {
				t.Errorf("%s names the host %q; only github.com and example.com may appear", name, h)
			}
		}
		if a := address.FindString(text); a != "" {
			t.Errorf("%s contains the address %s", name, a)
		}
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

func TestSkillShow_PrintsTheIndexByDefaultAndEachSkillByName(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range skills {
		args := []string{"show"}
		if s.arg != "" {
			args = append(args, s.arg)
		}
		code, stdout, stderr := runSkill(t, t.TempDir(), args...)
		equal(t, 0, code, stderr)
		equal(t, "", stderr)
		equal(t, renderGuide(root, s), stdout)
		if strings.Count(stdout, "## First: who you are") != 1 && strings.Contains(skillPreamble, "## First: who you are") {
			t.Errorf("%s: the preamble is not printed exactly once", skillName(s))
		}
	}
}

func TestSkillShow_UnknownNameExitsTwoAndListsTheNames(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runSkill(t, t.TempDir(), "show", "nosuch")
	equal(t, 2, code)
	equal(t, "", stdout)
	for _, want := range []string{"nosuch", "work", "agents"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q: %s", want, stderr)
		}
	}
}

func TestSkillShow_NeedsNoServerAndRefusesJSON(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	env := environment{lookup: func(string) (string, bool) { return "", false }, userConfigDir: func() (string, error) { return "", os.ErrNotExist }}
	code := runWithEnvironment(context.Background(), []string{"skill", "show", "work"}, &stdout, &stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), env)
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

func TestSkillStubs_MatchTheGolden(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	for _, s := range skills {
		b.WriteString("=== " + s.stub + "\n" + skillStub(s) + "\n")
		version, marked := stubVersion(skillStub(s))
		if !marked || version != 3 {
			t.Errorf("%s: the stub's marker reads %d, %v", s.stub, version, marked)
		}
	}
	golden, err := os.ReadFile(filepath.Join("testdata", "skill_stub.golden"))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, string(golden), b.String())
}

func stubFile(home, stub string) string {
	return filepath.Join(home, ".config", "opencode", "skills", stub, "SKILL.md")
}

func stubNames() []string {
	var names []string
	for _, s := range skills {
		names = append(names, s.stub)
	}
	return names
}

func TestSkillSetup_WritesOnlyTheThreeOpenCodeStubs(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	code, _, stderr := runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	for _, s := range skills {
		data, err := os.ReadFile(stubFile(home, s.stub))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, skillStub(s), string(data))
	}

	var written []string
	_ = filepath.WalkDir(home, func(path string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			written = append(written, filepath.ToSlash(strings.TrimPrefix(path, home+string(filepath.Separator))))
		}
		return nil
	})
	slices.Sort(written)
	equal(t, []string{
		".config/opencode/skills/utena-agents/SKILL.md",
		".config/opencode/skills/utena-work/SKILL.md",
		".config/opencode/skills/utena/SKILL.md",
	}, written)
}

func TestSkillSetup_IsIdempotentAndRewritesOlderStubs(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	runSkill(t, home, "setup")
	code, _, stderr := runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	equal(t, len(skills), strings.Count(stderr, "up to date"))

	older := strings.Replace(skillStub(skills[0]), `utena-stub: "3"`, `utena-stub: "2"`, 1)
	if err := os.WriteFile(stubFile(home, "utena"), []byte(older), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	data, _ := os.ReadFile(stubFile(home, "utena"))
	equal(t, skillStub(skills[0]), string(data))

	newer := strings.Replace(skillStub(skills[1]), `utena-stub: "3"`, `utena-stub: "9"`, 1)
	if err := os.WriteFile(stubFile(home, "utena-work"), []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runSkill(t, home, "setup")
	equal(t, 0, code)
	data, _ = os.ReadFile(stubFile(home, "utena-work"))
	equal(t, newer, string(data))
}

func TestSkillSetup_AfterAnOlderSetupAddsTheAreaStubs(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	old := strings.Replace(skillStub(skills[0]), `utena-stub: "3"`, `utena-stub: "2"`, 1)
	if err := os.MkdirAll(filepath.Dir(stubFile(home, "utena")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stubFile(home, "utena"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runSkill(t, home, "setup")
	equal(t, 0, code, stderr)
	for _, name := range stubNames() {
		if _, err := os.Stat(stubFile(home, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSkillSetupAndRemove_RefuseAFileWithoutTheMarkerAndWriteNothingElse(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	foreign := stubFile(home, "utena-agents")
	if err := os.MkdirAll(filepath.Dir(foreign), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := "my own skill\n"
	if err := os.WriteFile(foreign, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runSkill(t, home, "setup")
	equal(t, 1, code)
	equal(t, "", stdout)
	if !strings.Contains(stderr, "was not made by utena; remove it first") {
		t.Error(stderr)
	}
	for _, name := range []string{"utena", "utena-work"} {
		if _, err := os.Stat(stubFile(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s was written although another stub is foreign: %v", name, err)
		}
	}

	runSkillSetupOnlyMarked(t, home)
	code, _, stderr = runSkill(t, home, "remove")
	equal(t, 1, code)
	if !strings.Contains(stderr, "was not made by utena") {
		t.Error(stderr)
	}
	data, _ := os.ReadFile(foreign)
	equal(t, mine, string(data))
	for _, name := range []string{"utena", "utena-work"} {
		if _, err := os.Stat(stubFile(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s was not removed: %v", name, err)
		}
	}
}

// runSkillSetupOnlyMarked writes the two stubs that setup refused to write while the third was foreign.
func runSkillSetupOnlyMarked(t *testing.T, home string) {
	t.Helper()
	for _, s := range skills[:2] {
		if err := writeSkillFile(stubFile(home, s.stub), []byte(skillStub(s))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSkillRemove_RemovesMarkedFilesAndTheirEmptyFolders(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	code, _, stderr := runSkill(t, home, "remove")
	equal(t, 0, code, stderr)
	if !strings.Contains(stderr, "nothing to remove") {
		t.Error(stderr)
	}

	runSkill(t, home, "setup")
	extra := filepath.Join(filepath.Dir(stubFile(home, "utena-work")), "notes.txt")
	if err := os.WriteFile(extra, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runSkill(t, home, "remove")
	equal(t, 0, code, stderr)
	for _, name := range stubNames() {
		if _, err := os.Stat(stubFile(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(stubFile(home, "utena"))); !os.IsNotExist(err) {
		t.Errorf("the empty folder is still there: %v", err)
	}
	if _, err := os.Stat(extra); err != nil {
		t.Errorf("a file of the user's folder was removed: %v", err)
	}
}

func TestSkillSetup_LeavesNoTemporaryFileAndFailsCleanly(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	runSkill(t, home, "setup")
	for _, name := range stubNames() {
		entries, err := os.ReadDir(filepath.Dir(stubFile(home, name)))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, 1, len(entries))
	}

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

	for _, args := range [][]string{{"setup", "x"}, {"remove", "x"}, {"show", "x"}, {"show", "work", "x"}, {"bogus"}, {}} {
		code, _, _ := runSkill(t, t.TempDir(), args...)
		equal(t, 2, code, "%q", args)
	}
}
