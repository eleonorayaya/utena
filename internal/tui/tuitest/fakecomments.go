package tuitest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

// FakeComments is a comments.Client the test controls: it keeps the threads it was given and the drafts it is
// asked for, and records every call.
type FakeComments struct {
	mu       sync.Mutex
	comments []api.Comment
	calls    []string
	// Fail makes every call that changes a draft fail with this error; FailList does the same for List.
	Fail, FailList error
}

// NewFakeComments holds the threads the server has; each one is on the artifact and version it names.
func NewFakeComments(threads ...api.Comment) *FakeComments { return &FakeComments{comments: threads} }

// Calls are the calls made so far: "list ITEM NAME VERSION", "add ITEM NAME VERSION FROM-TO BODY",
// "edit ITEM NUMBER BODY", "delete ITEM NUMBER", "reply ITEM NUMBER BODY", "resolve ITEM NUMBER" and "send ITEM SENDBACK BODY".
func (f *FakeComments) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeComments) List(_ context.Context, item, name string, version int) ([]api.Comment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("list %s %s %d", item, name, version))
	if f.FailList != nil {
		return nil, f.FailList
	}
	var out []api.Comment
	for _, c := range f.comments {
		if c.Artifact == name && (c.Version == version || c.CurVersion == version) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *FakeComments) Add(_ context.Context, item, name string, version, from, to int, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("add %s %s %d %d-%d %s", item, name, version, from, to, body))
	if f.Fail != nil {
		return f.Fail
	}
	f.comments = append(f.comments, api.Comment{
		Number: len(f.comments) + 1, Artifact: name, Version: version, LineFrom: from, LineTo: to, CurVersion: version,
		Author: "you", Body: body, CreatedAt: time.Now(),
	})
	return nil
}

func (f *FakeComments) Edit(_ context.Context, item string, number int, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("edit %s %d %s", item, number, body))
	if f.Fail != nil {
		return f.Fail
	}
	i := slices.IndexFunc(f.comments, func(c api.Comment) bool { return c.Number == number })
	if i < 0 {
		return errors.New("no such comment")
	}
	f.comments[i].Body = body
	return nil
}

func (f *FakeComments) Reply(_ context.Context, item string, number int, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("reply %s %d %s", item, number, body))
	if f.Fail != nil {
		return f.Fail
	}
	i := slices.IndexFunc(f.comments, func(c api.Comment) bool { return c.Number == number })
	if i < 0 {
		return errors.New("no such comment")
	}
	f.comments[i].Replies = append(slices.Clone(f.comments[i].Replies), api.CommentReply{Number: 100 + len(f.calls), Author: "you", Body: body, CreatedAt: time.Now()})
	return nil
}

// Resolve fails like the server does for a thread that is already resolved.
func (f *FakeComments) Resolve(_ context.Context, item string, number int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("resolve %s %d", item, number))
	if f.Fail != nil {
		return f.Fail
	}
	i := slices.IndexFunc(f.comments, func(c api.Comment) bool { return c.Number == number })
	switch {
	case i < 0:
		return errors.New("no such comment")
	case f.comments[i].Resolved != nil:
		return fmt.Errorf("comment %d is already resolved", number)
	}
	f.comments[i].Resolved = &api.CommentResolved{By: "you", In: f.comments[i].CurVersion, At: time.Now()}
	return nil
}

func (f *FakeComments) Send(_ context.Context, item, body string, sendBack bool) (api.ReviewResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("send %s %t %s", item, sendBack, body))
	if f.Fail != nil {
		return api.ReviewResult{}, f.Fail
	}
	var sent []int
	for i := range f.comments {
		if !f.comments[i].Sent {
			f.comments[i].Sent = true
			sent = append(sent, f.comments[i].Number)
		}
	}
	return api.ReviewResult{Number: 1, Comments: sent, SentBack: sendBack}, nil
}

func (f *FakeComments) Delete(_ context.Context, item string, number int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("delete %s %d", item, number))
	if f.Fail != nil {
		return f.Fail
	}
	f.comments = slices.DeleteFunc(f.comments, func(c api.Comment) bool { return c.Number == number })
	return nil
}
