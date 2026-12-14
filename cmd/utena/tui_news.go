package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/eleonorayaya/utena/internal/tui"
)

// newsSeenPath is the file that remembers which What's new the person read; "" when there is no cache dir.
func newsSeenPath(env environment) string {
	if env.userCacheDir == nil {
		return ""
	}
	dir, err := env.userCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "utena", "news-seen")
}

// newsStore reads the ID of the last release read and stores a new one. Writing is best effort: a cache that
// cannot be written only means the hint comes back next time.
func newsStore(path string) tui.NewsStore {
	if path == "" {
		return tui.NewsStore{}
	}
	data, _ := os.ReadFile(path)
	return tui.NewsStore{
		Seen: strings.TrimSpace(string(data)),
		MarkSeen: func(id string) {
			if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
				_ = os.WriteFile(path, []byte(id+"\n"), 0o600)
			}
		},
	}
}
