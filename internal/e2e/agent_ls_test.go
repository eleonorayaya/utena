package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// fakeRex logs every call and answers only the three reads that `agent ls` makes.
// Anything else, a `run` included, exits 97 as norex's stub does.
const fakeRex = `#!/bin/sh
printf '%s\n' "$*" >> "$(dirname "$0")/rex.log"
case " $* " in
*" block call "*) echo '{"records":[]}' ;;
*" block ls "*) echo '{"blocks":[{"block_id":"block:c1","label":"c1","flavor":"shell"}]}' ;;
*" ls --json "*) echo '{"sessions":[{"session_id":"session:s1","label":"ws1"}]}' ;;
*) exit 97 ;;
esac
`

func init() {
	add("agent ls makes no rex run for a Claude agent with a pane and no root record", func(t *testing.T, e *env) {
		dir := filepath.Join(e.tmp, "fakerex")
		require.NoError(t, os.Mkdir(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "rex"), []byte(fakeRex), 0o755))
		e.rexDir = dir
		var host model.Host
		require.NoError(t, e.Server.DB.Gorm().Where("name = ?", hostName).First(&host).Error)
		ws := model.Workspace{Name: "ws1", HostID: host.ID}
		require.NoError(t, e.Server.DB.Gorm().Create(&ws).Error)
		require.NoError(t, e.Server.DB.Gorm().Create(&model.Agent{WorkspaceID: ws.ID, Name: "c1", Kind: "claude"}).Error)

		first := e.Run("agent", "ls", "ws1")
		afterFirst := rexCalls(t, dir)
		second := e.Run("agent", "ls", "ws1")
		all := rexCalls(t, dir)

		require.Equal(t, 0, first.Code, "%s; rex calls: %q", first.Stderr, all)
		require.Equal(t, 0, second.Code, "%s; rex calls: %q", second.Stderr, all)
		assert.Contains(t, first.Stdout, "c1    claude  unknown")
		assert.Contains(t, first.Stderr, "c1 reports no status (a parked agent has none and wakes by itself)")
		for _, call := range all {
			assert.NotContains(t, strings.Fields(call), "run", "agent ls opened a window: %q", call)
		}
		var sawBlockLs, sawStatus bool
		for _, call := range all {
			sawBlockLs = sawBlockLs || strings.Contains(call, "block ls")
			sawStatus = sawStatus || strings.Contains(call, "block call") && strings.Contains(call, "program_status")
		}
		assert.True(t, sawBlockLs && sawStatus, "the case did not reach the status read: %q", all)
		assert.Equal(t, afterFirst, all[len(afterFirst):], "the second run made other calls than the first")
		assert.Len(t, all, 2*len(afterFirst))
	})
}

func rexCalls(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "rex.log"))
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}
