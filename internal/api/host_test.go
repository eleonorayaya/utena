package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestValidateHostName_FollowsThePattern(t *testing.T) {
	t.Parallel()

	for name, ok := range map[string]bool{
		"a": true, "lab-1": true, "0x": true, "Bad_Name": false, "-x": false, "": false, "a/b": false,
		"a b": false, "a_b": false,
	} {
		assert.Equal(t, ok, api.ValidateHostName(name) == nil, name)
	}
	assert.NoError(t, api.ValidateHostName("a"+string(make([]byte, 0))+"bcdefghijklmnopqrstuvwxyz0123456789-abcdefghijklmnopqrstuvwxyz012345"[:62]))
	assert.Error(t, api.ValidateHostName("abcdefghijklmnopqrstuvwxyz0123456789-abcdefghijklmnopqrstuvwxyz0123456789"))
}

func TestIsSSH_ReadsTheParsedScheme(t *testing.T) {
	t.Parallel()

	for endpoint, want := range map[string]bool{
		"ssh://u@h": true, "SSH://u@h": true, "unix:///x.sock": false, "https://h": false, "": false,
	} {
		assert.Equal(t, want, api.IsSSH(endpoint), endpoint)
	}
}

func TestValidateEndpoint_AcceptsAndRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		endpoint string
		ok       bool
	}{
		{"ssh://u@h", true},
		{"ssh://h:22", true},
		{"unix:///run/rex.sock", true},
		{"unix:///Users/me/Application%20Support/rex/server.sock", true},
		{"http://h:80", true},
		{"https://h", true},
		{"", false},
		{"ftp://x", false},
		{"h:22", false},
		{"h", false},
		{"ssh://", false},
		{"ssh://u:p@h", false},
		{"ssh://u:@h", false},
		{"ssh://h/a b", false},
		{"ssh://h\t", false},
		{" ssh://h", false},
		{"ssh://h\x00", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.ok, api.ValidateEndpoint(tt.endpoint) == nil, "%q", tt.endpoint)
	}
}
