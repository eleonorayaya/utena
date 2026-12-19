package rex_test

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestParseEvent_ReadsCaptures(t *testing.T) {
	t.Parallel()

	const pane = "block:01a23054-1054-72c3-a30b-525afd3c29bb"
	tests := []struct {
		fixture string
		want    rex.Event
	}{
		{"e1-working-root", rex.Event{Kind: rex.KindStatusChanged, BlockID: pane, State: "working"}},
		{"e1-done-root", rex.Event{Kind: rex.KindStatusChanged, BlockID: pane, State: "done"}},
		{"e3-child-working", rex.Event{Kind: rex.KindStatusChanged, BlockID: pane, StatusID: "xoit9znpe", State: "working"}},
		{"e3-blocked-permission", rex.Event{Kind: rex.KindStatusChanged, BlockID: pane, State: "blocked", StatusKind: "permission", Msg: "allow network: example.com"}},
		{"e3-child-removed", rex.Event{}},
		{"e1-title-changed", rex.Event{}},
		{"e4-child-exited", rex.Event{Kind: rex.KindChildExited, BlockID: "block:01a23054-ccd4-714c-b870-578ef740fa2b"}},
		{"e4-block-closed", rex.Event{Kind: rex.KindBlockClosed, BlockID: "block:01a23054-ccd4-714c-b870-578ef740fa2b"}},
		{"e6-block-closed", rex.Event{Kind: rex.KindBlockClosed, BlockID: pane}},
		{"e7-client-connected", rex.Event{Kind: rex.KindClientConnected, ClientPID: 78387}},
	}
	for _, tc := range tests {
		t.Run(tc.fixture, func(t *testing.T) {
			t.Parallel()
			got, err := rex.ParseEvent(rex.Fixture(t, tc.fixture))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseEvent_UnknownShapeIsIgnored(t *testing.T) {
	t.Parallel()

	for _, line := range []string{`{}`, `{"type":"x"}`, `{"payload":{"event":{"type":"block_event","payload":"nope"}}}`, `[]`} {
		got, err := rex.ParseEvent([]byte(line))
		if err != nil {
			t.Fatalf("parse %s: %v", line, err)
		}
		if got != (rex.Event{}) {
			t.Fatalf("got %+v for %s", got, line)
		}
	}
}

func TestParseEvent_InvalidJSONFails(t *testing.T) {
	t.Parallel()

	if _, err := rex.ParseEvent([]byte("secret clipboard text")); err == nil {
		t.Fatal("want an error")
	} else if got := err.Error(); got != "event line is not valid json" {
		t.Fatalf("error repeats the line or changed: %q", got)
	}
}
