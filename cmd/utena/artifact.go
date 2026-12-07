package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

var artifactTypes = map[string]string{
	".md": "text/markdown", ".markdown": "text/markdown", ".txt": "text/plain", ".log": "text/plain",
	".json": "application/json", ".yaml": "application/yaml", ".yml": "application/yaml",
	".html": "text/html", ".csv": "text/csv", ".svg": "image/svg+xml", ".png": "image/png",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".pdf": "application/pdf", ".zip": "application/zip", ".gz": "application/gzip", ".tar": "application/x-tar",
}

func artifactType(name string, head []byte) string {
	if t, ok := artifactTypes[strings.ToLower(filepath.Ext(name))]; ok {
		return t
	}
	return http.DetectContentType(head)
}

func textType(t string) bool {
	base, _, _ := strings.Cut(t, ";")
	base = strings.TrimSpace(strings.ToLower(base))
	switch {
	case strings.HasPrefix(base, "text/"):
		return true
	case base == "application/json", base == "application/yaml", base == "image/svg+xml":
		return true
	}
	return false
}

func newArtifact(stderr io.Writer, client *api.Client, lookup hostLookup) *cobra.Command {
	group := &cobra.Command{Use: "artifact", Short: "Keep files with work items on the utena server"}
	groupOnly(group, stderr)
	e := workCtx{client: client, lookup: lookup}
	group.AddCommand(newArtifactAdd(e), newArtifactShow(e), newArtifactGet(e), newArtifactRm(e))
	return group
}

func artifactUsage(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: artifact %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: exitcode.Usage}
}

type upload struct {
	file *os.File
	size int64
	name string
	head []byte
	tmp  string
}

func (u *upload) close() {
	_ = u.file.Close()
	if u.tmp != "" {
		_ = os.Remove(u.tmp)
	}
}

func openUpload(path string, stdin io.Reader) (*upload, error) {
	u := &upload{name: filepath.Base(path)}
	if path == "-" {
		if stdin == nil {
			return nil, errors.New("no standard input")
		}
		f, err := os.CreateTemp("", "utena-artifact-*")
		if err != nil {
			return nil, err
		}
		u.file, u.tmp, u.name = f, f.Name(), ""
		if _, err := io.Copy(f, stdin); err != nil {
			u.close()
			return nil, err
		}
	} else {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", path)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		u.file = f
	}
	info, err := u.file.Stat()
	if err != nil {
		u.close()
		return nil, err
	}
	u.size = info.Size()
	head := make([]byte, 512)
	n, _ := u.file.ReadAt(head, 0)
	u.head = head[:n]
	if _, err := u.file.Seek(0, io.SeekStart); err != nil {
		u.close()
		return nil, err
	}
	return u, nil
}

