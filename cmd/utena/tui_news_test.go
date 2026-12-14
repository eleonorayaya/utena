package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewsStoreRemembersTheReadRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "news-seen")
	s := newsStore(path)
	assert.Equal(t, "", s.Seen)
	s.MarkSeen("r1")
	assert.Equal(t, "r1", newsStore(path).Seen)
	assert.Equal(t, "", newsStore("").Seen)
	assert.Nil(t, newsStore("").MarkSeen)
}
