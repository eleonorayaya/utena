package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestValidateProjectPrefix(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"a", "ut", "p1", "my-proj", "abcdefghijklmnopqrst", "a-b-c"} {
		assert.NoError(t, api.ValidateProjectPrefix(ok), ok)
	}
	for _, bad := range []string{"", "1a", "-a", "A", "a_b", "a b", "a-", "a-1", "ab-42", "abcdefghijklmnopqrstu", "a:b"} {
		assert.Error(t, api.ValidateProjectPrefix(bad), bad)
	}
}

func TestDefaultProjectPrefixIsTheNameAndUtenaIsUt(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "ut", api.DefaultProjectPrefix("utena"))
	assert.Equal(t, "alpha", api.DefaultProjectPrefix("alpha"))
}
