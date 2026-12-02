package main

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestMain_ShutdownSignalsCoverInterruptTerminateAndHangup(t *testing.T) {
	t.Parallel()

	equal(t, []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}, shutdownSignals)
}

func TestMain_NewContextIsCancelledByAShutdownSignal(t *testing.T) {
	ctx, stop := newContext(context.Background())
	defer stop()

	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("context was not cancelled by SIGHUP")
	}
}
