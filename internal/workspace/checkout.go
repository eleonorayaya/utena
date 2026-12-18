package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitScriptNoWorkspace = 8
	exitScriptCheckedOut  = 9
	exitScriptURLUsed     = 10
	exitScriptFetch       = 11
	exitScriptNoBase      = 12
	exitScriptWorktree    = 13
	exitScriptBranch      = 14
)

const checkoutScript = `cd "$HOME/utena" && mkdir -p repos && [ -d "workspaces/$1/docs" ] || exit 8
[ -e "workspaces/$1/$3" ] && exit 9
if [ -d "repos/$3.git" ]; then
  [ "$(git -C "repos/$3.git" config remote.origin.url)" = "$2" ] || exit 10
  git -C "repos/$3.git" fetch -q origin || exit 11
else
  git clone -q --bare -- "$2" "repos/$3.git" &&
  git -C "repos/$3.git" config remote.origin.fetch "+refs/heads/*:refs/remotes/origin/*" &&
  git -C "repos/$3.git" fetch -q origin || { rm -rf "repos/$3.git"; exit 11; }
fi
B=$5; [ -n "$B" ] || B=$(git -C "repos/$3.git" symbolic-ref --short HEAD) || exit 12
git -C "repos/$3.git" rev-parse -q --verify "refs/remotes/origin/$B^{commit}" >/dev/null || exit 12
git -C "repos/$3.git" rev-parse -q --verify "refs/heads/$4" >/dev/null && exit 14
git -C "repos/$3.git" worktree add -q -b "$4" "$HOME/utena/workspaces/$1/$3" "origin/$B" || exit 13
G=$(git -C "$HOME/utena/workspaces/$1/$3" rev-parse --absolute-git-dir 2>/dev/null)
[ "${G#/}" != "$G" ] && [ -d "$G" ] && echo "origin/$B" > "$G/utenabase" || exit 13`

var (
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	scpPattern  = regexp.MustCompile(`^[^/:@\s]+@[^/:\s]+:(.*)$`)
)

type CheckoutOptions struct {
	Workspace string
	Repo      string
	Branch    *string
	Base      *string
}

// CheckedOutError is a checkout of a repo that the workspace already has.
type CheckedOutError struct{ Repo, Workspace string }

func (e *CheckedOutError) Error() string {
	return fmt.Sprintf("checkout: %s already checked out in %s", e.Repo, e.Workspace)
}

func (s *Service) Checkout(ctx context.Context, server string, opts CheckoutOptions) (string, error) {
	if !namePattern.MatchString(opts.Workspace) {
		return "", usageError("WS %q must match %s", opts.Workspace, namePattern)
	}
	branch := opts.Workspace
	if opts.Branch != nil {
		branch = *opts.Branch
	}
	if !api.ValidRef(branch) {
		return "", usageError("--branch %q must match %s, with no .., //, /., trailing / or ., and no component ending in .lock", branch, api.RefPattern)
	}
	base := ""
	if opts.Base != nil {
		base = *opts.Base
		if !api.ValidRef(base) {
			return "", usageError("--base %q must match %s, with no .., //, /., trailing / or ., and no component ending in .lock", base, api.RefPattern)
		}
	}
	byName := repoPattern.MatchString(opts.Repo)
	repoURL, name := opts.Repo, opts.Repo
	if !byName {
		if !urlShaped(opts.Repo) {
			return "", usageError("REPO %q must be a known repo's name or a git URL", opts.Repo)
		}
		var err error
		if name, err = repoName(opts.Repo); err != nil {
			return "", usageError("REPO %q: %v", opts.Repo, err)
		}
	}
	if err := s.requireServer(); err != nil {
		return "", err
	}
	repoURL, name, err := s.recordCheckout(ctx, opts, byName, repoURL, name)
	if err != nil {
		return "", err
	}
	if opts.Base == nil {
		if base, err = s.projectBase(ctx, opts.Workspace, name); err != nil {
			return "", err
		}
	}
	if !repoPattern.MatchString(name) || strings.Contains(name, "..") || name == "docs" {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("checkout: the utena server's repo name %q must match %s, with no .. and not docs", name, repoPattern)}
	}

	args := []string{opts.Workspace, repoURL, name, branch, base}
	run := func(id string) error {
		if err := s.client.RunScript(ctx, rex.Target{Session: id, Server: server}, checkoutScript, args); err != nil {
			return classifyCheckout(opts, name, branch, base, err)
		}
		return writeSettings(ctx, s.client, rex.Target{Session: id, Server: server}, opts.Workspace)
	}

	session, found, err := s.client.FindSession(ctx, rex.Target{Server: server}, opts.Workspace)
	if err != nil {
		return "", classifyStep("list", err)
	}
	if found {
		err = run(session.SessionID)
	} else {
		err = s.withSession(ctx, server, run)
	}
	if err != nil {
		return "", err
	}
	return "~/" + root + "/" + opts.Workspace + "/" + name, nil
}

