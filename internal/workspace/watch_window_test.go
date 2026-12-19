package workspace

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLeaseMinutes_IsTheStuckWindowRoundedUpPlusOne(t *testing.T) {
	t.Parallel()

	tests := []struct {
		stuck time.Duration
		want  int
	}{
		{time.Millisecond, 2},
		{30 * time.Second, 2},
		{time.Minute, 2},
		{90 * time.Second, 3},
		{DefaultStuck, 13},
	}
	for _, tc := range tests {
		assert.Equal(t, tc.want, leaseMinutes(tc.stuck), tc.stuck.String())
	}
}
