package rex

import (
	"context"
	"encoding/json"
	"fmt"
)

const TerminalFlavor = "com.superlogical.terminal.shell"

type BlockInfo struct {
	BlockID string
	Label   string
	Flavor  string
}

type Record struct {
	ID    string
	State string
	Kind  string
	Msg   string
	App   string
	PID   int
}

func IsRoot(id string) bool {
	return id == ""
}

func Root(records []Record) (Record, bool) {
	for _, record := range records {
		if IsRoot(record.ID) {
			return record, true
		}
	}
	return Record{}, false
}

// WorkRunning reports whether a record other than the root is working. It is true
// for a shell, a dev server, a running tool and a subagent alike.
func WorkRunning(records []Record) bool {
	for _, record := range records {
		if !IsRoot(record.ID) && record.State == "working" {
			return true
		}
	}
	return false
}

type blockListWire struct {
	Blocks []struct {
		BlockID string `json:"block_id"`
		Label   string `json:"label"`
		Flavor  string `json:"flavor"`
	} `json:"blocks"`
}

type programStatusWire struct {
	Records []struct {
		ID    string `json:"id"`
		State string `json:"state"`
		Kind  string `json:"kind"`
		Msg   string `json:"msg"`
		App   string `json:"app"`
		Owner struct {
			PID int `json:"pid"`
		} `json:"owner"`
	} `json:"records"`
}

func (c *Client) ListBlocks(ctx context.Context, t Target) ([]BlockInfo, error) {
	args := append(t.args("block", "ls"), "--json")
	out, err := c.runner.Run(ctx, args)
	if err != nil {
		return nil, err
	}
	var wire blockListWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return nil, fmt.Errorf("read block ls output: %w", err)
	}
	blocks := make([]BlockInfo, 0, len(wire.Blocks))
	for _, b := range wire.Blocks {
		blocks = append(blocks, BlockInfo{BlockID: b.BlockID, Label: b.Label, Flavor: b.Flavor})
	}
	return blocks, nil
}

func (c *Client) ProgramStatus(ctx context.Context, t Target, blockID string) ([]Record, error) {
	args := append(t.args("block", "call"), "-b", blockID, "program_status")
	out, err := c.runner.Run(ctx, args)
	if err != nil {
		return nil, err
	}
	var wire programStatusWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return nil, fmt.Errorf("read program status output: %w", err)
	}
	records := make([]Record, 0, len(wire.Records))
	for _, r := range wire.Records {
		records = append(records, Record{ID: r.ID, State: r.State, Kind: r.Kind, Msg: r.Msg, App: r.App, PID: r.Owner.PID})
	}
	return records, nil
}
