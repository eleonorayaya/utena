package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/work"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type claimHook struct {
	mu     sync.Mutex
	noted  map[string]bool
	record *api.Client
	source workSource
	lookup hostLookup
	env    environment
	stderr io.Writer
}

type claimSide int

const (
	claimsNone claimSide = iota
	claimsOtherHost
	claimsApply
)

type claimScope struct {
	side claimSide
	host string
}

type otherHostError struct{ ws, host string }

func (e *otherHostError) Error() string {
	return fmt.Sprintf("%s is on host %s; its work database is not reachable from here", e.ws, e.host)
}

func (h *claimHook) scope(ctx context.Context, ws string) (claimScope, error) {
	own, err := h.lookup.ownHost()
	if err != nil {
		return claimScope{}, err
	}
	if own == "" || h.record == nil {
		return claimScope{}, nil
	}
	row, err := h.record.GetWorkspace(ctx, ws)
	if err != nil {
		return claimScope{}, fmt.Errorf("record: %w", err)
	}
	if row.Host != own {
		return claimScope{side: claimsOtherHost, host: row.Host}, nil
	}
	cfgPath, err := config.Path(h.env.lookup, h.env.userConfigDir)
	if err != nil {
		return claimScope{}, err
	}
	var cfg config.Config
	if _, err := config.Load(cfgPath, &cfg); err != nil {
		return claimScope{}, fmt.Errorf("%s: %w", cfgPath, err)
	}
	w := cfg.Work
	if w.Dir == "" {
		if h.env.userHomeDir == nil {
			return claimScope{}, nil
		}
		home, err := h.env.userHomeDir()
		if err != nil {
			return claimScope{}, nil
		}
		w = w.Resolve(home)
	}
	if _, err := os.Stat(filepath.Join(w.Dir, ".beads", "metadata.json")); err != nil {
		return claimScope{}, nil
	}
	return claimScope{side: claimsApply}, nil
}

func (h *claimHook) client() (*work.Client, bool, error) {
	wc, err := h.source.client()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return wc, true, nil
}

func (h *claimHook) noteOtherHost(ws string, sc claimScope) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.noted == nil {
		h.noted = map[string]bool{}
	}
	if h.noted[ws] {
		return
	}
	h.noted[ws] = true
	printf(h.stderr, "utena: %s is on host %s; its work database is not reachable from here, claims there were not touched\n", ws, sc.host)
}

func (h *claimHook) reach(ctx context.Context, ws string) (*work.Client, error) {
	sc, err := h.scope(ctx, ws)
	if err != nil {
		return nil, err
	}
	switch sc.side {
	case claimsOtherHost:
		h.noteOtherHost(ws, sc)
		return nil, nil
	case claimsApply:
		wc, ok, err := h.client()
		if err != nil || !ok {
			return nil, err
		}
		return wc, nil
	}
	return nil, nil
}

func actorOf(ws, name string) string { return ws + "." + name }

func byID(items []work.Item) {
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
}

func (h *claimHook) AgentClaims(ctx context.Context, ws string, names []string) (map[string][]string, string, error) {
	sc, err := h.scope(ctx, ws)
	if err != nil {
		return nil, "?", err
	}
	switch sc.side {
	case claimsNone:
		return map[string][]string{}, "-", nil
	case claimsOtherHost:
		return nil, "?", &otherHostError{ws: ws, host: sc.host}
	}
	wc, ok, err := h.client()
	if err != nil {
		return nil, "?", err
	}
	if !ok {
		return map[string][]string{}, "-", nil
	}
	items, err := wc.InProgressAll(ctx)
	if err != nil {
		return nil, "?", err
	}
	held := map[string][]string{}
	for _, name := range names {
		for _, it := range items {
			if it.Assignee == actorOf(ws, name) {
				held[name] = append(held[name], it.ID)
			}
		}
		sort.Strings(held[name])
	}
	return held, "", nil
}

func (h *claimHook) Guard(ctx context.Context, ws string) error {
	if h.record == nil {
		return nil
	}
	pieces, err := h.record.ListPieces(ctx, ws)
	if err != nil {
		return fmt.Errorf("record: %w", err)
	}
	if len(pieces) == 0 {
		return nil
	}
	wc, err := h.reach(ctx, ws)
	if err != nil || wc == nil {
		return err
	}
	items, err := wc.ReadyToMerge(ctx)
	if err != nil {
		return err
	}
	byID(items)
	var ids []string
	for _, it := range items {
		if work.InScope(it.ID, pieces) {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) > 0 {
		return &workspace.Error{Code: workspace.ExitExists, Err: fmt.Errorf("workspace %s has tasks ready to merge: %s; the owner merges them first (work take, then work close)", ws, strings.Join(ids, " "))}
	}
	return nil
}

func (h *claimHook) ReleaseAgent(ctx context.Context, ws, name string) error {
	wc, err := h.reach(ctx, ws)
	if err != nil || wc == nil {
		return err
	}
	items, err := wc.HeldBy(ctx, actorOf(ws, name))
	if err != nil {
		return err
	}
	byID(items)
	for _, it := range items {
		if err := wc.Release(ctx, it); err != nil {
			return err
		}
	}
	return nil
}

func (h *claimHook) HandBack(ctx context.Context, ws string) error {
	if h.record == nil {
		return nil
	}
	pieces, err := h.record.ListPieces(ctx, ws)
	if err != nil {
		return fmt.Errorf("record: %w", err)
	}
	agents, err := h.record.ListAgents(ctx, ws)
	if err != nil {
		return fmt.Errorf("record: %w", err)
	}
	if len(pieces) > 0 || len(agents) > 0 {
		if err := h.releaseAll(ctx, ws); err != nil {
			return err
		}
	}
	sort.Slice(pieces, func(i, j int) bool { return pieces[i].ID < pieces[j].ID })
	for _, p := range pieces {
		if err := h.record.ReleasePiece(ctx, ws, p.ID); err != nil {
			return fmt.Errorf("record: give back %s: %w", p.ID, err)
		}
	}
	return nil
}

func (h *claimHook) releaseAll(ctx context.Context, ws string) error {
	wc, err := h.reach(ctx, ws)
	if err != nil || wc == nil {
		return err
	}
	items, err := wc.InProgressAll(ctx)
	if err != nil {
		return err
	}
	byID(items)
	for _, it := range items {
		if strings.HasPrefix(it.Assignee, ws+".") {
			if err := wc.Release(ctx, it); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *claimHook) MarkStuck(ctx context.Context, ws, name, msg string) ([]string, error) {
	timeout := config.DefaultWorkTimeout
	if p, err := config.Path(h.env.lookup, h.env.userConfigDir); err == nil {
		var cfg config.Config
		if _, err := config.Load(p, &cfg); err == nil {
			timeout = cfg.Work.TimeoutValue()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	sc, err := h.scope(ctx, ws)
	if err != nil || sc.side != claimsApply {
		return nil, err
	}
	wc, ok, err := h.client()
	if err != nil || !ok {
		return nil, err
	}
	items, err := wc.HeldBy(ctx, actorOf(ws, name))
	if err != nil {
		return nil, err
	}
	byID(items)
	var tagged []string
	for _, it := range items {
		if it.HasTag(work.TagStuck) {
			continue
		}
		if err := wc.MarkStuck(ctx, it.ID, "stuck: "+msg+" (agent "+name+")"); err != nil {
			return tagged, err
		}
		tagged = append(tagged, it.ID)
	}
	return tagged, nil
}
