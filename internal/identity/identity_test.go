package identity_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/identity"
)

func TestSigner_CheckJudgesATokenAgainstTheSessionTheServerHolds(t *testing.T) {
	s := identity.NewSigner("k1k1k1k1k1k1k1k1k1k1k1k1k1k1k1k1")
	tok := s.Token("ws", "a", "sess-1")

	assert.Equal(t, identity.OK, s.Check("ws", "a", "sess-1", tok))
	assert.Equal(t, identity.Missing, s.Check("ws", "a", "sess-1", ""))
	assert.Equal(t, identity.Wrong, s.Check("ws", "b", "sess-1", tok), "another agent's name")
	assert.Equal(t, identity.Wrong, s.Check("other", "a", "sess-1", tok), "another workspace")
	assert.Equal(t, identity.Wrong, s.Check("ws", "a", "sess-2", tok), "a recorded session change kills the token")
	assert.Equal(t, identity.Wrong, s.Check("ws", "a", "", tok), "an agent with no session has no token")
	assert.Equal(t, identity.Wrong, s.Check("ws", "a", "sess-1", tok+"0"))
	assert.Equal(t, identity.Wrong, identity.NewSigner("k2k2k2k2k2k2k2k2k2k2k2k2k2k2k2k2").Check("ws", "a", "sess-1", tok), "another key")
}
