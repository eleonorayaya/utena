package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitScriptRemoveNoWorkspace = 8
	exitScriptDirty             = 9
	exitScriptUnreadable        = 10
	exitScriptRemoveFailed      = 11
)

const removePreflightScript = `[ -n "$1" ] || exit 2
D="$HOME/utena/workspaces/$1"
[ -d "$D/docs" ] || exit 8
bad=0; dirty=0
for d in "$D"/*/; do
  d=${d%/}; c=${d##*/}
  [ "$c" = docs ] && continue
  [ -e "$d/.git" ] || continue
  out=$(git -C "$d" status --porcelain 2>/dev/null) || { echo "$c: status failed" >&2; bad=1; continue; }
  git -C "$d" symbolic-ref -q --short HEAD >/dev/null 2>&1
  [ $? -le 1 ] || { echo "$c: branch unreadable" >&2; bad=1; continue; }
  git -C "$d" rev-parse --git-common-dir >/dev/null 2>&1 || { echo "$c: repo unreadable" >&2; bad=1; continue; }
  [ -z "$out" ] || { echo "$c: has uncommitted changes" >&2; dirty=1; }
done
[ $bad = 0 ] || exit 10
[ $dirty = 0 ] || exit 9`

const removeScript = `[ -n "$1" ] || exit 2
D="$HOME/utena/workspaces/$1"
fail=0; repos=
for d in "$D"/*/; do
  d=${d%/}; c=${d##*/}
  [ "$c" = docs ] && continue
  [ -e "$d/.git" ] || continue
  b=$(git -C "$d" symbolic-ref -q --short HEAD 2>/dev/null); rc=$?
  [ $rc -le 1 ] || { echo "$c: read branch failed" >&2; fail=1; continue; }
  g=$(cd "$d" && cd "$(git rev-parse --git-common-dir)" && pwd) || { echo "$c: read repo failed" >&2; fail=1; continue; }
  repos="$repos$g
"
  if [ -n "$b" ]; then
    def=$(git -C "$g" symbolic-ref -q --short HEAD 2>/dev/null)
    if [ "$b" != "$def" ]; then
      git -C "$g" update-ref -d "refs/heads/$b" || { echo "$c: update-ref failed" >&2; fail=1; continue; }
    fi
  fi
  git -C "$g" worktree remove --force "$d" || { echo "$c: worktree remove failed" >&2; fail=1; continue; }
done
printf %s "$repos" | sort -u | while IFS= read -r g; do
  [ -n "$g" ] || continue
  git -C "$g" worktree prune || echo "$(basename "$g"): worktree prune failed" >&2
done
[ $fail = 0 ] || exit 11
rm -rf "$D"`

func (s *Service) Remove(ctx context.Context, server, here, name string, claims Claims) (string, error) {
	if !namePattern.MatchString(name) {
		return "", usageError("WS %q must match %s", name, namePattern)
	}
	if err := s.requireServer(); err != nil {
		return "", err
	}
	row, err := s.api.GetWorkspace(ctx, name)
	hasRow := err == nil
	if err != nil && !notFoundErr(err) {
		return "", serverError("server", err)
	}
	if hasRow {
		if err := claims.Guard(ctx, name); err != nil {
			return "", guardError(err)
		}
	}
	cleanupOnly := hasRow && here != "" && row.Endpoint == here
	err = s.withSession(ctx, server, func(id string) error {
		return s.remove(ctx, rex.Target{Session: id, Server: server}, name, cleanupOnly && hasRow, hasRow, claims)
	})
	if err != nil {
		return "", err
	}
	if err := s.api.ClearCheckouts(ctx, name); err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("remove: workspace %s was removed, but the utena server still lists its checkouts and the workspace; run workspace rm %s again to finish: %w", name, name, serverError("clear", err).Err)}
	}
	if err := s.api.RemoveWorkspace(ctx, name); err != nil && !notFoundErr(err) {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("remove: workspace %s was removed, but the utena server still lists it; run workspace rm %s again to finish: %w", name, name, serverError("server", err).Err)}
	}
	return name, nil
}

func (s *Service) remove(ctx context.Context, target rex.Target, name string, cleanupOnly, hasRow bool, claims Claims) error {
	server := rex.Target{Server: target.Server}
	sessions, err := s.client.ListSessions(ctx, server)
	if err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("list: %w", err)}
	}
	var ids []string
	for _, session := range sessions {
		if session.Label == name {
			ids = append(ids, session.SessionID)
		}
	}

	if err := s.client.RunScript(ctx, target, removePreflightScript, []string{name}); err != nil {
		var exitErr *rex.ExitError
		if cleanupOnly && errors.As(err, &exitErr) && exitErr.Status == exitScriptRemoveNoWorkspace {
			return handBack(ctx, name, hasRow, claims, "the sessions were not touched and nothing was removed")
		}
		return classifyPreflight(name, err)
	}

	for _, id := range ids {
		if err := s.client.KillSession(ctx, server, id); err != nil {
			return &Error{Code: ExitRex, Err: fmt.Errorf("stop: %w; the session %s was left", err, id)}
		}
	}

	if err := handBack(ctx, name, hasRow, claims, "the sessions are stopped and the worktrees were kept"); err != nil {
		return err
	}

	if err := s.client.RunScript(ctx, target, removeScript, []string{name}); err != nil {
		return classifyRemove(name, err)
	}
	return nil
}

func handBack(ctx context.Context, name string, hasRow bool, claims Claims, state string) error {
	if !hasRow {
		return nil
	}
	if err := claims.HandBack(ctx, name); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("remove: %s; claims were not all released: %w; run workspace rm %s again", state, err, name)}
	}
	return nil
}

func classifyPreflight(name string, err error) error {
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) {
		switch exitErr.Status {
		case exitScriptRemoveNoWorkspace:
			return &Error{Code: ExitNoHost, Err: fmt.Errorf("preflight: workspace %s not found", name)}
		case exitScriptDirty:
			return &Error{Code: ExitExists, Err: fmt.Errorf("preflight: workspace %s has uncommitted or untracked changes; %s: %w", name, lookHint(name), err)}
		case exitScriptUnreadable:
			return &Error{Code: ExitRex, Err: fmt.Errorf("preflight: a worktree of %s can't be read; %s: %w", name, lookHint(name), err)}
		}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("preflight: %w", err)}
}

func lookHint(name string) string {
	return "look in ~/" + root + "/" + name + " and run git status in each checkout"
}

func classifyRemove(name string, err error) error {
	const kept = "the sessions are stopped and the workspace directory was kept"
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitScriptRemoveFailed {
		return &Error{Code: ExitRex, Err: fmt.Errorf("remove: one or more checkouts failed; %s; %s: %w", kept, lookHint(name), err)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("remove: %w; %s", err, kept)}
}
