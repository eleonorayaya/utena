package sidecare2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/norex"
)

// TestMain lets the real bd run (this package starts it on purpose) and keeps
// the Go caches where they are, since norex moves HOME.
func TestMain(m *testing.M) {
	for _, name := range []string{"GOMODCACHE", "GOCACHE"} {
		if out, err := exec.Command("go", "env", name).Output(); err == nil {
			_ = os.Setenv(name, strings.TrimSpace(string(out)))
		}
	}
	os.Exit(norex.RunAllowing(m, "bd"))
}
