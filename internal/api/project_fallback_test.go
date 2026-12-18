package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestFallbackProjectPrefix(t *testing.T) {
	t.Parallel()
	taken := map[string]bool{"web": true, "p1": true}
	tests := map[string]string{
		"web-2":                     "p2",
		"web-3-4":                   "p2",
		"cart-2":                    "cart",
		"cart--":                    "cart",
		"9lives":                    "p2",
		"7":                         "p2",
		"a-very-long-name-indeed-2": "a-very-long-name-ind",
	}
	for name, want := range tests {
		got := api.FallbackProjectPrefix(name, func(p string) bool { return taken[p] })
		assert.Equal(t, want, got, name)
		require.NoError(t, api.ValidateProjectPrefix(got), name)
	}
}
