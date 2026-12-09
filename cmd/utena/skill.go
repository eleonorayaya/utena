package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const (
	skillExitFailed = 1
	skillStubDir    = ".config/opencode/skills"
	rootLong        = "Drive coding agents that run in Rex panes.\n\nRun 'utena skill show' for what utena is for and when to use it."
	// destructiveKey is the cobra annotation of a command that deletes, stops or moves something.
	destructiveKey = "utena/destructive"
	// guardWords are the words a section heading carries when it may name a destructive command.
	guardWords = "only when the user"
)

// skillIndex, skillWork and skillAgents are the guides an agent reads. skillPreamble is the text every
// guide starts with, after its first block: who you are, how to treat a refusal, the exit codes.
//
//go:embed skill.md
var skillIndex string

//go:embed skill_work.md
var skillWork string

//go:embed skill_agents.md
var skillAgents string

//go:embed skill_preamble.md
var skillPreamble string

// skillStubTemplate is the OpenCode skill that skill setup writes for each skill of the table.
//
//go:embed skill_stub.md
var skillStubTemplate string

// skillDef is one skill: what skill show NAME prints, the plugin skill and OpenCode stub that point at it, and
// the commands it owns.
type skillDef struct {
	arg         string // the NAME of skill show; empty for the index
	plugin      string // the directory of the Claude Code plugin skill
	stub        string // the name of the OpenCode skill
	description string // shared by the plugin skill and the stub
	prose       string
	owns        []string // command paths; a path with children owns all its leaves
	cap         int      // most bytes of prose
}

var skills = []skillDef{
	{
		plugin:      "guide",
		stub:        "utena",
		description: "utena runs coding agents in terminal panes and tracks their work as items. Use it when the user mentions utena or a work item id (like ut-abc), when your brief says to take, note, finish or wait on a utena task, or when you must start, watch or answer another agent. Not for ordinary coding that involves none of these.",
		prose:       skillIndex,
		cap:         2800,
	},
	{
		arg:         "work",
		plugin:      "work",
		stub:        "utena-work",
		description: "Take, note, finish, create, assign, hand over and watch utena work items (goals, tasks): work take/show/note/done/approve/send-back/new/assign/release/pause/watch; approvals and hand-over. Use when a task id is involved.",
		prose:       skillWork,
		owns:        []string{"work", "artifact", "grant"},
		cap:         7000,
	},
	{
		arg:         "agents",
		plugin:      "agents",
		stub:        "utena-agents",
		description: "Set up a utena workspace and start agents in it; give an agent a task and wait without blocking; read an agent's screen and answer a blocked agent; recover and clean up: workspace new/checkout/start/rm, agent new/send/wait/park/log/answer/rm.",
		prose:       skillAgents,
		owns:        []string{"agent", "workspace", "project ls", "repo ls", "host ls"},
		cap:         10300,
	},
}

// skillLeftOut are the commands, by path, that no skill teaches. A command that is neither here nor in a
// skill's owns fails TestSkillTable_EveryLeafHasOneOwner.
var skillLeftOut = []string{"completion", "config", "help", "host new", "host rm", "login", "logout", "project new", "project rm", "repo new", "repo rm", "server", "skill", "tui"}

var stubMarker = regexp.MustCompile(`(?m)^\s+utena-stub:\s*"(\d+)"\s*$`)

// command is what a caller types to load the skill.
func (s skillDef) command() string {
	if s.arg == "" {
		return "utena skill show"
	}
	return "utena skill show " + s.arg
}

func skillByArg(arg string) *skillDef {
	for i := range skills {
		if skills[i].arg == arg && arg != "" {
			return &skills[i]
		}
	}
	return nil
}

func skillNames() []string {
	var names []string
	for _, s := range skills {
		if s.arg != "" {
			names = append(names, s.arg)
		}
	}
	return names
}

// markDestructive annotates a command that deletes, stops or moves something.
func markDestructive(cmd *cobra.Command) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[destructiveKey] = "true"
	return cmd
}

