package dirobjects_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/dirobjects"
)

func TestDir_PutGetDeleteAndPermissions(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "artifacts")
	d, err := dirobjects.New(root)
	require.NoError(t, err)
	ctx := context.Background()

	require.NoError(t, d.Put(ctx, "abc123", strings.NewReader("hello"), 5, "text/plain"))
	r, err := d.Get(ctx, "abc123")
	require.NoError(t, err)
	b, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	assert.Equal(t, "hello", string(b))

	dirInfo, err := os.Stat(root)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	fileInfo, err := os.Stat(filepath.Join(root, "abc123"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())

	require.NoError(t, d.Delete(ctx, "abc123"))
	require.NoError(t, d.Delete(ctx, "abc123"), "deleting a missing key is success")
	_, err = d.Get(ctx, "abc123")
	assert.ErrorIs(t, err, artifact.ErrNoObject)
	require.NoError(t, d.Ready(ctx))
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestDir_AFailedPutLeavesNoFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	d, err := dirobjects.New(root)
	require.NoError(t, err)

	assert.Error(t, d.Put(context.Background(), "abc", failing{}, 5, ""))

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestDir_RefusesAKeyThatCouldLeaveTheRoot(t *testing.T) {
	t.Parallel()
	d, err := dirobjects.New(t.TempDir())
	require.NoError(t, err)
	for _, key := range []string{"../x", "a/b", "", ".hidden"} {
		assert.Error(t, d.Put(context.Background(), key, strings.NewReader("x"), 1, ""), key)
	}
}
