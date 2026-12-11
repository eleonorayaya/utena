package main

import "github.com/spf13/cobra"

const (
	rootLong = "Drive coding agents that run in Rex panes.\n\nSkills for agents come with the utena plugin (plugins/utena/skills)."
	// destructiveKey is the cobra annotation of a command that deletes, stops or moves something.
	destructiveKey = "utena/destructive"
)

// markDestructive annotates a command that deletes, stops or moves something.
func markDestructive(cmd *cobra.Command) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[destructiveKey] = "true"
	return cmd
}
