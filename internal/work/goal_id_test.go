package work_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/work"
)

type scripted struct {
	mu    sync.Mutex
	calls [][]string
	reply func(args []string) ([]byte, error)
}

func (s *scripted) Run(_ context.Context, _ string, args []string) ([]byte, error) {
	s.mu.Lock()
	s.calls = append(s.calls, args)
	s.mu.Unlock()
	return s.reply(args)
}

func counter(prefix string) func(context.Context, string) (string, error) {
	var mu sync.Mutex
	n := 0
	return func(context.Context, string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		n++
		return prefix + "-" + string(rune('0'+n)), nil
	}
}

func TestClient_NewGoalCreatesUnderTheNumberTheCounterGave(t *testing.T) {
	t.Parallel()
	r := &scripted{reply: func(args []string) ([]byte, error) { return []byte(argValue(args, "--id=") + "\n"), nil }}
	c := work.NewClient(r, time.Minute).WithGoalIDs(counter("alpha"))

	id, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "alpha-1", id)
	require.Len(t, r.calls, 1)
	assert.Equal(t, []string{"create", "--title=T", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent", "--id=alpha-1"}, r.calls[0])
}

func TestClient_NewGoalTakesTheNextNumberWhenBdSaysTheIdExists(t *testing.T) {
	t.Parallel()
	r := &scripted{reply: func(args []string) ([]byte, error) {
		if argValue(args, "--id=") == "alpha-1" {
			return nil, &bd.ExitError{Status: 1, Stderr: "already exists", Code: "already_exists"}
		}
		return []byte(argValue(args, "--id=") + "\n"), nil
	}}
	c := work.NewClient(r, time.Minute).WithGoalIDs(counter("alpha"))

	id, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "alpha-2", id)
	assert.Len(t, r.calls, 2)
}

func TestClient_NewGoalGivesUpAfterThreeNumbersThatExist(t *testing.T) {
	t.Parallel()
	r := &scripted{reply: func([]string) ([]byte, error) {
		return nil, &bd.ExitError{Status: 1, Stderr: "already exists", Code: "already_exists"}
	}}
	c := work.NewClient(r, time.Minute).WithGoalIDs(counter("alpha"))

	_, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)

	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Conflict, app.Category)
	assert.Equal(t, "id alpha-3 exists in the work database", app.Message)
	assert.Len(t, r.calls, 3)
}

func TestClient_NewGoalLeavesAGapWhenBdFailsAndTheRetryWorks(t *testing.T) {
	t.Parallel()
	failing := true
	r := &scripted{reply: func(args []string) ([]byte, error) {
		if failing {
			return nil, errors.New("boom")
		}
		return []byte(argValue(args, "--id=") + "\n"), nil
	}}
	c := work.NewClient(r, time.Minute).WithGoalIDs(counter("alpha"))

	_, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)
	require.Error(t, err)
	failing = false
	id, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "alpha-2", id)
}

func TestClient_NewGoalReturnsTheErrorOfTheCounter(t *testing.T) {
	t.Parallel()
	r := &scripted{reply: func([]string) ([]byte, error) { return nil, errors.New("not called") }}
	c := work.NewClient(r, time.Minute).WithGoalIDs(func(context.Context, string) (string, error) {
		return "", apperror.New(apperror.Invalid, "no prefix")
	})

	_, err := c.NewGoal(context.Background(), "owner", "T", "alpha", "owner", nil, nil)

	assert.EqualError(t, err, "no prefix")
	assert.Empty(t, r.calls)
}

func argValue(args []string, prefix string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, prefix); ok {
			return v
		}
	}
	return ""
}
