package fetch_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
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

func TestOfflineCases(t *testing.T) {
	timeout := &url.Error{Op: "Get", URL: "http://x", Err: os.ErrDeadlineExceeded}
	for name, c := range map[string]struct {
		err     error
		offline bool
	}{
		"connection refused": {tuitest.ClosedPortError(), true},
		"refused, wrapped":   {fmt.Errorf("call: %w", syscall.ECONNREFUSED), true},
		"client timeout":     {fmt.Errorf("call: %w", timeout), true},
		"dns failure":        {fmt.Errorf("call: %w", &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}), true},
		"context deadline":   {fmt.Errorf("call: %w", context.DeadlineExceeded), true},
		"server error":       {errors.New("500 internal server error"), false},
		"canceled":           {context.Canceled, false},
		"no error":           {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.offline, fetch.State{}.Fail(c.err).Offline())
		})
	}
}
