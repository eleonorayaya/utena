package rex_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/execfile"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rex")
	if err := execfile.Write(path, []byte("#!/bin/sh\n"+body+"\n")); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

func TestExec_RunReturnsStdout(t *testing.T) {
	t.Parallel()

	bin := writeScript(t, `echo "$@"`)

	out, err := rex.NewExec(bin).Run(context.Background(), []string{"--autostart=false", "send", "--", "-foo"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "--autostart=false send -- -foo" {
		t.Fatalf("got %q", got)
	}
}

func TestExec_RunMapsExitStatus(t *testing.T) {
	t.Parallel()

	tests := map[int]int{1: 4, 2: 2, 3: 3, 4: 4, 6: 4}
	for status, want := range tests {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			bin := writeScript(t, "echo 'boom' >&2; exit "+strconv.Itoa(status))

			_, err := rex.NewExec(bin).Run(context.Background(), nil)

			var exitErr *rex.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("got %v", err)
			}
			if exitErr.Status != status || exitErr.ExitCode() != want || exitErr.Error() != "boom" {
				t.Fatalf("got %+v, code %d, message %q", exitErr, exitErr.ExitCode(), exitErr.Error())
			}
		})
	}
}

func TestExec_RunFailsWhenBinaryIsMissing(t *testing.T) {
	t.Parallel()

	_, err := rex.NewExec(filepath.Join(t.TempDir(), "absent")).Run(context.Background(), nil)

	var exitErr *rex.ExitError
	if err == nil || errors.As(err, &exitErr) {
		t.Fatalf("got %v", err)
	}
}

func TestExec_StartStreamsLinesAndReportsOwnPID(t *testing.T) {
	t.Parallel()

	bin := writeScript(t, `echo "$$"; echo '{"a":1}'; echo '{"b":2}'`)
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()

	process, err := rex.NewExec(bin).Start(ctx, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer process.Close()

	first, err := process.Next(ctx)
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if string(first) != strconv.Itoa(process.PID()) {
		t.Fatalf("pid %d, script said %s", process.PID(), first)
	}
	for _, want := range []string{`{"a":1}`, `{"b":2}`} {
		line, err := process.Next(ctx)
		if err != nil || string(line) != want {
			t.Fatalf("got %q, %v, want %q", line, err, want)
		}
	}
	if _, err := process.Next(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("got %v, want end of stream", err)
	}
}

func TestExec_StartReportsExitStatusAtEnd(t *testing.T) {
	t.Parallel()

	bin := writeScript(t, `echo line; echo 'no such session' >&2; exit 3`)
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()

	process, err := rex.NewExec(bin).Start(ctx, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer process.Close()

	if line, err := process.Next(ctx); err != nil || string(line) != "line" {
		t.Fatalf("got %q, %v", line, err)
	}
	_, err = process.Next(ctx)
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) || exitErr.Status != 3 || exitErr.Error() != "no such session" {
		t.Fatalf("got %v", err)
	}
}

func TestExec_CloseStopsTheProcess(t *testing.T) {
	t.Parallel()

	bin := writeScript(t, `exec sleep 60`)
	process, err := rex.NewExec(bin).Start(context.Background(), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	done := make(chan struct{})
	go func() {
		process.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("close did not stop the process")
	}
}

func TestExec_NextStopsWhenContextEnds(t *testing.T) {
	t.Parallel()

	bin := writeScript(t, `exec sleep 60`)
	process, err := rex.NewExec(bin).Start(context.Background(), nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer process.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := process.Next(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}
