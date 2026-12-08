package api_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestValidateAnswer_TheTextMayRunOverSeveralLinesAndBeLong(t *testing.T) {
	t.Parallel()

	assert.NoError(t, api.ValidateAnswer(api.AnswerChanges, "Fix the intro.\n\n\tThen cut section 3."))
	assert.NoError(t, api.ValidateAnswer(api.AnswerRejected, strings.Repeat("long line ", 5000)))
	assert.NoError(t, api.ValidateAnswer(api.AnswerApproved, ""))
}

func TestValidateAnswer_TheRulesThatRemain(t *testing.T) {
	t.Parallel()

	assert.Error(t, api.ValidateAnswer(api.AnswerChanges, ""), "changes needs text")
	assert.Error(t, api.ValidateAnswer(api.AnswerRejected, " \n "), "rejected needs text")
	assert.Error(t, api.ValidateAnswer(api.AnswerApproved, " "), "blank text is not text")
	assert.Error(t, api.ValidateAnswer(api.AnswerChanges, "a\x1b[2Jb"), "an escape is refused")
	assert.Error(t, api.ValidateAnswer(api.AnswerChanges, "a\rb"), "a bare carriage return is refused")
	assert.Error(t, api.ValidateAnswer("maybe", "x"))
}
