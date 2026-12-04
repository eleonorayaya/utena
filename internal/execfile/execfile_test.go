package execfile_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/execfile"
)

func TestWrite_AFileWrittenWhileOthersForkRunsWithoutTextFileBusy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 8 {
				path := filepath.Join(dir, strings.Repeat("x", i+1)+strconv.Itoa(j))
				require.NoError(t, execfile.Write(path, []byte("#!/bin/sh\necho ok\n")))
				out, err := exec.Command(path).Output()
				require.NoError(t, err)
				assert.Equal(t, "ok\n", string(out))
			}
		}()
	}
	wg.Wait()
}

func TestWrite_TheFileIsPrivateAndExecutable(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "x")

	require.NoError(t, execfile.Write(path, []byte("#!/bin/sh\n")))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}
