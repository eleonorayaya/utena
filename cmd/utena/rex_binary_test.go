package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRexBinary_IsUtenaRexWhenSetAndNotEmptyElseRex(t *testing.T) {
	t.Parallel()
	lookup := func(env map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	}

	assert.Equal(t, "/opt/real rex/rex", rexBinary(lookup(map[string]string{"UTENA_REX": "/opt/real rex/rex"})))
	assert.Equal(t, "rex", rexBinary(lookup(map[string]string{"UTENA_REX": ""})))
	assert.Equal(t, "rex", rexBinary(lookup(nil)))
}
