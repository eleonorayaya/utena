package api

import "time"

// Comment is a thread: its first comment, where it sits, and its replies.
type Comment struct {
	Number     int              `json:"number"`
	Artifact   string           `json:"artifact"`
	Version    int              `json:"version"`
	LineFrom   int              `json:"line_from"`
	LineTo     int              `json:"line_to"`
	Quote      string           `json:"quote"`
	Author     string           `json:"author"`
	Body       string           `json:"body"`
	CreatedAt  time.Time        `json:"created_at"`
	Sent       bool             `json:"sent"`
	Outdated   bool             `json:"outdated"`
	CurVersion int              `json:"cur_version"`
	CurFrom    *int             `json:"cur_from,omitempty"`
	CurTo      *int             `json:"cur_to,omitempty"`
	Resolved   *CommentResolved `json:"resolved"`
	Review     *int             `json:"review"`
	Replies    []CommentReply   `json:"replies"`
}

type CommentResolved struct {
	By string    `json:"by"`
	In int       `json:"in"`
	At time.Time `json:"at"`
}

type CommentReply struct {
	Number    int       `json:"number"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// ReviewResult is a sent review: its number and the numbers of the comments it sent.
type ReviewResult struct {
	Number   int   `json:"number"`
	Comments []int `json:"comments"`
}
