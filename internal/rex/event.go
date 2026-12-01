package rex

import (
	"encoding/json"
	"errors"
)

type EventKind int

const (
	KindOther EventKind = iota
	KindClientConnected
	KindStatusChanged
	KindChildExited
	KindBlockClosed
)

type Event struct {
	Kind       EventKind
	BlockID    string
	ClientPID  int
	StatusID   string
	State      string
	Msg        string
	StatusKind string
}

var errInvalidEvent = errors.New("event line is not valid json")

type eventWire struct {
	Payload struct {
		Event struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		} `json:"event"`
	} `json:"payload"`
}

type clientConnectedWire struct {
	Principal struct {
		PID int `json:"pid"`
	} `json:"principal"`
}

type blockClosedWire struct {
	BlockID string `json:"block_id"`
}

type blockEventWire struct {
	BlockID string          `json:"block_id"`
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload"`
}

type statusChangedWire struct {
	ID     string `json:"id"`
	Record struct {
		State string `json:"state"`
		Kind  string `json:"kind"`
		Msg   string `json:"msg"`
	} `json:"record"`
}

func ParseEvent(line []byte) (Event, error) {
	if !json.Valid(line) {
		return Event{}, errInvalidEvent
	}
	var wire eventWire
	if json.Unmarshal(line, &wire) != nil {
		return Event{}, nil
	}
	inner := wire.Payload.Event
	switch inner.Type {
	case "client_connected":
		var cc clientConnectedWire
		if json.Unmarshal(inner.Payload, &cc) != nil {
			return Event{}, nil
		}
		return Event{Kind: KindClientConnected, ClientPID: cc.Principal.PID}, nil
	case "block_closed":
		var bc blockClosedWire
		if json.Unmarshal(inner.Payload, &bc) != nil {
			return Event{}, nil
		}
		return Event{Kind: KindBlockClosed, BlockID: bc.BlockID}, nil
	case "block_event":
		return parseBlockEvent(inner.Payload), nil
	default:
		return Event{}, nil
	}
}

func parseBlockEvent(raw json.RawMessage) Event {
	var be blockEventWire
	if json.Unmarshal(raw, &be) != nil {
		return Event{}
	}
	switch be.Name {
	case "child_exited":
		return Event{Kind: KindChildExited, BlockID: be.BlockID}
	case "program_status_changed":
		var sc statusChangedWire
		if json.Unmarshal(be.Payload, &sc) != nil {
			return Event{}
		}
		return Event{
			Kind:       KindStatusChanged,
			BlockID:    be.BlockID,
			StatusID:   sc.ID,
			State:      sc.Record.State,
			StatusKind: sc.Record.Kind,
			Msg:        sc.Record.Msg,
		}
	default:
		return Event{}
	}
}
