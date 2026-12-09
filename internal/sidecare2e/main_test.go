package sidecare2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/norex"
)

func TestMain(m *testing.M) {
	for _, name := range []string{"GOMODCACHE", "GOCACHE"} {
		if out, err := exec.Command("go", "env", name).Output(); err == nil {
			_ = os.Setenv(name, strings.TrimSpace(string(out)))
		}
	}
	os.Exit(norex.RunAllowing(m, "bd"))
}
