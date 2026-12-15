package main

import (
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/workspace"
)

var (
	ocHome                = "/home/test"
	wantOpenCodeScript, _ = workspace.OpenCode{}.Launch("", "", "", "", workspace.LaunchOptions{})
)

var ocSessionID = regexp.MustCompile("^ses_[0-9a-f]{32}$")

// withoutSession checks the --session argument of an OpenCode launch and replaces its id with "ID".
func withoutSession(t *testing.T, tail []string) []string {
	t.Helper()
	require.Greater(t, len(tail), 5, "tail %q", tail)
	equal(t, "--session", tail[4])
	require.Regexp(t, ocSessionID, tail[5])
	out := slices.Clone(tail)
	out[5] = "ID"
	return out
}

func testLocal() workspace.Local {
	return workspace.Local{Home: ocHome}
}
