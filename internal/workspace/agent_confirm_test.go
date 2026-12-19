package workspace

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestConfirmWindow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		stuck time.Duration
		want  time.Duration
	}{
		{0, 30 * time.Second},
		{100 * time.Millisecond, 100 * time.Millisecond},
		{5 * time.Second, 5 * time.Second},
		{30 * time.Second, 30 * time.Second},
		{5 * time.Minute, 30 * time.Second},
		{DefaultStuck, 30 * time.Second},
	}
	for _, tc := range tests {
		assert.Equal(t, tc.want, confirmWindow(tc.stuck), "--stuck %s", tc.stuck)
	}
}
