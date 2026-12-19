package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

const diffContentType = "text/x-diff"

type gitExit struct {
	code int
	msg  string
}

func (g *gitExit) Error() string { return g.msg }

func execGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = exit.Error()
		}
		return out, &gitExit{code: exit.ExitCode(), msg: "git " + args[0] + ": " + msg}
	}
	return out, err
}

func gitLine(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := execGit(ctx, dir, args...)
	return strings.TrimSpace(string(out)), err
}

// captureDiffs attaches, before an agent's work done on a task, the diff of each checkout of its
// workspace as the artifact diff-REPO (docs: ut-7.6). A person's and a goal's work done capture nothing.
// Every failure names the repo and is a plain error, so work done exits 1.
func (e workCtx) captureDiffs(ctx context.Context, client *api.Client, id string) error {
	if err := e.captureAll(ctx, client, id); err != nil {
		return &captureError{msg: err.Error()}
	}
	return nil
}

type captureError struct{ msg string }

func (c *captureError) Error() string { return c.msg }

func (e workCtx) captureAll(ctx context.Context, client *api.Client, id string) error {
	env := e.lookup.env
	ws := env.lookupValue(envWorkspace)
	if ws == "" {
		return nil
	}
	shown, err := client.ShowWork(ctx, id)
	if err != nil {
		return err
	}
	if shown.Item.Type != "task" {
		return nil
	}
	home, err := env.userHomeDir()
	if err != nil {
		return fmt.Errorf("capture the diffs: %v", err)
	}
	root := filepath.Join(home, "utena", "workspaces", ws)
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("capture the diffs: %v", err)
	}
	listed, err := client.ListArtifacts(ctx, id)
	if err != nil {
		return err
	}
	latest := map[string]string{}
	for _, a := range listed {
		latest[a.Name] = a.SHA256
	}
	for _, d := range entries {
		dir := filepath.Join(root, d.Name())
		if info, err := os.Stat(filepath.Join(dir, ".git")); err != nil || !info.Mode().IsRegular() {
			continue
		}
		name := "diff-" + d.Name()
		sum, had := latest[name]
		fail := func(err error) error { return fmt.Errorf("capture the diff of %s: %v", d.Name(), err) }
		if err := api.ValidateArtifactName(name); err != nil {
			return fail(err)
		}
		body, empty, err := checkoutDiff(ctx, home, dir, d.Name())
		if err != nil {
			return fail(err)
		}
		if empty && !had {
			continue
		}
		if had && sum == fmt.Sprintf("%x", sha256.Sum256([]byte(body))) {
			continue
		}
		if _, err := client.AddArtifact(ctx, id, name, diffContentType, int64(len(body)), strings.NewReader(body)); err != nil {
			return fail(err)
		}
	}
	return nil
}

// checkoutBase is the ref the checkout was made from and how it is known: "" when the checkout recorded it
// (the utenabase file of its git dir, which a branch switch keeps; or branch.X.utenabase, which older checkouts
// have), else the upstream of the current branch, else the repo's default branch. The last two are said in the
// header, never silent.
func checkoutBase(ctx context.Context, home, dir, repo string) (base, source string, err error) {
	if gitDir, err := gitLine(ctx, dir, "rev-parse", "--absolute-git-dir"); err == nil && filepath.IsAbs(gitDir) {
		if b, err := os.ReadFile(filepath.Join(gitDir, "utenabase")); err == nil && strings.TrimSpace(string(b)) != "" {
			return strings.TrimSpace(string(b)), "", nil
		}
	}
	branch, _ := gitLine(ctx, dir, "symbolic-ref", "--short", "HEAD")
	if branch != "" {
		if b, _ := gitLine(ctx, dir, "config", "--get", "branch."+branch+".utenabase"); b != "" {
			return b, "", nil
		}
		// An upstream of the branch's own name is where it is pushed, not what it was made from.
		if up, err := gitLine(ctx, dir, "rev-parse", "--abbrev-ref", branch+"@{upstream}"); err == nil && up != "" && up != "origin/"+branch {
			return up, "; base not recorded, the branch's upstream", nil
		}
	}
	def, err := gitLine(ctx, filepath.Join(home, "utena", "repos", repo+".git"), "symbolic-ref", "--short", "HEAD")
	if err != nil || def == "" {
		return "", "", errors.New("no base: the checkout records none and the repo's default branch is unknown")
	}
	return "origin/" + def, "; base not recorded, the repo's default branch", nil
}

// checkoutDiff is the body of diff-REPO: the header, then the committed, uncommitted and untracked
// changes of the checkout against the merge-base with its recorded base. The bool says there are no changes (the body is then the header alone: an upload cannot be empty).
func checkoutDiff(ctx context.Context, home, dir, repo string) (string, bool, error) {
	base, source, err := checkoutBase(ctx, home, dir, repo)
	if err != nil {
		return "", false, err
	}
	mb, err := gitLine(ctx, dir, "merge-base", "HEAD", base)
	if err != nil {
		return "", false, fmt.Errorf("no merge-base with %s: %v", base, err)
	}
	shortBase, err := gitLine(ctx, dir, "rev-parse", "--short", mb)
	if err != nil {
		return "", false, err
	}
	shortHead, err := gitLine(ctx, dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", false, err
	}
	tracked, err := execGit(ctx, dir, "diff", "--no-color", "--no-ext-diff", mb)
	if err != nil {
		return "", false, err
	}
	diff := string(tracked)
	others, err := execGit(ctx, dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", false, err
	}
	for _, f := range strings.Split(string(others), "\x00") {
		if f == "" {
			continue
		}
		out, err := execGit(ctx, dir, "diff", "--no-color", "--no-ext-diff", "--no-index", "--", "/dev/null", f)
		var exit *gitExit
		if err != nil && (!errors.As(err, &exit) || exit.code != 1) {
			return "", false, err
		}
		diff += string(out)
	}
	return fmt.Sprintf("# utena-diff\n# repo: %s\n# base: %s %s (merge-base%s)\n# head: %s\n%s", repo, base, shortBase, source, shortHead, diff), diff == "", nil
}
