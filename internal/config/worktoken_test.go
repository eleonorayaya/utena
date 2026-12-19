package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureWorkToken_MakesA64HexTokenWithMode0600AndLeavesAnExistingOneAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	require.NoError(t, EnsureWorkToken(dir))
	first, err := os.ReadFile(WorkTokenPath(dir))
	require.NoError(t, err)
	assert.Regexp(t, "^[0-9a-f]{64}\n$", string(first))
	info, err := os.Stat(WorkTokenPath(dir))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.NoError(t, EnsureWorkToken(dir))
	again, err := os.ReadFile(WorkTokenPath(dir))
	require.NoError(t, err)
	assert.Equal(t, first, again)

	entries, err := os.ReadDir(filepath.Join(dir, ".beads"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temp file is left behind")
}

func TestEnsureWorkToken_AFileMadeByHandIsKeptByteForByte(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".beads"), 0o700))
	mine := "one-token-of-my-own-that-is-long-enough-123456\nsecond\n"
	require.NoError(t, os.WriteFile(WorkTokenPath(dir), []byte(mine), 0o600))

	require.NoError(t, EnsureWorkToken(dir))

	got, err := os.ReadFile(WorkTokenPath(dir))
	require.NoError(t, err)
	assert.Equal(t, mine, string(got))
}

func TestEnsureWorkToken_CreationsRacingLeaveOneTokenEveryoneReads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const n = 24
	tokens := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if errs[i] = EnsureWorkToken(dir); errs[i] == nil {
				tokens[i], errs[i] = ReadWorkToken(dir)
			}
		}()
	}
	close(start)
	wg.Wait()

	for i := range n {
		require.NoError(t, errs[i])
		assert.Equal(t, tokens[0], tokens[i])
	}
	assert.Len(t, tokens[0], 64)
	entries, err := os.ReadDir(filepath.Join(dir, ".beads"))
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestReadWorkToken_AMissingEmptyShortOrSpacedFileIsNotReady(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]*string{
		"missing": nil,
		"empty":   ptr(""),
		"short":   ptr("0123456789\n"),
		"spaced":  ptr("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bbbb\n"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if content != nil {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, ".beads"), 0o700))
				require.NoError(t, os.WriteFile(WorkTokenPath(dir), []byte(*content), 0o600))
			}
			_, err := ReadWorkToken(dir)
			assert.Error(t, err)
		})
	}
}

func TestReadWorkToken_ReadsTheFileOnEveryCallSoAReplacedFileTakesEffect(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, EnsureWorkToken(dir))
	first, err := ReadWorkToken(dir)
	require.NoError(t, err)

	replaced := "ffffffffffffffffffffffffffffffffffffffffffffffff\n"
	require.NoError(t, os.WriteFile(WorkTokenPath(dir), []byte(replaced), 0o600))

	second, err := ReadWorkToken(dir)
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
	assert.Equal(t, "ffffffffffffffffffffffffffffffffffffffffffffffff", second)
}

func ptr(s string) *string { return &s }
