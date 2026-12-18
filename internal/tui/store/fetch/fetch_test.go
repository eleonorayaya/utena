package fetch_test

import (
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
)

func TestAFailedReadKeepsTheTimeOfTheLastGoodOneAndAGoodReadClearsTheError(t *testing.T) {
	var s fetch.State
	assert.NoError(t, s.Err())
	assert.True(t, s.At().IsZero())

	s = s.OK()
	at := s.At()
	assert.False(t, at.IsZero())

	s = s.Fail(errors.New("boom"))
	assert.EqualError(t, s.Err(), "boom")
	assert.Equal(t, at, s.At())

	s = s.OK()
	assert.NoError(t, s.Err())
}

func TestOfflineIsAFailedConnectionAndNothingElse(t *testing.T) {
	down := fmt.Errorf("call the server: %w", &net.OpError{Op: "dial", Err: errors.New("refused")})
	assert.True(t, fetch.State{}.Fail(down).Offline())
	assert.False(t, fetch.State{}.Fail(errors.New("500")).Offline())
	assert.False(t, fetch.State{}.Offline())
}
