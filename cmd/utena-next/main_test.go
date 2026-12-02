package main

import (
	"os"
	"syscall"
	"testing"
)

func TestMain_ShutdownSignalsCoverInterruptTerminateAndHangup(t *testing.T) {
	t.Parallel()

	equal(t, []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}, shutdownSignals)
}
