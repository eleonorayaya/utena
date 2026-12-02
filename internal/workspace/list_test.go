package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func runListScript(t *testing.T, home string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", workspace.ListScript, "sh")
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestListScript_PrintsDirectoriesWithDocs(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	root := filepath.Join(home, "utena", "workspaces")
	for _, d := range []string{"alpha/docs", "nodocs", ".hidden/docs", "filedocs", "has space/docs", "a\nb/docs", "Upper/docs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "filedocs", "docs"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if out := runListScript(t, home); out != "utena-ls-begin\nalpha\nutena-ls-end\n" {
		t.Fatalf("out %q", out)
	}
}

func TestListScript_MissingWorkspacesDirectoryIsEmpty(t *testing.T) {
	t.Parallel()

	if out := runListScript(t, t.TempDir()); out != "utena-ls-begin\nutena-ls-end\n" {
		t.Fatalf("out %q", out)
	}
}
