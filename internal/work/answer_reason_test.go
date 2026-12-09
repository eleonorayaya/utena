package work

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnswerReason_AShortTextIsTheWholeReason(t *testing.T) {
	t.Parallel()

	reason, full := answerReason("approved", "")
	assert.Equal(t, "approved", reason)
	assert.False(t, full)
	reason, full = answerReason("changes", "fix the intro")
	assert.Equal(t, "changes: fix the intro", reason)
	assert.False(t, full)
}

func TestAnswerReason_ALongOrMultiLineTextIsCutToTheFirstLineAndPointsToTheNotes(t *testing.T) {
	t.Parallel()

	reason, full := answerReason("changes", "first line\nsecond line")
	assert.Equal(t, "changes: first line"+answerNoteSuffix, reason)
	assert.True(t, full)

	reason, full = answerReason("changes", strings.Repeat("long ", 100))
	assert.True(t, full)
	assert.LessOrEqual(t, len([]rune(reason)), answerReasonMax)
	assert.True(t, strings.HasSuffix(reason, answerNoteSuffix))
}
