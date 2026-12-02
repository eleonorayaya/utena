package api

import "encoding/json"

type Workspace struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Endpoint string `json:"endpoint"`
}

type CreateWorkspaceRequest struct {
	Name string `json:"name"`
	Host string `json:"host"`
}

type WorkspaceResponse struct {
	Workspace Workspace `json:"workspace"`
}

type WorkspaceListResponse struct {
	Workspaces []Workspace `json:"workspaces"`
}

type Agent struct {
	Name           string          `json:"name"`
	Kind           string          `json:"kind"`
	ConversationID *string         `json:"conversation_id,omitempty"`
	Launch         json.RawMessage `json:"launch,omitempty"`
	Tags           []string        `json:"tags,omitempty"`
}

type CreateAgentRequest struct {
	Name           string          `json:"name"`
	Kind           string          `json:"kind"`
	ConversationID *string         `json:"conversation_id,omitempty"`
	Launch         json.RawMessage `json:"launch,omitempty"`
	Tags           []string        `json:"tags,omitempty"`
}

type AgentResponse struct {
	Agent Agent `json:"agent"`
}

type AgentListResponse struct {
	Agents []Agent `json:"agents"`
}
