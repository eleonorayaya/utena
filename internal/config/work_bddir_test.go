package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWork_BDDirRefusedRefusesWhatBdRefusesUnderSystemDirectories(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"/var/lib/utena/work", "/var", "/opt/work", "/usr/local/work", "/etc/work", "/root/work", "/private/work", "/var/lib/../lib/work"} {
		err := Work{Dir: dir}.BDDirRefused()
		if assert.Error(t, err, dir) {
			assert.Contains(t, err.Error(), "work.dir", dir)
			assert.Contains(t, err.Error(), "system directories", dir)
		}
	}
}

func TestWork_BDDirRefusedAcceptsTheDefaultImageDirTheCarveOutsAndTheTempDir(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"/srv/utena/work", "/var/tmp/x", "/var/tmp", "/var/home/me/work", "/varnish/work", "/optical", "/home/me/utena/work", "/Users/me/utena/work", "", "relative/work", filepath.Join(os.TempDir(), "rig")} {
		assert.NoError(t, Work{Dir: dir}.BDDirRefused(), dir)
	}
}
