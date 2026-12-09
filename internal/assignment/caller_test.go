package assignment_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/assignment"
)

func TestCaller_TokenModeWithAUsernameIsThatPerson(t *testing.T) {
	t.Parallel()
	s := assignment.NewService(nil, nil, nil, nil, nil, nil, nil, nil)

	c, err := s.Caller(api.WithUsername(context.Background(), "ann"), "")

	require.NoError(t, err)
	assert.Equal(t, assignment.Caller{Actor: "person:ann"}, c)
}

func TestCaller_NoHeaderAndNoNameIsTheOwnerAsBefore(t *testing.T) {
	t.Parallel()
	s := assignment.NewService(nil, nil, nil, nil, nil, nil, nil, nil)

	c, err := s.Caller(context.Background(), "")

	require.NoError(t, err)
	assert.Equal(t, assignment.Owner, c)
}

func TestCaller_AnOIDCSubjectWinsOverAUsernameThatIsNotItsOwn(t *testing.T) {
	t.Parallel()
	s := assignment.NewService(nil, nil, nil, nil, nil, nil, nil, nil)
	ctx := api.WithUsername(api.WithSubject(context.Background(), "sub-1"), "alice")

	c, err := s.Caller(ctx, "")

	require.NoError(t, err)
	assert.Equal(t, assignment.Caller{Actor: "person:alice"}, c)
}

func TestCaller_AnAgentHeaderIsCheckedBeforeAnyUsername(t *testing.T) {
	t.Parallel()
	s := assignment.NewService(nil, nil, nil, nil, nil, nil, nil, nil)

	_, err := s.Caller(api.WithUsername(context.Background(), "ann"), "not a header")

	require.Error(t, err)
}
