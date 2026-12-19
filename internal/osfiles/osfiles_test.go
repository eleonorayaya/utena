package osfiles_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/eleonorayaya/utena/internal/osfiles"
)

func TestOS_ReadFileReturnsTheContentAndAnErrorForAMissingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "a1")
	if err := os.WriteFile(path, []byte("kind=crush\nid=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := osfiles.OS{}.ReadFile(context.Background(), path)
	if err != nil || got != "kind=crush\nid=\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := (osfiles.OS{}).ReadFile(context.Background(), path+"x"); err == nil {
		t.Fatal("a missing file read without an error")
	}
}
