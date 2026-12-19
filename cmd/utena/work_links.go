package main

import (
	"io"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
)

// printLinks prints the links block of work show: nothing when there are none.
func printLinks(out io.Writer, links []string) {
	if len(links) == 0 {
		return
	}
	printf(out, "links:\n")
	for _, l := range links {
		printf(out, "  %s\n", strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, l))
	}
}

// validateLinkFlags checks the links given with --link and --no-link.
func validateLinkFlags(cmd *cobra.Command, step string, links ...string) error {
	if err := api.ValidateLinks(links); err != nil {
		return workUsage(cmd, step, "%v", err)
	}
	return nil
}
