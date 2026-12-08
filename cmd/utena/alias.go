package main

import (
	"strings"

	"github.com/spf13/cobra"
)

// renamedCommand returns a second copy of a command that answers to its old name.
// The copy is hidden from help and completion, runs exactly as the renamed command,
// and first prints one line on stderr naming the replacement, so scripts keep
// working for one release: "utena: agent run is now agent new".
func renamedCommand(build func() *cobra.Command, oldName, oldPath, newPath string) *cobra.Command {
	c := build()
	c.Use = oldName + strings.TrimPrefix(c.Use, c.Name())
	c.Hidden = true
	run := c.RunE
	c.RunE = func(cmd *cobra.Command, args []string) error {
		warnRenamed(cmd, oldPath, newPath)
		return run(cmd, args)
	}
	return c
}

func warnRenamed(cmd *cobra.Command, old, replacement string) {
	printf(cmd.ErrOrStderr(), "utena: %s is now %s\n", old, replacement)
}

// hideRenamedFlag keeps a flag that was renamed working but out of help and completion.
func hideRenamedFlag(cmd *cobra.Command, name string) {
	_ = cmd.Flags().MarkHidden(name)
}
