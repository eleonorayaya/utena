package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// guardWords are the words a section heading carries when it may name a destructive command.
const guardWords = "only when the user"

// skillDef is one skill of the utena plugin: its folder under plugins/utena/skills, what it is for, the
// commands it owns and the most bytes its text may take.
type skillDef struct {
	dir         string
	description string
	owns        []string // command paths; a path with children owns all its leaves
	cap         int
}

var skills = []skillDef{
	{
		dir:         "guide",
		description: "utena runs coding agents in terminal panes and tracks their work as items. Use it when the user mentions utena or a work item id (like ut-abc), when your brief says to take, note, finish or wait on a utena task, or when you must start, watch or answer another agent. Not for ordinary coding that involves none of these.",
		owns:        []string{"whoami"},
		cap:         3500,
	},
	{
		dir:         "work",
		description: "Take, note, finish, create, assign and watch utena work items (goals, tasks): work take/show/note/done/approve/send-back/new/assign/release/pause/watch; reviews. Use when a task id is involved.",
		owns:        []string{"work", "artifact", "comment", "grant"},
		cap:         10950,
	},
	{
		dir:         "agents",
		description: "Set up a utena workspace and start agents in it; give an agent a task and wait without blocking; read an agent's screen and answer a blocked agent; recover and clean up: workspace new/checkout/start/rm, agent new/send/park/log/rm.",
		owns:        []string{"agent", "workspace", "project ls", "repo ls", "host ls"},
		cap:         13800,
	},
}

// skillLeftOut are the commands, by path, that no skill teaches. A command that is neither here nor in a
// skill's owns fails TestSkillTable_EveryLeafHasOneOwner.
var skillLeftOut = []string{"completion", "config", "help", "host new", "host rm", "login", "logout", "project edit", "project new", "project rm", "repo new", "repo rm", "server", "tui"}

func destructive(c *cobra.Command) bool {
	return c.Annotations[destructiveKey] == "true"
}

// skillFile is the SKILL.md of s in the repository.
func skillFile(s skillDef) string {
	return filepath.Join("..", "..", "plugins", "utena", "skills", s.dir, "SKILL.md")
}

// skillText is the text of s below its frontmatter, which is all an agent reads.
func skillText(s skillDef) string {
	data, err := os.ReadFile(skillFile(s))
	if err != nil {
		panic(err)
	}
	_, body, ok := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	if !ok {
		panic(skillFile(s) + " has no frontmatter")
	}
	return strings.TrimLeft(body, "\n")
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

func TestSkillTable_TheFilesAreWhereTheTableSaysAndNothingElseIsThere(t *testing.T) {
	t.Parallel()

	var want []string
	for _, s := range skills {
		want = append(want, s.dir)
	}
	entries, err := os.ReadDir(filepath.Join("..", "..", "plugins", "utena", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(want)
	equal(t, want, got)
}
