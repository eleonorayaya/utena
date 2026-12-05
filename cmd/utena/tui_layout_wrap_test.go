package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTUIWrapWords_BreaksLongWordsByWidthNotAtHyphens(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"a b", "c"}, tuiWrapWords("a b c", 3))
	assert.Equal(t, []string{"file:", "/tmp/claude-", "501/x.md"}, tuiWrapWords("file: /tmp/claude-501/x.md", 12))
	assert.Equal(t, []string{"abcd", "efgh", "ij"}, tuiWrapWords("abcdefghij", 4))
	assert.Empty(t, tuiWrapWords("   ", 10))
}
