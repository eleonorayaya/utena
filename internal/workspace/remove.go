package workspace

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitScriptRemoveNoWorkspace = 8
	exitScriptDirty             = 9
	exitScriptUnreadable        = 10
	exitScriptRemoveFailed      = 11
)

// rex run --wait returns only the exit status, so the preflight writes what it found to a file the client copies back.
const removePreflightScript = `[ -n "$1" ] || exit 2
D="$HOME/utena/workspaces/$1"
[ -d "$D/docs" ] || exit 8
F="$HOME/utena/.rm-findings.$1"
exec 2>"$F"
bad=0; found=0
for d in "$D"/*/; do
  d=${d%/}; c=${d##*/}
  [ "$c" = docs ] && continue
  [ -e "$d/.git" ] || continue
  out=$(git -C "$d" status --porcelain 2>/dev/null) || { echo "$c: status failed" >&2; bad=1; continue; }
  git -C "$d" symbolic-ref -q --short HEAD >/dev/null 2>&1
  [ $? -le 1 ] || { echo "$c: branch unreadable" >&2; bad=1; continue; }
  git -C "$d" rev-parse --git-common-dir >/dev/null 2>&1 || { echo "$c: repo unreadable" >&2; bad=1; continue; }
  [ -z "$out" ] || { echo "$c: has uncommitted changes" >&2; found=1; }
  if n=$(git -C "$d" rev-list --count HEAD --not --remotes 2>/dev/null); then
    [ "$n" = 0 ] || { echo "$c: $n commits not on any remote" >&2; found=1; }
  else
    echo "$c: unpushed commits unreadable" >&2; bad=1
  fi
  if [ -d "$d/.git" ]; then
    echo "$c: unknown clone, not a utena worktree" >&2; found=1
    s=$(git -C "$d" stash list 2>/dev/null) || { echo "$c: stashes unreadable" >&2; bad=1; }
    [ -z "$s" ] || echo "$c: $(printf '%s\n' "$s" | wc -l | tr -d ' ') stashes" >&2
  fi
done
[ $bad = 0 ] || exit 10
[ $found = 0 ] || exit 9
rm -f "$F"`

const removeFindingsScript = `rm -f "$HOME/utena/.rm-findings.$1"`

