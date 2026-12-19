package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	readRecordsScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8
mkdir -p "$HOME/utena/workspaces/$1/.utena/agents"`

	// deleteOpenCodeScript also clears the agent's turn files, so a reused name starts at turn 0 and
	// no old done.N hides a real turn.
	deleteOpenCodeScript = `[ -n "$1" ] && [ -n "$2" ] || exit 2
rm -rf "$HOME/utena/workspaces/$1/.utena/opencode/$2" "$HOME/utena/workspaces/$1/.utena/turn/$2"`
)

var errRemovedKind = errors.New("kind removed")

type AgentRecord struct {
	Name   string
	Kind   string
	ID     string
	Launch json.RawMessage
}

func (s *Service) readFileRecords(ctx context.Context, target rex.Target, ws string) (records []AgentRecord, err error) {
	if err := s.client.RunScript(ctx, target, readRecordsScript, []string{ws}); err != nil {
		var exitErr *rex.ExitError
		if errors.As(err, &exitErr) && exitErr.Status == exitScriptNoWorkspace {
			return nil, &Error{Code: ExitNoHost, Err: fmt.Errorf("records: workspace %s not found", ws)}
		}
		return nil, classifyStep("records", err)
	}

	stage, err := s.files.MkdirTemp(ctx, "utena-agents-")
	if err != nil {
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("records: stage: %w", err)}
	}
	defer func() {
		if rmErr := s.files.RemoveAll(context.WithoutCancel(ctx), stage); rmErr != nil && err == nil {
			records, err = nil, &Error{Code: ExitRex, Err: fmt.Errorf("records: remove stage: %w", rmErr)}
		}
	}()

	if err := s.client.Copy(ctx, target.Server, []string{":" + root + "/" + ws + "/.utena/agents"}, stage+"/"); err != nil {
		return nil, classifyStep("records", err)
	}
	dir := path.Join(stage, "agents")
	names, err := s.files.ReadDir(ctx, dir)
	if err != nil {
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("records: read stage: %w", err)}
	}
	slices.Sort(names)
	for _, name := range names {
		if !namePattern.MatchString(name) {
			continue
		}
		text, err := s.files.ReadFile(ctx, path.Join(dir, name))
		if err != nil {
			return nil, &Error{Code: ExitRex, Err: fmt.Errorf("records: %s: %w", name, err)}
		}
		record, err := parseRecord(name, text)
		if errors.Is(err, errRemovedKind) {
			continue
		}
		if err != nil {
			return nil, &Error{Code: ExitRex, Err: fmt.Errorf("records: %s: %w", name, err)}
		}
		records = append(records, record)
	}
	return records, nil
}

func parseRecord(name, text string) (AgentRecord, error) {
	record := AgentRecord{Name: name}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || seen[key] {
			return AgentRecord{}, fmt.Errorf("unreadable line %q", line)
		}
		seen[key] = true
		switch key {
		case "kind":
			record.Kind = value
		case "id":
			record.ID = value
		default:
			return AgentRecord{}, fmt.Errorf("unknown key %q", key)
		}
	}
	if record.Kind == "crush" {
		return AgentRecord{}, errRemovedKind
	}
	if _, ok := KindNamed(record.Kind); !ok {
		return AgentRecord{}, fmt.Errorf("unknown kind %q", record.Kind)
	}
	if record.Kind == "claude" && record.ID == "" {
		return AgentRecord{}, errors.New("a claude record has no id")
	}
	return record, nil
}

func findRecord(records []AgentRecord, name string) (AgentRecord, bool) {
	for _, record := range records {
		if record.Name == name {
			return record, true
		}
	}
	return AgentRecord{}, false
}

func fromAPI(agents []api.Agent) []AgentRecord {
	records := make([]AgentRecord, 0, len(agents))
	for _, a := range agents {
		record := AgentRecord{Name: a.Name, Kind: a.Kind}
		if a.ConversationID != nil {
			record.ID = *a.ConversationID
		}
		record.Launch = a.Launch
		records = append(records, record)
	}
	return records
}

func (s *Service) deleteOpenCodeData(ctx context.Context, target rex.Target, ws, name string) error {
	if err := s.client.RunScript(ctx, target, deleteOpenCodeScript, []string{ws, name}); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("delete: %w", err)}
	}
	return nil
}

func (s *Service) deleteAgentRow(ctx context.Context, ws, name string) error {
	err := s.api.RemoveAgent(ctx, ws, name)
	if err == nil || notFoundErr(err) {
		return nil
	}
	return serverError("server", err)
}

func (s *Service) forgetAgent(ctx context.Context, target rex.Target, ws, name string) error {
	if err := s.deleteOpenCodeData(ctx, target, ws, name); err != nil {
		return err
	}
	return s.deleteAgentRow(ctx, ws, name)
}

func notFoundErr(err error) bool {
	var apiErr *api.Error
	return errors.As(err, &apiErr) && apiErr.Category == apperror.NotFound
}

func (s *Service) importAgents(ctx context.Context, target rex.Target, ws string) error {
	records, err := s.readFileRecords(ctx, target, ws)
	if err != nil {
		return err
	}
	for _, record := range records {
		req := api.CreateAgentRequest{Name: record.Name, Kind: record.Kind, Launch: json.RawMessage("{}")}
		if record.ID != "" {
			id := record.ID
			req.ConversationID = &id
		}
		if _, err := s.api.AddAgent(ctx, ws, req); err != nil {
			return &Error{Code: ExitRex, Err: fmt.Errorf("import: %s: %w", record.Name, serverError("server", err).Err)}
		}
	}
	return nil
}
