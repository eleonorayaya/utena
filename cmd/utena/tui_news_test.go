package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewsSeenIsKeptInTheCacheDir(t *testing.T) {
	dir := t.TempDir()
	env := environment{userCacheDir: func() (string, error) { return dir, nil }}
	seen, mark := newsSeen(env)
	assert.Equal(t, "", seen)
	mark("r1")
	seen, _ = newsSeen(env)
	assert.Equal(t, "r1", seen)
}

func TestNewsSeenWithNoCacheDirKeepsNothing(t *testing.T) {
	seen, mark := newsSeen(environment{})
	assert.Equal(t, "", seen)
	assert.Nil(t, mark)
}
