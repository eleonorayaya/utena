package bdcontract_test

import (
	"os"
	"testing"

	"github.com/eleonorayaya/utena/internal/norex"
)

func TestMain(m *testing.M) {
	os.Exit(norex.RunAllowing(m, "bd"))
}
