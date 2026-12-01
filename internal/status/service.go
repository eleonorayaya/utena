package status

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const exitNotFound = 3

type Line struct {
	Label  string
	State  string
	Detail string
}

func (l Line) String() string {
	fields := []string{clean(l.Label), clean(l.State)}
	if l.Detail != "" {
		fields = append(fields, clean(l.Detail))
	}
	return strings.Join(fields, "\t")
}

var cleaner = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

func clean(s string) string {
	return cleaner.Replace(s)
}

type Service struct {
	client *rex.Client
}

func NewService(client *rex.Client) *Service {
	return &Service{client: client}
}

func (s *Service) Run(ctx context.Context, target rex.Target) ([]Line, error) {
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("list blocks: %w", err)
	}

	var lines []Line
	called := 0
	var closed error
	for _, block := range blocks {
		if block.Flavor != rex.TerminalFlavor {
			continue
		}
		called++
		records, err := s.client.ProgramStatus(ctx, target, block.BlockID)
		if err != nil {
			var exitErr *rex.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == exitNotFound {
				closed = err
				continue
			}
			return nil, fmt.Errorf("read status of %s: %w", block.BlockID, err)
		}
		lines = append(lines, line(block.Label, records))
	}
	if called > 0 && len(lines) == 0 && closed != nil {
		return nil, closed
	}
	return lines, nil
}

func line(label string, records []rex.Record) Line {
	root, ok := rex.Root(records)
	if !ok {
		return Line{Label: label, State: "-"}
	}
	return Line{Label: label, State: state(root.State), Detail: detail(root)}
}

func state(s string) string {
	switch s {
	case "idle", "working", "done", "blocked", "error":
		return s
	default:
		return "idle"
	}
}

func detail(r rex.Record) string {
	switch {
	case r.Kind != "" && r.Msg != "":
		return r.Kind + ": " + r.Msg
	case r.Kind != "":
		return r.Kind
	default:
		return r.Msg
	}
}
