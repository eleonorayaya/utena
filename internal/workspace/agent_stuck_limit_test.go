package workspace

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const maxDuration = time.Duration(math.MaxInt64)

func TestStuckLimit(t *testing.T) {
	t.Parallel()

	edge := time.Duration(math.MaxInt64 / bgFactor)
	tests := []struct {
		name  string
		stuck time.Duration
		work  bool
		want  time.Duration
	}{
		{"no work keeps the flag", DefaultStuck, false, DefaultStuck},
		{"no work keeps a huge flag", maxDuration, false, maxDuration},
		{"work widens the default to four hours", DefaultStuck, true, 4 * time.Hour},
		{"work widens a short flag", 100 * time.Millisecond, true, 2 * time.Second},
		{"just under the boundary multiplies", edge - 1, true, (edge - 1) * bgFactor},
		{"at the boundary multiplies", edge, true, edge * bgFactor},
		{"above the boundary is capped, never negative", edge + 1, true, maxDuration},
		{"the largest flag is capped", maxDuration, true, maxDuration},
	}
	for _, tc := range tests {
		got := stuckLimit(tc.stuck, tc.work)
		assert.Equal(t, tc.want, got, tc.name)
		assert.Positive(t, int64(got), tc.name)
	}
}