const removeScript = `[ -n "$1" ] || exit 2
D="$HOME/utena/workspaces/$1"
fail=0; repos=
for d in "$D"/*/; do
  d=${d%/}; c=${d##*/}
  [ "$c" = docs ] && continue
  [ -e "$d/.git" ] || continue
  [ -d "$d/.git" ] && continue
  b=$(git -C "$d" symbolic-ref -q --short HEAD 2>/dev/null); rc=$?
  [ $rc -le 1 ] || { [ "$2" = 1 ] || { echo "$c: read branch failed" >&2; fail=1; }; continue; }
  g=$(cd "$d" && cd "$(git rev-parse --git-common-dir)" && pwd) || { [ "$2" = 1 ] || { echo "$c: read repo failed" >&2; fail=1; }; continue; }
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

// Remove returns the workspace name and, when force deleted a workspace that had findings, what they were.
func (s *Service) Remove(ctx context.Context, server, here, name string, force bool, claims Claims) (string, string, error) {
	if !namePattern.MatchString(name) {
		return "", "", usageError("WS %q must match %s", name, namePattern)
	}
	if err := s.requireServer(); err != nil {
		return "", "", err
	}
	row, err := s.api.GetWorkspace(ctx, name)
	hasRow := err == nil
	if err != nil && !notFoundErr(err) {
		return "", "", serverError("server", err)
	}
	if hasRow {
		if err := claims.Guard(ctx, name); err != nil {
			return "", "", guardError(err)
		}
	}
	cleanupOnly := hasRow && here != "" && row.Endpoint == here
	var findings string
	err = s.withSession(ctx, server, func(id string) (err error) {
		findings, err = s.remove(ctx, rex.Target{Session: id, Server: server}, name, cleanupOnly && hasRow, hasRow, force, claims)
		return err
	})
	if err != nil {
		return "", "", err
	}
	if err := s.api.ClearCheckouts(ctx, name); err != nil {
		return "", "", &Error{Code: ExitRex, Err: fmt.Errorf("remove: workspace %s was removed, but the utena server still lists its checkouts and the workspace; run workspace rm %s again to finish: %w", name, name, serverError("clear", err).Err)}
	}
	if err := s.api.RemoveWorkspace(ctx, name); err != nil && !notFoundErr(err) {
		return "", "", &Error{Code: ExitRex, Err: fmt.Errorf("remove: workspace %s was removed, but the utena server still lists it; run workspace rm %s again to finish: %w", name, name, serverError("server", err).Err)}
	}
	return name, findings, nil
}

func (s *Service) remove(ctx context.Context, target rex.Target, name string, cleanupOnly, hasRow, force bool, claims Claims) (findings string, err error) {
	server := rex.Target{Server: target.Server}
	forceArg := "0"
	if force {
		forceArg = "1"
	}
	sessions, err := s.client.ListSessions(ctx, server)
	if err != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("list: %w", err)}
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
			return "", handBack(ctx, name, hasRow, claims, "the sessions were not touched and nothing was removed")
		}
		var readErr error
		if isForced(err) {
			findings, readErr = s.readFindings(ctx, target, name)
		}
		if !force || !isForced(err) {
			return "", classifyPreflight(name, findings, readErr, err)
		}
	}

	for _, id := range ids {
		if err := s.client.KillSession(ctx, server, id); err != nil {
			return "", &Error{Code: ExitRex, Err: fmt.Errorf("stop: %w; the session %s was left", err, id)}
		}
	}

	if err := handBack(ctx, name, hasRow, claims, "the sessions are stopped and the worktrees were kept"); err != nil {
		return "", err
	}

	if err := s.client.RunScript(ctx, target, removeScript, []string{name, forceArg}); err != nil {
		return "", classifyRemove(name, err)
	}
	return findings, nil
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

func isForced(err error) bool {
	var exitErr *rex.ExitError
	return errors.As(err, &exitErr) && (exitErr.Status == exitScriptDirty || exitErr.Status == exitScriptUnreadable)
}

// readFindings copies back the file the preflight wrote and removes it from the host.
func (s *Service) readFindings(ctx context.Context, target rex.Target, name string) (text string, err error) {
	defer func() {
		_ = s.client.RunScript(context.WithoutCancel(ctx), target, removeFindingsScript, []string{name})
	}()
	stage, err := s.files.MkdirTemp(ctx, "utena-rm-")
	if err != nil {
		return "", err
	}
	defer func() {
		if rmErr := s.files.RemoveAll(context.WithoutCancel(ctx), stage); rmErr != nil && err == nil {
			text, err = "", rmErr
		}
	}()
	if err := s.client.Copy(ctx, target.Server, []string{":utena/.rm-findings." + name}, stage+"/"); err != nil {
		return "", err
	}
	return s.files.ReadFile(ctx, path.Join(stage, ".rm-findings."+name))
}

func classifyPreflight(name, findings string, readErr, err error) error {
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) {
		list := err
		if findings != "" {
			list = errors.New(strings.TrimRight(findings, "\n"))
		} else if readErr != nil {
			list = fmt.Errorf("(the findings could not be read back: %w)", readErr)
		}
		switch exitErr.Status {
		case exitScriptRemoveNoWorkspace:
			return &Error{Code: ExitNoHost, Err: fmt.Errorf("preflight: workspace %s not found", name)}
		case exitScriptDirty:
			return &Error{Code: ExitExists, Err: fmt.Errorf("preflight: workspace %s was not removed; it has:\n%w\nrun with --force to delete it anyway", name, list)}
		case exitScriptUnreadable:
			return &Error{Code: ExitRex, Err: fmt.Errorf("preflight: workspace %s was not removed; a checkout can't be read:\n%w\nrun with --force to delete it anyway; that deletes the directory but leaves the checkout's branch in its repo", name, list)}
		}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("preflight: %w", err)}
}

func classifyRemove(name string, err error) error {
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitScriptRemoveFailed {
		return &Error{Code: ExitRex, Err: fmt.Errorf("remove: one or more checkouts failed (see above); the sessions are stopped and the workspace directory was kept; fix the checkout, then run workspace rm again:\n%w", err)}
	}
	return &Error{Code: ExitRex, Err: fmt.Errorf("remove: %w; the sessions are stopped and the workspace directory was kept", err)}
}
