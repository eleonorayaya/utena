package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newComment(stderr io.Writer, client *api.Client, lookup hostLookup) *cobra.Command {
	group := &cobra.Command{Use: "comment", Short: "Comment on lines of an item's artifacts and send the comments as a review"}
	groupOnly(group, stderr)
	e := workCtx{client: client, lookup: lookup}
	group.AddCommand(newCommentLs(e), newCommentAdd(e), newCommentReply(e), newCommentEdit(e), newCommentRm(e),
		newCommentResolve(e, true), newCommentResolve(e, false), newCommentSend(e))
	return group
}

func commentUsage(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: comment %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: exitcode.Usage}
}

func commentNumber(cmd *cobra.Command, step, s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, commentUsage(cmd, step, "the comment number %q must be a positive integer", s)
	}
	return n, nil
}

func commentText(cmd *cobra.Command, step, text string) error {
	if strings.TrimSpace(text) == "" {
		return commentUsage(cmd, step, "TEXT must not be empty")
	}
	return nil
}

// parseLines reads A or A-B.
func parseLines(s string) (int, int, error) {
	from, to, ranged := strings.Cut(s, "-")
	a, err := strconv.Atoi(from)
	if err != nil || a < 1 {
		return 0, 0, fmt.Errorf("--lines %q must be A or A-B with lines counted from 1", s)
	}
	if !ranged {
		return a, a, nil
	}
	b, err := strconv.Atoi(to)
	if err != nil || b < a {
		return 0, 0, fmt.Errorf("--lines %q must be A or A-B with lines counted from 1", s)
	}
	return a, b, nil
}

func commentLines(c api.Comment) string {
	if c.Outdated || c.CurFrom == nil || c.CurTo == nil {
		return "outdated"
	}
	if *c.CurFrom == *c.CurTo {
		return strconv.Itoa(*c.CurFrom)
	}
	return fmt.Sprintf("%d-%d", *c.CurFrom, *c.CurTo)
}

func printComments(out io.Writer, list []api.Comment, all bool) {
	for _, c := range list {
		if !all && (!c.Sent || c.Resolved != nil) {
			continue
		}
		state := ""
		switch {
		case !c.Sent:
			state = "\t(draft)"
		case c.Resolved != nil:
			state = fmt.Sprintf("\tresolved in v%d", c.Resolved.In)
		}
		printf(out, "%d\t%s@%d\t%s\t%s\t%s%s\n", c.Number, c.Artifact, c.CurVersion, commentLines(c), c.Author, oneLine(c.Body), state)
		if c.Outdated {
			for _, l := range strings.Split(c.Quote, "\n") {
				printf(out, "  > %s\n", l)
			}
		}
		for _, r := range c.Replies {
			printf(out, "  %d\t%s\t%s\n", r.Number, r.Author, oneLine(r.Body))
		}
	}
}

func newCommentLs(e workCtx) *cobra.Command {
	var c caller
	var all, asJSON bool
	cmd := &cobra.Command{
		Use:   "ls ID [NAME]",
		Short: "List the open comments on an item's artifacts (the latest versions), with their replies",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "ls"
			if err := api.ValidateItemID(args[0]); err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			name := ""
			if len(args) == 2 {
				name = args[1]
				if err := api.ValidateArtifactName(name); err != nil {
					return commentUsage(cmd, step, "%v", err)
				}
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			list, err := who.client.ListComments(cmd.Context(), args[0], name, 0)
			if err != nil {
				return repoFail(cmd, "comment "+step, err)
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), api.CommentListResponse{Comments: list})
				return nil
			}
			printComments(cmd.OutOrStdout(), list, all)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&all, "all", false, "also list resolved comments and your own drafts")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}

