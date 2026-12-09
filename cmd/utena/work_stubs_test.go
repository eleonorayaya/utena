package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWork_TheSignOffFlagsAreStubsThatNameTheirReplacement(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		want string
	}{
		"wait --sign-off": {[]string{"work", "wait", "ut-1.1", "Is it right?", "--sign-off"}, "attach the doc with artifact new TASK PATH, then run work done TASK"},
		"close --answer":  {[]string{"work", "close", "ut-1.1", "--answer", "approved"}, "use work approve ID, or work send-back ID --reason TEXT"},
		"ls --sign-off":   {[]string{"work", "ls", "--sign-off"}, "use work ls --approver me --state done"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "is gone: "+tc.want)
			assert.Empty(t, p.args(), "a stub makes no request")
		})
	}
}

func TestWork_TheStubFlagsAreHiddenFromHelp(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	for _, cmd := range []string{"wait", "close", "ls"} {
		code, stdout, stderr := p.run("work", cmd, "--help")
		assert.Equal(t, 0, code, stderr)
		assert.NotContains(t, stdout, "sign-off", cmd)
		assert.NotContains(t, stdout, "--answer", cmd)
	}
}

func TestWorkShow_JSONHasNoAnswer(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", list(`{"id":"ut-g1","title":"Q","status":"closed","issue_type":"gate","labels":[],"metadata":{"signoff":{"answer":"approved","by":"owner"}}}`), "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-g1", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "answer")
}
