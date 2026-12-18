package model

import (
	"time"

	"gorm.io/gorm"
)

type Project struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	Prefix    string
	Base      string // the branch the project's work is made from, empty when not set
	HostID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (p *Project) BeforeCreate(*gorm.DB) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	return nil
}

type IDCounter struct {
	Prefix  string `gorm:"primaryKey"`
	LastSeq int64
}

type ProjectRepo struct {
	ID        string `gorm:"primaryKey"`
	ProjectID string
	RepoID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (p *ProjectRepo) BeforeCreate(*gorm.DB) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	return nil
}
