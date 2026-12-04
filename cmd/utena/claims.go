package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type claimHook struct {
	utena *api.Client
}

func (h *claimHook) AgentClaims(ctx context.Context, ws string, names []string) (map[string][]string, string, error) {
	if h.utena == nil {
		return map[string][]string{}, "-", nil
	}
	claims, err := h.utena.WorkspaceClaims(ctx, ws)
	if err != nil {
		return nil, "?", err
	}
	held := map[string][]string{}
	for _, name := range names {
		if ids := claims.Held[name]; len(ids) > 0 {
			held[name] = ids
		}
	}
	return held, "", nil
}

func (h *claimHook) Guard(ctx context.Context, ws string) error {
	if h.utena == nil {
		return nil
	}
	pieces, err := h.utena.ListPieces(ctx, ws)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}
	if len(pieces) == 0 {
		return nil
	}
	claims, err := h.utena.WorkspaceClaims(ctx, ws)
	if err != nil {
		return err
	}
	if len(claims.ReadyToMerge) > 0 {
		return &workspace.Error{Code: workspace.ExitExists, Err: fmt.Errorf("workspace %s has tasks ready to merge: %s; the owner merges them first (work take, then work close)", ws, strings.Join(claims.ReadyToMerge, " "))}
	}
	return nil
}

func (h *claimHook) ReleaseAgent(ctx context.Context, ws, name string) error {
	if h.utena == nil {
		return nil
	}
	return h.utena.ReleaseAgent(ctx, ws, name)
}

func (h *claimHook) HandBack(ctx context.Context, ws string) error {
	if h.utena == nil {
		return nil
	}
	return h.utena.ReleaseWorkspace(ctx, ws)
}

func (h *claimHook) MarkStuck(ctx context.Context, ws, name, msg string) ([]string, error) {
	if h.utena == nil {
		return nil, nil
	}
	return h.utena.MarkStuck(ctx, ws, name, msg)
}
