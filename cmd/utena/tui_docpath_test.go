package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTUIDocPath_AppliesTheLinkTable(t *testing.T) {
	t.Parallel()

	const home, cwd = "/home/user", "/work/area"
	tests := []struct {
		name, link, path, reason string
	}{
		{"absolute", "/abs/path/x.md", "/abs/path/x.md", ""},
		{"absolute with dots is cleaned", "/abs/a/../x.md", "/abs/x.md", ""},
		{"home", "~/notes/x.md", "/home/user/notes/x.md", ""},
		{"home of another user", "~other/x.md", "", tuiDocNotPath},
		{"bare tilde", "~", "", tuiDocNotPath},
		{"relative", "docs/x.md", "/work/area/docs/x.md", ""},
		{"dot", "./x.md", "/work/area/x.md", ""},
		{"dot dot", "../x.md", "/work/x.md", ""},
		{"file url", "file:///abs/x.md", "/abs/x.md", ""},
		{"file url upper case scheme", "FILE:///abs/x.md", "/abs/x.md", ""},
		{"file url decodes %20", "file:///a%20b.md", "/a b.md", ""},
		{"file url refuses %2F", "file:///a%2Fb.md", "", tuiDocNotPath},
		{"file url refuses %25", "file:///a%2520b.md", "", tuiDocNotPath},
		{"file url with a host", "file://host/x.md", "", tuiDocNotPath},
		{"file url with one slash", "file:/x.md", "", tuiDocNotPath},
		{"https", "https://example.invalid/x.md", "", tuiDocNotPath},
		{"http", "http://example.invalid/x.md", "", tuiDocNotPath},
		{"mailto", "mailto:x.md", "", tuiDocNotPath},
		{"colon inside a path", "docs/a:b.md", "/work/area/docs/a:b.md", ""},
		{"literal percent in a plain path", "docs/100%.md", "/work/area/docs/100%.md", ""},
		{"fragment", "plan.md#rules", "", tuiDocNotMD},
		{"query", "plan.md?x=1", "", tuiDocNotMD},
		{"no suffix", "docs/plan", "", tuiDocNotMD},
		{"txt", "docs/plan.txt", "", tuiDocNotMD},
		{"upper case suffix", "docs/PLAN.MD", "/work/area/docs/PLAN.MD", ""},
		{"only a suffix", ".md", "", tuiDocNotMD},
		{"empty", "", "", tuiDocNotPath},
		{"newline", "docs/a\nb.md", "", tuiDocNotPath},
		{"escape", "docs/a\x1bb.md", "", tuiDocNotPath},
		{"delete", "docs/a\x7fb.md", "", tuiDocNotPath},
		{"bidirectional override", "docs/a\xe2\x80\xaeb.md", "", tuiDocNotPath},
		{"c1 control", "docs/a\xc2\x85b.md", "", tuiDocNotPath},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path, reason := tuiDocPath(tt.link, home, cwd)
			assert.Equal(t, tt.path, path)
			assert.Equal(t, tt.reason, reason)
		})
	}
}

func TestTUIDocPath_NeedsAHomeAndAStartDirectoryForTheFormsThatUseThem(t *testing.T) {
	t.Parallel()

	_, reason := tuiDocPath("~/x.md", "", "/work")
	assert.Equal(t, tuiDocNotPath, reason)
	_, reason = tuiDocPath("x.md", "/home/user", "")
	assert.Equal(t, tuiDocNotPath, reason)
	path, reason := tuiDocPath("/x.md", "", "")
	assert.Equal(t, "/x.md", path)
	assert.Empty(t, reason)
}

func TestTUIMiddleCut_NeverCutsTheFileName(t *testing.T) {
	t.Parallel()

	const path = "/home/user/projects/long/directory/names/login-plan.md"
	assert.Equal(t, path, tuiMiddleCut(path, 80))
	for w := 14; w < len(path); w++ {
		cut := tuiMiddleCut(path, w)
		assert.LessOrEqual(t, len([]rune(cut)), w, "width %d: %q", w, cut)
		assert.True(t, filepath.Base(cut) == "login-plan.md", "width %d: %q", w, cut)
	}
	assert.Equal(t, "/home/us…y/names/login-plan.md", tuiMiddleCut(path, 30))
	assert.Equal(t, "login-plan.md", tuiMiddleCut(path, 5))
	assert.Equal(t, "x.md", tuiMiddleCut("x.md", 2))
}

func TestReadLocalDoc_ReadsPlainFilesAndRefusesTheRest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, data, 0o644))
		return path
	}
	plain := write("plain.md", []byte("# hi\n"))
	upper := write("UPPER.MD", []byte("# up\n"))
	txt := write("notes.txt", []byte("text"))
	edge := write("edge.md", bytes.Repeat([]byte("a"), tuiDocLimit))
	over := write("over.md", bytes.Repeat([]byte("a"), tuiDocLimit+1))
	denied := write("denied.md", []byte("secret"))
	require.NoError(t, os.Chmod(denied, 0))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "dir.md"), 0o755))
	fifo := filepath.Join(dir, "fifo.md")
	require.NoError(t, syscall.Mkfifo(fifo, 0o644))
	toMD := filepath.Join(dir, "link.md")
	require.NoError(t, os.Symlink(plain, toMD))
	toTxt := filepath.Join(dir, "x.md")
	require.NoError(t, os.Symlink(txt, toTxt))
	dangling := filepath.Join(dir, "dangling.md")
	require.NoError(t, os.Symlink(filepath.Join(dir, "gone.md"), dangling))
	ctx := context.Background()

	got, err := readLocalDoc(ctx, plain)
	require.NoError(t, err)
	assert.Equal(t, "# hi\n", string(got))

	got, err = readLocalDoc(ctx, upper)
	require.NoError(t, err)
	assert.Equal(t, "# up\n", string(got))

	got, err = readLocalDoc(ctx, toMD)
	require.NoError(t, err)
	assert.Equal(t, "# hi\n", string(got))

	got, err = readLocalDoc(ctx, edge)
	require.NoError(t, err)
	assert.Len(t, got, tuiDocLimit)

	_, err = readLocalDoc(ctx, over)
	assert.Equal(t, tuiDocTooLarge{size: tuiDocLimit + 1}, err)

	_, err = readLocalDoc(ctx, toTxt)
	assert.ErrorIs(t, err, errDocNotMD)

	_, err = readLocalDoc(ctx, filepath.Join(dir, "dir.md"))
	assert.ErrorIs(t, err, errDocNotRegular)

	_, err = readLocalDoc(ctx, fifo)
	assert.ErrorIs(t, err, errDocNotRegular)

	_, err = readLocalDoc(ctx, filepath.Join(dir, "missing.md"))
	assert.ErrorIs(t, err, errDocNotFound)

	_, err = readLocalDoc(ctx, dangling)
	assert.ErrorIs(t, err, errDocNotFound)

	if os.Geteuid() != 0 {
		_, err = readLocalDoc(ctx, denied)
		assert.ErrorIs(t, err, errDocDenied)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = readLocalDoc(cancelled, plain)
	assert.ErrorIs(t, err, context.Canceled)
}
