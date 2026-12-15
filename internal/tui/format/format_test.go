package format

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var now = time.Date(2026, 12, 14, 9, 12, 0, 0, time.UTC)

func TestSinceText(t *testing.T) {
	assert.Equal(t, "08:00", SinceText(now.Add(-72*time.Minute), now))
	assert.Equal(t, "22:40 yesterday", SinceText(time.Date(2026, 12, 13, 22, 40, 0, 0, time.UTC), now))
	assert.Equal(t, "Mon 7 Dec", SinceText(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC), now))
}

func TestAge(t *testing.T) {
	assert.Equal(t, "now", Age(10*time.Second))
	assert.Equal(t, "12m", Age(12*time.Minute))
	assert.Equal(t, "5h", Age(5*time.Hour))
	assert.Equal(t, "3d", Age(72*time.Hour))
}