func newCommentAdd(e workCtx) *cobra.Command {
	var c caller
	var lines string
	cmd := &cobra.Command{
		Use:   "add ID NAME[@V] --lines A[-B] TEXT",
		Short: "Write a draft comment on lines of an artifact version (the latest unless @V); prints its number",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "add"
			if err := api.ValidateItemID(args[0]); err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			name, version, err := api.ParseArtifactRef(args[1])
			if err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			if lines == "" {
				return commentUsage(cmd, step, "--lines is required")
			}
			from, to, err := parseLines(lines)
			if err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			if err := commentText(cmd, step, args[2]); err != nil {
				return err
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			got, err := who.client.AddComment(cmd.Context(), args[0], name, api.NewCommentRequest{Version: version, LineFrom: from, LineTo: to, Body: args[2]})
			if err != nil {
				return repoFail(cmd, "comment "+step, err)
			}
			printf(cmd.OutOrStdout(), "%d\n", got.Number)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&lines, "lines", "", "the lines, A or A-B, counted from 1 (required)")
	return cmd
}

// commentOn is the shape of the commands that act on one comment: ID N [TEXT].
func commentOn(e workCtx, use, short, step string, withText bool, run func(cmd *cobra.Command, who *api.Client, id string, n int, text string) (string, error)) *cobra.Command {
	var c caller
	args := cobra.ExactArgs(2)
	if withText {
		args = cobra.ExactArgs(3)
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := api.ValidateItemID(args[0]); err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			n, err := commentNumber(cmd, step, args[1])
			if err != nil {
				return err
			}
			text := ""
			if withText {
				if text = args[2]; true {
					if err := commentText(cmd, step, text); err != nil {
						return err
					}
				}
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			out, err := run(cmd, who.client, args[0], n, text)
			if err != nil {
				return repoFail(cmd, "comment "+step, err)
			}
			if out != "" {
				printf(cmd.OutOrStdout(), "%s\n", out)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func newCommentReply(e workCtx) *cobra.Command {
	return commentOn(e, "reply ID N TEXT", "Reply to comment N; the reply is sent at once and its number printed", "reply", true,
		func(cmd *cobra.Command, client *api.Client, id string, n int, text string) (string, error) {
			r, err := client.ReplyComment(cmd.Context(), id, n, text)
			return strconv.Itoa(r.Number), err
		})
}

func newCommentEdit(e workCtx) *cobra.Command {
	return commentOn(e, "edit ID N TEXT", "Change the text of one of your drafts", "edit", true,
		func(cmd *cobra.Command, client *api.Client, id string, n int, text string) (string, error) {
			_, err := client.EditComment(cmd.Context(), id, n, text)
			return "", err
		})
}

func newCommentRm(e workCtx) *cobra.Command {
	cmd := commentOn(e, "rm ID N", "Delete one of your drafts", "rm", false,
		func(cmd *cobra.Command, client *api.Client, id string, n int, _ string) (string, error) {
			return "", client.DeleteComment(cmd.Context(), id, n)
		})
	return markDestructive(cmd)
}

func newCommentResolve(e workCtx, resolve bool) *cobra.Command {
	if resolve {
		return commentOn(e, "resolve ID N", "Mark comment N resolved in the latest version of its artifact", "resolve", false,
			func(cmd *cobra.Command, client *api.Client, id string, n int, _ string) (string, error) {
				got, err := client.ResolveComment(cmd.Context(), id, n)
				if err != nil || got.Resolved == nil {
					return "", err
				}
				return fmt.Sprintf("%d\tresolved in v%d", n, got.Resolved.In), nil
			})
	}
	return commentOn(e, "reopen ID N", "Open a resolved comment again", "reopen", false,
		func(cmd *cobra.Command, client *api.Client, id string, n int, _ string) (string, error) {
			_, err := client.ReopenComment(cmd.Context(), id, n)
			return "", err
		})
}

func newCommentSend(e workCtx) *cobra.Command {
	var c caller
	var sendBack bool
	cmd := &cobra.Command{
		Use:   "send ID [TEXT] [--send-back]",
		Short: "Send your drafts on an item as one review; with --send-back also send the item back (TEXT is the reason)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "send"
			if err := api.ValidateItemID(args[0]); err != nil {
				return commentUsage(cmd, step, "%v", err)
			}
			text := ""
			if len(args) == 2 {
				text = args[1]
			}
			if sendBack && strings.TrimSpace(text) == "" {
				return commentUsage(cmd, step, "--send-back needs TEXT, the reason")
			}
			who, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			got, err := who.client.SendReview(cmd.Context(), args[0], text, sendBack)
			if err != nil {
				return repoFail(cmd, "comment "+step, err)
			}
			line := fmt.Sprintf("review %d\t%d comments", got.Number, len(got.Comments))
			if got.SentBack {
				line += "\tsent back"
			}
			printf(cmd.OutOrStdout(), "%s\n", line)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&sendBack, "send-back", false, "also send the item back, as work send-back does")
	return cmd
}
