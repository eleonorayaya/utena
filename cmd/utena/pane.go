package main

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/exitcode"
)

// newPane is what is left of the pane group: a hidden stub that refuses every call with
// exit 2 and names the replacement. It takes no flag and no subcommand, so whatever the old
// scripts passed ends in this message.
func newPane(stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:                "pane",
		Hidden:             true,
		DisableFlagParsing: true,
		Run:                func(*cobra.Command, []string) {},
		RunE: func(*cobra.Command, []string) error {
			return exitWith(stderr, exitcode.Usage, "pane was removed; read an agent's screen with agent log WS.NAME and answer a blocked agent with agent answer WS.NAME TEXT")
		},
	}
}