func destructive(c *cobra.Command) bool {
	return c.Annotations[destructiveKey] == "true"
}

func newSkill(stderr io.Writer, env environment) *cobra.Command {
	group := &cobra.Command{Use: "skill", Short: "Show the guide for agents, or install it as an OpenCode skill"}
	groupOnly(group, stderr)
	group.AddCommand(newSkillShow(), newSkillSetup(stderr, env), newSkillRemove(stderr, env))
	return group
}

func newSkillShow() *cobra.Command {
	return &cobra.Command{
		Use:   "show [NAME]",
		Short: "Print what utena is for, or one skill: " + strings.Join(skillNames(), ", "),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			arg := ""
			if len(args) == 1 {
				arg = args[0]
			}
			if arg != "" && skillByArg(arg) == nil {
				return fmt.Errorf("no skill %q; skills: %s", arg, strings.Join(skillNames(), ", "))
			}
			for i := range skills {
				if skills[i].arg == arg {
					printf(cmd.OutOrStdout(), "%s", renderGuide(cmd.Root(), skills[i]))
				}
			}
			return nil
		},
	}
}

func newSkillSetup(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Write the OpenCode skills that point at the guides",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			paths, err := skillPaths(env)
			if err != nil {
				return skillFail(stderr, err)
			}
			existing := make([]string, len(skills))
			for i, path := range paths {
				data, err := os.ReadFile(path)
				switch {
				case errors.Is(err, os.ErrNotExist):
				case err != nil:
					return skillFail(stderr, err)
				default:
					if _, marked := stubVersion(string(data)); !marked {
						return skillFail(stderr, fmt.Errorf("%s was not made by utena; remove it first", path))
					}
					existing[i] = string(data)
				}
			}
			for i, s := range skills {
				stub := skillStub(s)
				if existing[i] != "" {
					have, _ := stubVersion(existing[i])
					want, _ := stubVersion(stub)
					if have >= want {
						printf(stderr, "utena: skill: %s is up to date\n", paths[i])
						continue
					}
				}
				if err := writeSkillFile(paths[i], []byte(stub)); err != nil {
					return skillFail(stderr, fmt.Errorf("write %s: %w", paths[i], err))
				}
				printf(stderr, "utena: skill: wrote %s\n", paths[i])
			}
			return nil
		},
	}
}

func newSkillRemove(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Remove the OpenCode skills that setup wrote",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			paths, err := skillPaths(env)
			if err != nil {
				return skillFail(stderr, err)
			}
			found, foreign := 0, error(nil)
			for _, path := range paths {
				data, err := os.ReadFile(path)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return skillFail(stderr, err)
				}
				found++
				if _, marked := stubVersion(string(data)); !marked {
					foreign = fmt.Errorf("%s was not made by utena; leaving it", path)
					continue
				}
				if err := os.Remove(path); err != nil {
					return skillFail(stderr, err)
				}
				_ = os.Remove(filepath.Dir(path))
				printf(stderr, "utena: skill: removed %s\n", path)
			}
			if foreign != nil {
				return skillFail(stderr, foreign)
			}
			if found == 0 {
				printf(stderr, "utena: skill: nothing to remove under %s\n", skillStubDir)
			}
			return nil
		},
	}
}

func skillFail(stderr io.Writer, err error) error {
	printf(stderr, "utena: skill: %v\n", err)
	return &exitCodeError{code: skillExitFailed}
}

// skillPaths are the SKILL.md paths of the OpenCode stubs, in the order of the table.
func skillPaths(env environment) ([]string, error) {
	if env.userHomeDir == nil {
		return nil, errors.New("the home directory is not known")
	}
	home, err := env.userHomeDir()
	if err != nil {
		return nil, fmt.Errorf("the home directory: %w", err)
	}
	paths := make([]string, len(skills))
	for i, s := range skills {
		paths[i] = filepath.Join(home, skillStubDir, s.stub, "SKILL.md")
	}
	return paths, nil
}

