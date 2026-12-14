package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// lastVisitPath is the file that remembers when the new TUI was last closed; "" when there is no cache dir.
func lastVisitPath(env environment) string {
	if env.userCacheDir == nil {
		return ""
	}
	dir, err := env.userCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "utena", "last-visit")
}

func readLastVisit(path string) time.Time {
	if path == "" {
		return time.Time{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}
	}
	return t
}

// writeLastVisit is best effort: a cache that cannot be written only means the since line falls back to a day.
func writeLastVisit(path string, t time.Time) {
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(t.UTC().Format(time.RFC3339)+"\n"), 0o600)
}
