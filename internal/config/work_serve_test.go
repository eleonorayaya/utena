package config

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWork_ServeAddrAcceptsOnlyANumericLoopbackAddressWithAPort(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"127.0.0.1:31412", "127.5.6.7:1", "[::1]:65535", "127.0.0.1:8080"} {
		assert.NoError(t, Work{ServeAddr: ok}.Validate(), ok)
	}
	for _, bad := range []string{
		"localhost:31412", "0.0.0.0:31412", "[::ffff:127.0.0.1]:31412", "10.0.0.1:31412", "[::]:1",
		"127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:-1", "127.0.0.1:+80", "127.0.0.1:080", "127.0.0.1", "127.0.0.1:", ":8080", "[fe80::1%en0]:80", "127.0.0.1:http",
	} {
		err := Work{ServeAddr: bad}.Validate()
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), "work.serve_addr", bad)
	}
}

func TestWork_ServeAddrComesFromTheEnvironmentAndFlagsAndIsRequiredByMissingServe(t *testing.T) {
	t.Parallel()
	var w Work
	require.Error(t, w.MissingServe())
	assert.Contains(t, w.MissingServe().Error(), "work.serve_addr")

	w.ApplyEnv(func(k string) (string, bool) { return "127.0.0.1:1111", k == "UTENA_WORK_SERVE_ADDR" })
	assert.Equal(t, "127.0.0.1:1111", w.ServeAddr)
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	w.RegisterFlags(fs)
	require.NoError(t, fs.Parse([]string{"--work-serve-addr", "127.0.0.1:2222"}))
	w.ApplyFlags(fs)
	assert.Equal(t, "127.0.0.1:2222", w.ServeAddr)
	assert.NoError(t, w.MissingServe())
}