func urlShaped(repo string) bool {
	return strings.Contains(repo, "://") || strings.HasPrefix(repo, "/") || scpPattern.MatchString(repo)
}

func (s *Service) recordCheckout(ctx context.Context, opts CheckoutOptions, byName bool, repoURL, name string) (string, string, error) {
	if !byName {
		repos, err := s.api.ListRepos(ctx)
		if err != nil {
			return "", "", serverError("checkout", err)
		}
		i := slices.IndexFunc(repos, func(r api.Repo) bool { return r.URL == opts.Repo })
		if i < 0 {
			return repoURL, name, nil
		}
		name = repos[i].Name
	}
	repo, err := s.api.RecordCheckout(ctx, opts.Workspace, name)
	if err != nil {
		var apiErr *api.Error
		if errors.As(err, &apiErr) && apiErr.Category == apperror.NotFound {
			return "", "", &Error{Code: ExitNoHost, Err: fmt.Errorf("checkout: repo %s is not known", name)}
		}
		return "", "", serverError("checkout", err)
	}
	return repo.URL, repo.Name, nil
}

// projectBase is the working base of the first project on the workspace's host, by name, that uses the repo and has
// one set, or "" when none does: the checkout is then made from the repo's default branch.
func (s *Service) projectBase(ctx context.Context, workspace, repo string) (string, error) {
	ws, err := s.api.GetWorkspace(ctx, workspace)
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Category == apperror.NotFound {
		return "", nil
	}
	if err != nil {
		return "", serverError("checkout", err)
	}
	projects, err := s.api.ListProjects(ctx, ws.Host)
	if err != nil {
		return "", serverError("checkout", err)
	}
	for _, p := range projects {
		if p.Base != "" && slices.Contains(p.Repos, repo) {
			return p.Base, nil
		}
	}
	return "", nil
}

func usageError(format string, args ...any) error {
	return &Error{Code: ExitUsage, Err: fmt.Errorf(format, args...)}
}

func repoName(repo string) (string, error) {
	var path string
	switch {
	case strings.Contains(repo, "://"):
		_, rest, _ := strings.Cut(repo, "://")
		_, path, _ = strings.Cut(rest, "/")
	case strings.HasPrefix(repo, "/"):
		path = repo
	default:
		m := scpPattern.FindStringSubmatch(repo)
		if m == nil {
			return "", errors.New("must be a URL with ://, user@host:path, or an absolute path")
		}
		path = m[1]
	}
	path = strings.TrimRight(path, "/")
	path = strings.TrimSuffix(path, ".git")
	name := path[strings.LastIndex(path, "/")+1:]
	if !repoPattern.MatchString(name) || strings.Contains(name, "..") || name == "docs" {
		return "", fmt.Errorf("its name %q must match %s, with no .. and not docs", name, repoPattern)
	}
	return name, nil
}

func classifyCheckout(opts CheckoutOptions, name, branch, base string, err error) error {
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("checkout: %w", err)}
	}
	switch exitErr.Status {
	case exitScriptNoWorkspace:
		return &Error{Code: ExitNoHost, Err: fmt.Errorf("checkout: workspace %s not found", opts.Workspace)}
	case exitScriptCheckedOut:
		return &Error{Code: ExitExists, Err: &CheckedOutError{Repo: opts.Repo, Workspace: opts.Workspace}}
	case exitScriptBranch:
		return &Error{Code: ExitExists, Err: fmt.Errorf("checkout: branch %s already exists", branch)}
	case exitScriptURLUsed:
		return &Error{Code: ExitRex, Err: fmt.Errorf("checkout: repo name %s is already used for another URL", name)}
	case exitScriptFetch:
		return &Error{Code: ExitRex, Err: fmt.Errorf("checkout: clone or fetch of %s failed", opts.Repo)}
	case exitScriptNoBase:
		if base == "" {
			return &Error{Code: ExitRex, Err: errors.New("checkout: the repo's default branch was not found")}
		}
		return &Error{Code: ExitRex, Err: fmt.Errorf("checkout: base %s not found", base)}
	case exitScriptWorktree:
		return &Error{Code: ExitRex, Err: errors.New("checkout: worktree add failed")}
	}
	return &Error{Code: clampStatus(exitErr.ExitCode()), Err: fmt.Errorf("checkout: %w", err)}
}
