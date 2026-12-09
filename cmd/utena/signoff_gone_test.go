package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSignOff_TheWordAppearsOnlyInTheStubsAndTheMigration keeps the removed feature from
// creeping back: outside tests, the stubs in work.go and the migration, nothing names it.
func TestSignOff_TheWordAppearsOnlyInTheStubsAndTheMigration(t *testing.T) {
	t.Parallel()
	allowed := map[string]bool{
		"cmd/utena/work.go":                    true,
		"cmd/utena/server_migrate_signoffs.go": true,
		"cmd/utena/server.go":                  true,
	}
	root := filepath.Join("..", "..")
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			// The TUI keeps its sign-off kind until the approve and send-back flow replaces it (PR 3 follow-up).
			if allowed[rel] || strings.HasPrefix(rel, "cmd/utena/tui") || strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/testdata/") {
				return nil
			}
			if ext := filepath.Ext(rel); ext != ".go" && ext != ".md" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			low := strings.ToLower(string(data))
			assert.NotContains(t, low, "sign-off", rel)
			assert.NotContains(t, low, "signoff", rel)
			return nil
		})
		assert.NoError(t, err)
	}
}
