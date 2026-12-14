package model

import (
	"time"

	"gorm.io/gorm"
)

// Review groups the drafts a person sent together; Number counts per item.
type Review struct {
	ID        string `gorm:"primaryKey"`
	Item      string
	Number    int
	Author    string
	Body      string
	SendBack  bool
	CreatedAt time.Time
}

func (r *Review) BeforeCreate(*gorm.DB) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	return nil
}

// Comment is the first comment of a thread (ParentID nil) or a reply to it. The line, current-position and
// resolved fields belong to a thread's first comment only. A nil SentAt marks a draft.
type Comment struct {
	ID                string `gorm:"primaryKey"`
	Item              string
	Number            int
	ArtifactVersionID string
	ParentID          *string
	Author            string
	Body              string
	LineFrom          *int
	LineTo            *int
	Quote             *string
	CurVersion        *int
	CurFrom           *int
	CurTo             *int
	ReviewID          *string
	SentAt            *time.Time
	ResolvedBy        *string
	ResolvedIn        *int
	ResolvedAt        *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (c *Comment) BeforeCreate(*gorm.DB) error {
	if c.ID == "" {
		c.ID = NewID()
	}
	return nil
}
