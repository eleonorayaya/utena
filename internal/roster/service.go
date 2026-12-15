package roster

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/model"
)

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type Service struct {
	store  *Store
	hosts  *host.Service
	signer *identity.Signer
}

func NewService(store *Store, hosts *host.Service) *Service {
	return &Service{store: store, hosts: hosts}
}

// WithIdentity gives the service the signer of agent tokens.
func (s *Service) WithIdentity(signer *identity.Signer) *Service {
	s.signer = signer
	return s
}

func invalid(format string, args ...any) error {
	return apperror.New(apperror.Invalid, fmt.Sprintf(format, args...))
}

func checkName(what, name string) error {
	if !namePattern.MatchString(name) {
		return invalid("%s %q must match %s", what, name, namePattern)
	}
	return nil
}

func notOnServer(name string) error {
	return apperror.New(apperror.NotFound, fmt.Sprintf("workspace %s is not on the utena server", name))
}

func (s *Service) workspace(ctx context.Context, name string) (model.Workspace, error) {
	if err := checkName("workspace", name); err != nil {
		return model.Workspace{}, err
	}
	w, err := s.store.GetWorkspace(ctx, name)
	if errors.Is(err, ErrWorkspaceNotFound) {
		return model.Workspace{}, notOnServer(name)
	}
	return w, err
}

func (s *Service) CreateWorkspace(ctx context.Context, name, hostName string) (api.Workspace, error) {
	if err := checkName("workspace", name); err != nil {
		return api.Workspace{}, err
	}
	h, err := s.hosts.Lookup(ctx, hostName)
	if errors.Is(err, host.ErrNotFound) {
		return api.Workspace{}, invalid("host %s is not on the utena server", hostName)
	}
	if err != nil {
		return api.Workspace{}, err
	}
	w := model.Workspace{Name: name, HostID: h.ID}
	if err := s.store.CreateWorkspace(ctx, &w); err != nil {
		if errors.Is(err, ErrWorkspaceExists) {
			return api.Workspace{}, apperror.New(apperror.Conflict, fmt.Sprintf("workspace %s already exists", name))
		}
		return api.Workspace{}, err
	}
	return api.Workspace{Name: w.Name, Host: h.Name, Endpoint: h.Endpoint}, nil
}

func (s *Service) GetWorkspace(ctx context.Context, name string) (api.Workspace, error) {
	w, err := s.workspace(ctx, name)
	if err != nil {
		return api.Workspace{}, err
	}
	out, err := s.withHosts(ctx, []model.Workspace{w})
	if err != nil {
		return api.Workspace{}, err
	}
	return out[0], nil
}

func (s *Service) ListWorkspaces(ctx context.Context) ([]api.Workspace, error) {
	rows, err := s.store.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.withHosts(ctx, rows)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b api.Workspace) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (s *Service) withHosts(ctx context.Context, rows []model.Workspace) ([]api.Workspace, error) {
	ids := make([]string, 0, len(rows))
	for _, w := range rows {
		ids = append(ids, w.HostID)
	}
	hosts, err := s.hosts.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]api.Workspace, 0, len(rows))
	for _, w := range rows {
		h, ok := hosts[w.HostID]
		if !ok {
			return nil, fmt.Errorf("workspace %s has no host row", w.Name)
		}
		out = append(out, api.Workspace{Name: w.Name, Host: h.Name, Endpoint: h.Endpoint})
	}
	return out, nil
}

func (s *Service) Find(ctx context.Context, name string) (model.Workspace, error) {
	return s.workspace(ctx, name)
}

func (s *Service) ByIDs(ctx context.Context, ids []string) (map[string]model.Workspace, error) {
	rows, err := s.store.WorkspacesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.Workspace, len(rows))
	for _, w := range rows {
		out[w.ID] = w
	}
	return out, nil
}

