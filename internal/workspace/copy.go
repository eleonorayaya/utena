package workspace

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
)

type CopyOptions struct {
	SrcServer string
	DstServer string
	Src       string
	Dst       string
}

type operand struct {
	text string
	ws   string
	path string
}

func (o operand) host() string {
	base := ":" + root + "/" + o.ws + "/docs"
	if o.path == "" {
		return base
	}
	return base + "/" + o.path
}

func parseOperand(label, text string, isDst bool) (operand, error) {
	if text == "" {
		return operand{}, usageError("%s must not be empty", label)
	}
	ws, p, _ := strings.Cut(text, ":")
	if !namePattern.MatchString(ws) {
		return operand{}, usageError("%s %q: WS must match %s", label, text, namePattern)
	}
	if err := checkPath(p); err != nil {
		return operand{}, usageError("%s %q: %v", label, text, err)
	}
	if isDst && strings.ContainsAny(p, "*?[") {
		return operand{}, usageError("%s %q: PATH must not hold *, ? or [", label, text)
	}
	return operand{text: text, ws: ws, path: p}, nil
}

func checkPath(p string) error {
	if p == "" {
		return nil
	}
	switch {
	case strings.HasPrefix(p, "/"):
		return errors.New("PATH must be relative to the docs directory")
	case strings.HasPrefix(p, "~"), strings.HasPrefix(p, "-"):
		return errors.New("PATH must not start with ~ or -")
	case strings.ContainsAny(p, "\x00\n"):
		return errors.New("PATH must not hold a NUL or newline")
	}
	for _, segment := range strings.Split(strings.TrimSuffix(p, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return errors.New("PATH must not have an empty, . or .. segment")
		}
	}
	return nil
}

func (s *Service) Copy(ctx context.Context, opts CopyOptions) (err error) {
	src, err := parseOperand("SRC", opts.Src, false)
	if err != nil {
		return err
	}
	dst, err := parseOperand("DST", opts.Dst, true)
	if err != nil {
		return err
	}

	stage, err := s.files.MkdirTemp(ctx, "utena-cp-")
	if err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("copy: stage: %w", err)}
	}
	defer func() {
		if rmErr := s.files.RemoveAll(context.WithoutCancel(ctx), stage); rmErr != nil && err == nil {
			err = &Error{Code: ExitRex, Err: fmt.Errorf("copy: remove stage: %w", rmErr)}
		}
	}()

	from := src.host()
	if src.path == "" {
		from += "/*"
	}
	if err := s.client.Copy(ctx, opts.SrcServer, []string{from}, stage+"/"); err != nil {
		return classifyStep("copy from "+src.text, err)
	}

	names, err := s.files.ReadDir(ctx, stage)
	if err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("copy from %s: read stage: %w", src.text, err)}
	}
	if len(names) == 0 {
		return &Error{Code: ExitRex, Err: fmt.Errorf("copy from %s: nothing was copied", src.text)}
	}
	sources := make([]string, len(names))
	for i, name := range names {
		sources[i] = path.Join(stage, name)
	}
	if err := s.client.Copy(ctx, opts.DstServer, sources, dst.host()); err != nil {
		return classifyStep("copy to "+dst.text, err)
	}
	return nil
}
