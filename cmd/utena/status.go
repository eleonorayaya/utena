package main

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/eleonorayaya/utena/internal/rex"
)

type paneStatus struct {
	BlockID  string `json:"block_id"`
	Label    string `json:"label"`
	Activity string `json:"activity"`
	Msg      string `json:"msg,omitempty"`
}

func (a *app) status(ctx context.Context, args []string) int {
	var t rex.Target
	fs := a.flags("status", &t)
	asJSON := fs.Bool("json", false, "print the panes as JSON")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return a.usageError(fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	blocks, err := a.client.Blocks(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	panes := make([]paneStatus, 0, len(blocks))
	for _, b := range blocks {
		p, err := a.paneStatus(ctx, t, b)
		if err != nil {
			return a.fail(ctx, err)
		}
		panes = append(panes, p)
	}
	if *asJSON {
		err = a.printJSON(panes)
	} else {
		err = a.printTable(panes)
	}
	if err != nil {
		return a.fail(ctx, err)
	}
	return exitOK
}

func (a *app) paneStatus(ctx context.Context, t rex.Target, b rex.Block) (paneStatus, error) {
	p := paneStatus{BlockID: b.ID, Label: b.Label, Activity: activityUnknown}
	if b.Creator != rex.TerminalCreator {
		return p, nil
	}
	t.Block = b.ID
	records, err := a.client.ProgramStatus(ctx, t)
	var ee *rex.ExitError
	if errors.As(err, &ee) && ee.Code == exitNotFound {
		p.Activity = activityExited
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if root, ok := rootRecord(records); ok {
		p.Activity = root.State
		p.Msg = root.Msg
	}
	return p, nil
}

func (a *app) printTable(panes []paneStatus) error {
	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tLABEL\tACTIVITY\tMSG")
	for _, p := range panes {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", shortID(p.BlockID), orDash(p.Label), p.Activity, orDash(p.Msg))
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write table: %w", err)
	}
	return nil
}

func shortID(id string) string {
	if len(id) <= 6 {
		return id
	}
	return id[len(id)-6:]
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
