package workspace

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	readRecordsScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8
mkdir -p "$HOME/utena/workspaces/$1/.utena/agents"`

	writeRecordScript = `D="$HOME/utena/workspaces/$1/.utena/agents"
mkdir -p "$D" || exit 1
[ -e "$D/$2" ] && exit 9
printf 'kind=%s\nid=%s\n' "$3" "$4" > "$D/$2"`

	deleteRecordScript = `[ -n "$1" ] && [ -n "$2" ] || exit 2
rm -rf "$HOME/utena/workspaces/$1/.utena/agents/$2" "$HOME/utena/workspaces/$1/.utena/crush/$2"`
)

type AgentRecord struct {
	Name string
	Kind string
	ID   string
}

func (s *Service) readRecords(ctx context.Context, target rex.Target, ws string) (records []AgentRecord, err error) {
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

func (s *Service) writeRecord(ctx context.Context, target rex.Target, ws string, record AgentRecord) error {
	err := s.client.RunScript(ctx, target, writeRecordScript, []string{ws, record.Name, record.Kind, record.ID})
	if err == nil {
		return nil
	}
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitScriptExists {
		return &Error{Code: ExitExists, Err: fmt.Errorf("records: %s already exists", record.Name)}
	}
	return classifyStep("records", err)
}

func (s *Service) deleteRecord(ctx context.Context, target rex.Target, ws, name string) error {
	if err := s.client.RunScript(ctx, target, deleteRecordScript, []string{ws, name}); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("delete: %w", err)}
	}
	return nil
}