func newArtifactAdd(e workCtx) *cobra.Command {
	var c caller
	var name, ctype string
	cmd := &cobra.Command{
		Use:   "add ID PATH [--name NAME] [--type TYPE]",
		Short: "Upload a file (- for standard input) as an artifact of an item; the same NAME again adds a version",
		Args:  exactlyTwo("ID", "PATH"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "add"
			id, path := args[0], args[1]
			if err := api.ValidateItemID(id); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			if path == "-" && name == "" {
				return artifactUsage(cmd, step, "--name is required when PATH is -")
			}
			u, err := openUpload(path, e.lookup.env.stdin)
			if err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			defer u.close()
			if name == "" {
				name = u.name
			}
			if err := api.ValidateArtifactName(name); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			if ctype == "" {
				ctype = artifactType(name, u.head)
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			a, err := who.client.AddArtifact(cmd.Context(), id, name, ctype, u.size, struct{ io.Reader }{u.file})
			if err != nil {
				return repoFail(cmd, "artifact "+step, err)
			}
			printf(cmd.OutOrStdout(), "%s\t%s@%d\t%d\n", a.Item, a.Name, a.Version, a.Size)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&name, "name", "", "the artifact's name (default: the file's base name)")
	cmd.Flags().StringVar(&ctype, "type", "", "the content type (default: from the extension, else sniffed)")
	return cmd
}

func shortSum(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func newArtifactShow(e workCtx) *cobra.Command {
	var c caller
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show ID NAME",
		Short: "Show every version of one artifact",
		Args:  exactlyTwo("ID", "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "show"
			if err := api.ValidateItemID(args[0]); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			if err := api.ValidateArtifactName(args[1]); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			out, err := who.client.ShowArtifact(cmd.Context(), args[0], args[1])
			if err != nil {
				return repoFail(cmd, "artifact "+step, err)
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), out)
				return nil
			}
			now := e.lookup.env.clock()()
			rows := make([][]string, len(out.Versions))
			for i, v := range out.Versions {
				rows[i] = []string{strconv.Itoa(v.Version), strconv.FormatInt(v.Size, 10), v.ContentType, v.By, age(now.Sub(v.CreatedAt)), shortSum(v.SHA256)}
			}
			printTable(cmd.OutOrStdout(), []string{"VERSION", "SIZE", "TYPE", "BY", "CREATED", "SHA256"}, rows)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}

func newArtifactGet(e workCtx) *cobra.Command {
	var c caller
	var output string
	var force bool
	cmd := &cobra.Command{
		Use:   "get ID NAME[@N] [-o FILE]",
		Short: "Write an artifact's bytes to standard output or to FILE (the latest version unless @N)",
		Args:  exactlyTwo("ID", "NAME[@N]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "get"
			if err := api.ValidateItemID(args[0]); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			name, version, err := api.ParseArtifactRef(args[1])
			if err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			if output != "" && !force {
				if _, err := os.Lstat(output); err == nil {
					return artifactUsage(cmd, step, "%s exists; give --force to replace it", output)
				} else if !errors.Is(err, fs.ErrNotExist) {
					return artifactUsage(cmd, step, "%v", err)
				}
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			got, err := who.client.ReadArtifact(cmd.Context(), args[0], name, version)
			if err != nil {
				return repoFail(cmd, "artifact "+step, err)
			}
			defer func() { _ = got.Body.Close() }()
			if output == "" {
				if e.lookup.env.isTerminal != nil && e.lookup.env.isTerminal() && !textType(got.ContentType) {
					return artifactUsage(cmd, step, "%s is %s, not text: use -o FILE", args[1], got.ContentType)
				}
				if _, err := io.Copy(cmd.OutOrStdout(), got.Body); err != nil {
					printf(cmd.ErrOrStderr(), "utena: artifact %s: %v\n", step, err)
					return &exitCodeError{code: exitcode.Other}
				}
				return nil
			}
			if err := saveArtifact(output, got); err != nil {
				printf(cmd.ErrOrStderr(), "utena: artifact %s: %v\n", step, err)
				return &exitCodeError{code: exitcode.Other}
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&output, "o", "o", "", "write to FILE instead of standard output")
	cmd.Flags().BoolVar(&force, "force", false, "replace FILE if it exists")
	return cmd
}

func saveArtifact(path string, got api.ArtifactContent) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".utena-get-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, sum), got.Body); err != nil {
		return fail(err)
	}
	if got.SHA256 != "" && hex.EncodeToString(sum.Sum(nil)) != got.SHA256 {
		return fail(errors.New("the bytes received do not match the artifact's sha256"))
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func newArtifactRm(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "rm ID NAME[@N]",
		Short: "Remove one version of an artifact, or every version of NAME (not for agents)",
		Args:  exactlyTwo("ID", "NAME[@N]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "rm"
			if err := api.ValidateItemID(args[0]); err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			name, version, err := api.ParseArtifactRef(args[1])
			if err != nil {
				return artifactUsage(cmd, step, "%v", err)
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			if err := who.client.RemoveArtifact(cmd.Context(), args[0], name, version); err != nil {
				return repoFail(cmd, "artifact "+step, err)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func printArtifacts(out io.Writer, list []api.Artifact, now time.Time) {
	if len(list) == 0 {
		return
	}
	printf(out, "artifacts:\n")
	rows := make([][]string, len(list))
	for i, a := range list {
		rows[i] = []string{a.Name, strconv.Itoa(a.Version), strconv.FormatInt(a.Size, 10), a.ContentType, a.By, age(now.Sub(a.CreatedAt))}
	}
	printTable(out, []string{"NAME", "VERSION", "SIZE", "TYPE", "BY", "AGE"}, rows)
}
