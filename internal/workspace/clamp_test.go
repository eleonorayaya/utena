package workspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClampStatus_KeepsOneToFourAndTurnsEveryOtherStatusIntoFour(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]int{1: 1, 2: 2, 3: 3, 4: 4, 5: 4, 6: 4, 8: 4, 9: 4, 20: 4, 42: 4, 97: 4, 127: 4, 255: 4} {
		assert.Equal(t, want, clampStatus(status), "status %d", status)
	}
}

func TestTurnExitCode_AStuckTurnExitsFiveLikeATimeoutAndAnUnfollowableOneExitsOne(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5, Turn{State: "stuck"}.ExitCode())
	assert.Equal(t, 5, Turn{State: "timeout"}.ExitCode())
	assert.Equal(t, 1, ExitCannotFollow)
}