// stubVersion reads the utena-stub marker of a skill file: its number, and whether there is one.
func stubVersion(text string) (int, bool) {
	m := stubMarker.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// skillStub is the OpenCode skill file of s.
func skillStub(s skillDef) string {
	return strings.NewReplacer("{{name}}", s.stub, "{{description}}", s.description, "{{command}}", s.command()).Replace(skillStubTemplate)
}

// pluginTemplate is the Claude Code plugin skill that points at a guide.
const pluginTemplate = "---\nname: {{name}}\ndescription: {{description}}\n---\n\n" +
	"Run `{{command}}` and follow the guide it prints. The guide comes from the installed utena CLI, so it describes the commands of that version.\n\n" +
	"If `utena` is not found, or `{{command}}` fails, utena is missing or older than this plugin: tell the user to upgrade utena, and stop. If utena did not start you, use only read-only commands unless the user asks for more.\n"

// pluginSkill is the SKILL.md of s in the plugin.
func pluginSkill(s skillDef) string {
	return strings.NewReplacer("{{name}}", s.plugin, "{{description}}", s.description, "{{command}}", s.command()).Replace(pluginTemplate)
}

// writeSkillFile writes data to path through a temporary file in the same directory, synced before the rename.
func writeSkillFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".skill-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		return cleanup(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return cleanup(err)
	}
	if err := tmp.Sync(); err != nil {
		return cleanup(err)
	}
	if err := tmp.Close(); err != nil {
		return cleanup(err)
	}
	if err := os.Rename(name, path); err != nil {
		return cleanup(err)
	}
	return nil
}

// skillText is the text of s: its first block (up to the first "## " heading), then the shared preamble,
// then the rest.
func skillText(s skillDef) string {
	lead, rest, _ := strings.Cut(strings.TrimRight(s.prose, "\n"), "\n## ")
	text := strings.TrimRight(lead, "\n") + "\n\n" + strings.TrimRight(skillPreamble, "\n")
	if rest != "" {
		text += "\n\n## " + rest
	}
	return text + "\n"
}

// leaves lists the commands under cmd that run something, in name order. A command without subcommands is its own leaf.
func leaves(cmd *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	for _, c := range cmd.Commands() {
		if c.Hidden || c.Name() == "help" {
			continue
		}
		out = append(out, leaves(c)...)
	}
	if len(out) == 0 {
		return []*cobra.Command{cmd}
	}
	return out
}

// ownedLeaves are the leaves of the commands s owns.
func ownedLeaves(root *cobra.Command, s skillDef) []*cobra.Command {
	var out []*cobra.Command
	for _, path := range s.owns {
		c, _, err := root.Find(strings.Fields(path))
		if err != nil || c == root {
			continue
		}
		out = append(out, leaves(c)...)
	}
	return out
}

func leafPath(root, c *cobra.Command) string {
	return strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
}

// renderGuide is the text of s followed by two generated lines: the commands it owns that its text does not
// name, and the destructive ones among them.
func renderGuide(root *cobra.Command, s skillDef) string {
	text := skillText(s)
	named := map[*cobra.Command]bool{}
	for _, ref := range guideRefs(root, text) {
		named[ref.cmd] = true
	}
	var other, owner []string
	for _, leaf := range ownedLeaves(root, s) {
		if named[leaf] {
			continue
		}
		if destructive(leaf) {
			owner = append(owner, leafPath(root, leaf))
		} else {
			other = append(other, leafPath(root, leaf))
		}
	}
	var b strings.Builder
	b.WriteString(text)
	if len(other) > 0 || len(owner) > 0 {
		b.WriteString("\n")
	}
	if len(other) > 0 {
		b.WriteString("Other commands (`utena COMMAND --help` has the flags): " + strings.Join(other, ", ") + "\n")
	}
	if len(owner) > 0 {
		b.WriteString("For a person, destructive (only when the user asks): " + strings.Join(owner, ", ") + "\n")
	}
	return b.String()
}
