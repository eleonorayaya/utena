package artifact

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRemapBetween(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		before, after string
		from, to      int
		wantFrom      int
		wantTo        int
		ok            bool
	}{
		{"same", "a\nb\nc\n", "a\nb\nc\n", 2, 3, 2, 3, true},
		{"inserted above", "a\nb\nc\n", "x\ny\na\nb\nc\n", 2, 3, 4, 5, true},
		{"changed line", "a\nb\nc\n", "a\nB\nc\n", 1, 3, 0, 0, false},
		{"neighbour changed", "a\nb\nc\n", "a\nB\nc\n", 3, 3, 3, 3, true},
		{"removed", "a\nb\nc\n", "a\nc\n", 2, 2, 0, 0, false},
		{"no trailing newline", "a\nb", "a\nb\n", 2, 2, 2, 2, true},
		{"beyond", "a\n", "a\n", 1, 4, 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			from, to, ok := remapBetween(tc.before, tc.after)(tc.from, tc.to)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, []int{tc.wantFrom, tc.wantTo}, []int{from, to})
		})
	}
}
