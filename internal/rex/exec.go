package rex

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

type Exec struct {
	bin string
}

var _ Runner = (*Exec)(nil)

func NewExec(bin string) *Exec {
	return &Exec{bin: bin}
}

func (x *Exec) Run(ctx context.Context, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, x.bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, convertExit(err, stderr.String())
	}
	return stdout.Bytes(), nil
}

func (x *Exec) RunInteractive(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, x.bin, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return convertExit(err, "")
	}
	return nil
}

func (x *Exec) Start(ctx context.Context, args []string) (Process, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, x.bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start rex: %w", err)
	}
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start rex: %w", err)
	}

	p := &execProcess{
		cmd:    cmd,
		cancel: cancel,
		lines:  newQueue(),
		done:   make(chan struct{}),
	}
	go p.read(stdout, stderr)
	return p, nil
}

func convertExit(err error, stderr string) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return &ExitError{Status: exitErr.ExitCode(), Stderr: stderr}
	}
	return fmt.Errorf("run rex: %w", err)
}

var _ Process = (*execProcess)(nil)

type execProcess struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	lines  *queue
	done   chan struct{}
}

func (p *execProcess) read(stdout io.Reader, stderr *lockedBuffer) {
	defer close(p.done)
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadBytes('\n')
		if trimmed := bytes.TrimRight(line, "\r\n"); len(trimmed) > 0 {
			p.lines.push(trimmed)
		}
		if err != nil {
			break
		}
	}
	waitErr := p.cmd.Wait()
	if waitErr == nil {
		p.lines.end(nil)
		return
	}
	p.lines.end(convertExit(waitErr, stderr.String()))
}

func (p *execProcess) PID() int {
	return p.cmd.Process.Pid
}

func (p *execProcess) Next(ctx context.Context) ([]byte, error) {
	return p.lines.next(ctx)
}

func (p *execProcess) Discard() {
	p.lines.clear()
}

func (p *execProcess) Close() {
	p.cancel()
	<-p.done
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
