package database_test

import (
	"log/slog"
	"strings"
	"sync"
)

type captureLog struct {
	mu    sync.Mutex
	lines []string
}

func (c *captureLog) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, string(p))
	return len(p), nil
}

func (c *captureLog) logger() *slog.Logger { return slog.New(slog.NewTextHandler(c, nil)) }

func (c *captureLog) count(msg, attr string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, l := range c.lines {
		if strings.Contains(l, msg) && strings.Contains(l, attr) {
			n++
		}
	}
	return n
}
