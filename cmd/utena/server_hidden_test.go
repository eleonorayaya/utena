package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestServerHelp_HidesBDAndTheSixDoltFlagsButKeepsWorkDir(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runWithEnv(t, envWith(t, nil), "server", "--help")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "--work-dir")
	for _, hidden := range []string{"--work-host", "--work-port", "--work-serve-addr", "--work-shared-dir", "--work-init-timeout", "--work-timeout"} {
		assert.NotContains(t, stdout, hidden)
	}
	assert.NotContains(t, stdout, "Run bd serve")
	assert.NotContains(t, stdout, "  bd ")
}

func TestServerBD_StillRunsWhenNamedAlthoughHidden(t *testing.T) {
	t.Parallel()
	s := newBDSidecar(t, nil)
	s.prepared(t)

	code, _, stderr := runWithEnv(t, s.env, "server", "bd")

	assert.Equal(t, 0, code, stderr)
	assert.Len(t, s.calls, 1)
}
