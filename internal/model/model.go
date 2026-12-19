package model

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
)

func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type Host struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	Endpoint  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (h *Host) BeforeCreate(*gorm.DB) error {
	if h.ID == "" {
		h.ID = NewID()
	}
	return nil
}

type Repo struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	URL       string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r *Repo) BeforeCreate(*gorm.DB) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	return nil
}

type Workspace struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	HostID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (w *Workspace) BeforeCreate(*gorm.DB) error {
	if w.ID == "" {
		w.ID = NewID()
	}
	return nil
}

type Agent struct {
	ID             string `gorm:"primaryKey"`
	WorkspaceID    string
	Name           string
	Kind           string `gorm:"default:claude"`
	ConversationID *string
	SessionID      string
	Launch         JSON `gorm:"type:jsonb"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (a *Agent) BeforeCreate(*gorm.DB) error {
	if a.ID == "" {
		a.ID = NewID()
	}
	if len(a.Launch) == 0 {
		a.Launch = JSON("{}")
	}
	return nil
}

type AgentTag struct {
	ID        string `gorm:"primaryKey"`
	AgentID   string
	Tag       string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (t *AgentTag) BeforeCreate(*gorm.DB) error {
	if t.ID == "" {
		t.ID = NewID()
	}
	return nil
}

type Assignment struct {
	ID          string `gorm:"primaryKey"`
	HostID      string
	WorkspaceID string
	ProjectID   string
	Goal        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (a *Assignment) BeforeCreate(*gorm.DB) error {
	if a.ID == "" {
		a.ID = NewID()
	}
	return nil
}
