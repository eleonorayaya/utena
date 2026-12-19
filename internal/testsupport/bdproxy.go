package testsupport

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// StopBDProxies stops, when the test ends, the bd db-proxy-child processes that served projects under dir.
// bd starts one per project, with no idle timeout, and never stops it; it records its pid in proxy.pid in
// its root. Cleanups run in reverse order, so call this before starting anything that uses dir.
// It finds them by those files and not by process name: pkill cannot list processes in a sandbox, and
// fails there without a word.
func StopBDProxies(t testing.TB, dir string) {
	t.Helper()
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != "proxy.pid" {
				return nil
			}
			var rec struct {
				PID int `json:"pid"`
			}
			if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &rec) == nil && rec.PID > 1 {
				_ = syscall.Kill(rec.PID, syscall.SIGKILL)
			}
			return nil
		})
	})
}
