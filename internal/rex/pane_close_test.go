package rex_test

import (
	"context"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestClient_CloseBlockTakesTheBlockAsAnArgument(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	err := rex.NewClient(runner).CloseBlock(context.Background(), rex.Target{Session: "work", Server: "h"}, "p1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--autostart=false", "-S", "h", "block", "close", "-s", "work", "p1"}
	if got := runner.Calls()[0]; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
