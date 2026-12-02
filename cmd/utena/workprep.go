package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
)

type setupError struct{ msg string }

func (e *setupError) Error() string { return e.msg }

func setupMessage(err error) (string, bool) {
	var down *bd.ServerDownError
	var setup *setupError
	switch {
	case errors.As(err, &down):
		return down.Error(), true
	case errors.As(err, &setup):
		return setup.msg, true
	}
	return "", false
}

func prepareWork(x *bd.Exec, w config.Work, dial func(ctx context.Context, addr string) error) error {
	meta := filepath.Join(w.Dir, ".beads", "metadata.json")
	if _, err := os.Stat(meta); err == nil {
		return nil
	}
	if dial == nil {
		return &setupError{msg: "work: no way to reach the work server"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), w.TimeoutValue())
	defer cancel()
	if err := dial(ctx, net.JoinHostPort("127.0.0.1", strconv.Itoa(w.Port))); err != nil {
		return x.DownError()
	}
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return &setupError{msg: fmt.Sprintf("work: create %s: %v; from a sandbox, run the START command once outside it: %s", w.Dir, err, x.StartCommand())}
	}
	if err := x.Init(context.Background()); err != nil {
		var down *bd.ServerDownError
		if errors.As(err, &down) {
			return err
		}
		return fmt.Errorf("work: prepare the database in %s: %w", w.Dir, err)
	}
	data, err := os.ReadFile(meta)
	if err != nil {
		return fmt.Errorf("work: read %s: %w", meta, err)
	}
	var info struct {
		Database string `json:"dolt_database"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return fmt.Errorf("work: read %s: %w", meta, err)
	}
	if info.Database != bd.Database {
		return &setupError{msg: fmt.Sprintf("work database in %s is not %s", w.Dir, bd.Database)}
	}
	return nil
}
