package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const (
	skillExitFailed = 1
	skillStubPath   = ".config/opencode/skills/utena/SKILL.md"
	rootLong        = "Drive coding agents that run in Rex panes.\n\nRun 'utena skill show' for what utena is for and when to use it."
)

// skillGuide is the guide an agent reads: what utena is for and which commands to reach for.
// skill show prints it, followed by the commands it does not name.
//
//go:embed skill.md
var skillGuide string

// skillStub is the OpenCode skill that skill setup writes: it says when to use utena and to run skill show.
//
//go:embed skill_stub.md
var skillStub string

// skillGroups are the command groups an agent works with. The guide names each, and every leaf of
// them is either in the guide or in the generated lines that follow it.
var skillGroups = []string{"agent", "artifact", "pane", "project", "work", "workspace"}

var (
	stubMarker = regexp.MustCompile(`(?m)^\s+utena-stub:\s*"(\d+)"\s*$`)
	codeSpan   = regexp.MustCompile("`([^`\n]+)`")
)

func newSkill(stderr io.Writer, env environment) *cobra.Command {
	group := &cobra.Command{Use: "skill", Short: "Show the guide for agents, or install it as an OpenCode skill"}
	groupOnly(group, stderr)
	group.AddCommand(newSkillShow(), newSkillSetup(stderr, env), newSkillRemove(stderr, env))
	return group
}

func newSkillShow() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print what utena is for and when to use it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			printf(cmd.OutOrStdout(), "%s", renderGuide(cmd.Root()))
			return nil
		},
	}
}

func newSkillSetup(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Write the OpenCode skill that points at this guide",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := skillPath(env)
			if err != nil {
				return skillFail(stderr, err)
			}
			existing, err := os.ReadFile(path)
			switch {
			case errors.Is(err, os.ErrNotExist):
			case err != nil:
				return skillFail(stderr, err)
			default:
				have, marked := stubVersion(string(existing))
				if !marked {
					return skillFail(stderr, fmt.Errorf("%s was not made by utena; remove it first", path))
				}
				want, _ := stubVersion(skillStub)
				if have >= want {
					printf(stderr, "utena: skill: %s is up to date\n", path)
					return nil
				}
			}
			if err := writeSkillFile(path, []byte(skillStub)); err != nil {
				return skillFail(stderr, fmt.Errorf("write %s: %w", path, err))
			}
			printf(stderr, "utena: skill: wrote %s\n", path)
			return nil
		},
	}
}

func newSkillRemove(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Remove the OpenCode skill that setup wrote",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			path, err := skillPath(env)
			if err != nil {
				return skillFail(stderr, err)
			}
			existing, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				printf(stderr, "utena: skill: nothing to remove at %s\n", path)
				return nil
			}
			if err != nil {
				return skillFail(stderr, err)
			}
			if _, marked := stubVersion(string(existing)); !marked {
				return skillFail(stderr, fmt.Errorf("%s was not made by utena; leaving it", path))
			}
			if err := os.Remove(path); err != nil {
				return skillFail(stderr, err)
			}
			_ = os.Remove(filepath.Dir(path))
			printf(stderr, "utena: skill: removed %s\n", path)
			return nil
		},
	}
}

func skillFail(stderr io.Writer, err error) error {
	printf(stderr, "utena: skill: %v\n", err)
	return &exitCodeError{code: skillExitFailed}
}

func skillPath(env environment) (string, error) {
	if env.userHomeDir == nil {
		return "", errors.New("the home directory is not known")
	}
	home, err := env.userHomeDir()
	if err != nil {
		return "", fmt.Errorf("the home directory: %w", err)
	}
	return filepath.Join(home, skillStubPath), nil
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

// guideRef is a `utena ...` code span of the guide: the command it names, and the tokens after it.
type guideRef struct {
	span string
	cmd  *cobra.Command
	rest []string
}

// guideRefs finds every `utena ...` code span in text and resolves the command it names. A span
// that names no command has a nil cmd.
func guideRefs(root *cobra.Command, text string) []guideRef {
	var refs []guideRef
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		tokens := splitSpan(m[1])
		if len(tokens) < 2 || tokens[0].text != "utena" {
			continue
		}
		var names []string
		i := 1
		for ; i < len(tokens); i++ {
			t := tokens[i]
			if t.quoted || strings.HasPrefix(t.text, "-") || t.text == "" || (t.text[0] >= 'A' && t.text[0] <= 'Z') {
				break
			}
			names = append(names, t.text)
		}
		ref := guideRef{span: m[1]}
		for _, t := range tokens[i:] {
			ref.rest = append(ref.rest, t.text)
		}
		if found, left, err := root.Find(names); err == nil && len(left) == 0 {
			ref.cmd = found
		}
		refs = append(refs, ref)
	}
	return refs
}

type spanToken struct {
	text   string
	quoted bool
}

// splitSpan splits a code span on spaces outside single quotes.
func splitSpan(s string) []spanToken {
	var tokens []spanToken
	var cur strings.Builder
	quoted, inQuote, has := false, false, false
	flush := func() {
		if has {
			tokens = append(tokens, spanToken{cur.String(), quoted})
		}
		cur.Reset()
		quoted, has = false, false
	}
	for _, r := range s {
		switch {
		case r == '\'':
			inQuote, quoted, has = !inQuote, true, true
		case r == ' ' && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	return tokens
}

// leaves lists the commands under cmd that run something, in name order.
func leaves(cmd *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	for _, c := range cmd.Commands() {
		if c.Hidden || c.Name() == "help" {
			continue
		}
		if len(c.Commands()) == 0 {
			out = append(out, c)
			continue
		}
		out = append(out, leaves(c)...)
	}
	return out
}

// destructive says whether a leaf stops, removes or moves something: those are listed apart.
func destructive(c *cobra.Command) bool {
	return slices.Contains([]string{"rm", "stop", "move"}, c.Name())
}

// renderGuide is the guide followed by the commands of the agent groups that it does not name.
func renderGuide(root *cobra.Command) string {
	named := map[*cobra.Command]bool{}
	for _, ref := range guideRefs(root, skillGuide) {
		named[ref.cmd] = true
	}
	var other, owner []string
	for _, group := range skillGroups {
		g, _, err := root.Find([]string{group})
		if err != nil || g == root {
			continue
		}
		for _, leaf := range leaves(g) {
			if named[leaf] {
				continue
			}
			name := strings.TrimPrefix(leaf.CommandPath(), root.Name()+" ")
			if destructive(leaf) {
				owner = append(owner, name)
			} else {
				other = append(other, name)
			}
		}
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(skillGuide, "\n"))
	b.WriteString("\n\n")
	if len(other) > 0 {
		b.WriteString("Other commands (`utena COMMAND --help` has the flags): " + strings.Join(other, ", ") + "\n")
	}
	if len(owner) > 0 {
		b.WriteString("Owner, destructive (only when the user asks): " + strings.Join(owner, ", ") + "\n")
	}
	return b.String()
}
