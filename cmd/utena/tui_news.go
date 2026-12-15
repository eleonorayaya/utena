package main

import (
	"os"
	"path/filepath"
	"strings"
)

// newsSeen reads the ID of the What's new release the person last read, and returns the function that stores a
// new one, in a small file in the cache dir. Writing is best effort: a cache that cannot be written only means
// the hint comes back next time. With no cache dir nothing is kept.
func newsSeen(env environment) (string, func(id string)) {
	if env.userCacheDir == nil {
		return "", nil
	}
	dir, err := env.userCacheDir()
	if err != nil || dir == "" {
		return "", nil
	}
	path := filepath.Join(dir, "utena", "news-seen")
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data)), func(id string) {
		if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
			_ = os.WriteFile(path, []byte(id+"\n"), 0o600)
		}
	}
}
