package workspace_test

import (
	"os"
	"testing"

	"github.com/eleonorayaya/utena/internal/norex"
)

func TestMain(m *testing.M) {
	os.Exit(norex.Run(m))
}