func (s *Service) DeleteWorkspace(ctx context.Context, name string) error {
	if err := checkName("workspace", name); err != nil {
		return err
	}
	err := s.store.DeleteWorkspace(ctx, name)
	if errors.Is(err, ErrWorkspaceNotFound) {
		return notOnServer(name)
	}
	if errors.Is(err, ErrHoldsGoals) {
		return apperror.New(apperror.Conflict, fmt.Sprintf("workspace %s has goals given to it; release them with work release", name))
	}
	return err
}

func launchObject(raw json.RawMessage) (model.JSON, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return model.JSON("{}"), nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, invalid("launch must be a JSON object")
	}
	return model.JSON(raw), nil
}

func toAgent(a model.Agent, tags []string) api.Agent {
	launch := json.RawMessage(a.Launch)
	if len(launch) == 0 {
		launch = json.RawMessage("{}")
	}
	return api.Agent{Name: a.Name, Kind: a.Kind, ConversationID: a.ConversationID, Launch: launch, Tags: tags}
}

func (s *Service) CreateAgent(ctx context.Context, workspace string, req api.CreateAgentRequest) (api.Agent, error) {
	if err := checkName("agent name", req.Name); err != nil {
		return api.Agent{}, err
	}
	if req.Kind != "claude" && req.Kind != "opencode" {
		return api.Agent{}, invalid("kind %q must be claude or opencode", req.Kind)
	}
	if req.ConversationID != nil && *req.ConversationID == "" {
		return api.Agent{}, invalid("conversation_id must not be empty")
	}
	launch, err := launchObject(req.Launch)
	if err != nil {
		return api.Agent{}, err
	}
	tags := slices.Clone(req.Tags)
	for _, tag := range tags {
		if err := api.ValidateTag(tag); err != nil {
			return api.Agent{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
		}
	}
	slices.Sort(tags)
	tags = slices.Compact(tags)
	w, err := s.workspace(ctx, workspace)
	if err != nil {
		return api.Agent{}, err
	}
	a := model.Agent{WorkspaceID: w.ID, Name: req.Name, Kind: req.Kind, ConversationID: req.ConversationID, Launch: launch}
	if req.ConversationID != nil {
		a.SessionID = *req.ConversationID // the launch passes it as --session-id (claude) or --session (opencode)
	}
	if err := s.store.CreateAgent(ctx, &a, tags); err != nil {
		switch {
		case errors.Is(err, ErrSessionHeld):
			return api.Agent{}, apperror.New(apperror.Conflict, "another agent holds that conversation id")
		case errors.Is(err, ErrAgentExists):
			return api.Agent{}, apperror.New(apperror.Conflict, fmt.Sprintf("agent %s already exists", req.Name))
		case errors.Is(err, ErrWorkspaceNotFound):
			return api.Agent{}, notOnServer(workspace)
		}
		return api.Agent{}, err
	}
	return toAgent(a, tags), nil
}

func (s *Service) ListAgents(ctx context.Context, workspace string) ([]api.Agent, error) {
	w, err := s.workspace(ctx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListAgents(ctx, w.ID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b model.Agent) int { return strings.Compare(a.Name, b.Name) })
	ids := make([]string, len(rows))
	for i, a := range rows {
		ids[i] = a.ID
	}
	tagRows, err := s.store.AgentTags(ctx, ids)
	if err != nil {
		return nil, err
	}
	byAgent := map[string][]string{}
	for _, t := range tagRows {
		byAgent[t.AgentID] = append(byAgent[t.AgentID], t.Tag)
	}
	out := make([]api.Agent, 0, len(rows))
	for _, a := range rows {
		tags := byAgent[a.ID]
		slices.Sort(tags)
		out = append(out, toAgent(a, tags))
	}
	return out, nil
}

func (s *Service) DeleteAgent(ctx context.Context, workspace, name string) error {
	if err := checkName("agent name", name); err != nil {
		return err
	}
	w, err := s.workspace(ctx, workspace)
	if err != nil {
		return err
	}
	err = s.store.DeleteAgent(ctx, w.ID, name)
	if errors.Is(err, ErrAgentNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("agent %s is not on the utena server", name))
	}
	return err
}
