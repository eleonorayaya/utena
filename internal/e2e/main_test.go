package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/norex"
)

// goEnv holds what the build needs from the real environment, read before
// norex points HOME away: the build must reuse the user's caches, not start cold.
var goEnv = map[string]string{}

func TestMain(m *testing.M) {
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH", "GOMOD").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: go env:", err)
		os.Exit(1)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 4 {
		fmt.Fprintln(os.Stderr, "e2e: unexpected go env output:", string(out))
		os.Exit(1)
	}
	for i, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOMOD"} {
		goEnv[name] = lines[i]
	}
	os.Exit(norex.Run(m))
}
