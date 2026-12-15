package artifact

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/model"
)

func conflict(format string, args ...any) error {
	return apperror.New(apperror.Conflict, fmt.Sprintf(format, args...))
}

// isText says whether comments can be made on an artifact: text by its type or name, and valid UTF-8.
func isText(name, ctype string, body []byte) bool {
	byName := strings.HasPrefix(ctype, "text/") || path.Ext(name) == ".md" || path.Ext(name) == ".txt"
	return byName && utf8.Valid(body)
}

func (s *Service) readVersion(ctx context.Context, r Row) ([]byte, error) {
	body, err := s.objects.Get(ctx, r.ObjectKey)
	if err != nil {
		return nil, unavailable(err)
	}
	defer func() { _ = body.Close() }()
	b, err := io.ReadAll(io.LimitReader(body, s.maxSize+1))
	if err != nil {
		return nil, unavailable(err)
	}
	return b, nil
}

// carrier moves comments across a new version by a line diff of the two; versions that are not text detach them.
func (s *Service) carrier(name string) Carrier {
	return func(ctx context.Context, prev, next model.ArtifactVersion) (Remap, error) {
		a, err := s.readVersion(ctx, Row{ArtifactVersion: prev})
		if err != nil {
			return nil, err
		}
		b, err := s.readVersion(ctx, Row{ArtifactVersion: next})
		if err != nil {
			return nil, err
		}
		if !isText(name, next.ContentType, b) || !isText(name, prev.ContentType, a) {
			return detached, nil
		}
		return remapBetween(string(a), string(b)), nil
	}
}

func (s *Service) checkComment(ctx context.Context, c assignment.Caller, verb, item string) error {
	if err := api.ValidateItemID(item); err != nil {
		return invalid("%v", err)
	}
	if _, err := s.assignments.Item(ctx, c, item); err != nil {
		return err
	}
	return s.assignments.PermitContribute(ctx, c, verb, item)
}

// AddComment writes a draft thread on lines from..to of a version of name (0 is the latest).
func (s *Service) AddComment(ctx context.Context, c assignment.Caller, item, name string, version, from, to int, body string) (api.Comment, error) {
	if strings.TrimSpace(body) == "" {
		return api.Comment{}, invalid("a comment needs text")
	}
	if from < 1 || to < from {
		return api.Comment{}, invalid("the lines %d-%d are not a range of lines counted from 1", from, to)
	}
	if err := api.ValidateItemID(item); err != nil {
		return api.Comment{}, invalid("%v", err)
	}
	rows, err := s.pick(ctx, item, name, version)
	if err != nil {
		return api.Comment{}, err
	}
	row := rows[len(rows)-1]
	text, err := s.readVersion(ctx, row)
	if err != nil {
		return api.Comment{}, err
	}
	if !isText(name, row.ContentType, text) {
		return api.Comment{}, invalid("%s@%d is not text; comments are for text files", name, row.Version)
	}
	lines := splitLines(string(text))
	if to > len(lines) {
		return api.Comment{}, invalid("%s@%d has %d lines, not %d", name, row.Version, len(lines), to)
	}
	if err := s.checkComment(ctx, c, "comment add", item); err != nil {
		return api.Comment{}, err
	}
	quote := strings.Join(lines[from-1:to], "\n")
	made, err := s.store.AddComment(ctx, model.Comment{
		Item: item, ArtifactVersionID: row.ID, Author: c.Actor, Body: body,
		LineFrom: &from, LineTo: &to, Quote: &quote, CurVersion: &row.Version, CurFrom: &from, CurTo: &to,
	})
	if err != nil {
		return api.Comment{}, fmt.Errorf("add a comment on %s: %w", item, err)
	}
	return s.thread(ctx, c, item, made.Number)
}

// thread is the API form of one thread, found by its number.
func (s *Service) thread(ctx context.Context, c assignment.Caller, item string, n int) (api.Comment, error) {
	threads, replies, reviews, err := s.store.Threads(ctx, item)
	if err != nil {
		return api.Comment{}, err
	}
	for _, t := range threads {
		if t.Number == n {
			return s.toThread(t, replies[t.ID], reviews), nil
		}
	}
	return api.Comment{}, ErrNoComment
}

func (s *Service) toThread(t Thread, replies []model.Comment, reviews map[string]int) api.Comment {
	out := api.Comment{
		Number: t.Number, Artifact: t.Name, Version: t.Version, Quote: deref(t.Quote), Author: s.assignments.DisplayName(t.Author),
		Body: t.Body, CreatedAt: t.CreatedAt, Sent: t.SentAt != nil, CurVersion: deref(t.CurVersion),
		CurFrom: t.CurFrom, CurTo: t.CurTo, Outdated: t.CurFrom == nil, Replies: []api.CommentReply{},
		LineFrom: deref(t.LineFrom), LineTo: deref(t.LineTo),
	}
	if t.ResolvedAt != nil {
		out.Resolved = &api.CommentResolved{By: s.assignments.DisplayName(deref(t.ResolvedBy)), In: deref(t.ResolvedIn), At: *t.ResolvedAt}
	}
	if t.ReviewID != nil {
		if n, ok := reviews[*t.ReviewID]; ok {
			out.Review = &n
		}
	}
	for _, r := range replies {
		out.Replies = append(out.Replies, api.CommentReply{Number: r.Number, Author: s.assignments.DisplayName(r.Author), Body: r.Body, CreatedAt: r.CreatedAt})
	}
	return out
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// Comments lists the threads of item the caller may see on version of name (0 the latest); with no name, those on
// the latest version of every artifact. A thread is on a version when it was written there, sits there now, or was
// resolved there. Drafts are only their author's.
func (s *Service) Comments(ctx context.Context, c assignment.Caller, item, name string, version int) ([]api.Comment, error) {
	if err := api.ValidateItemID(item); err != nil {
		return nil, invalid("%v", err)
	}
	on := map[string]int{}
	if name == "" {
		latest, err := s.store.Latest(ctx, item)
		if err != nil {
			return nil, err
		}
		for _, l := range latest {
			on[l.Name] = l.Version
		}
	} else {
		rows, err := s.pick(ctx, item, name, version)
		if err != nil {
			return nil, err
		}
		on[name] = rows[len(rows)-1].Version
	}
	threads, replies, reviews, err := s.store.Threads(ctx, item)
	if err != nil {
		return nil, err
	}
	out := []api.Comment{}
	for _, t := range threads {
		v, ok := on[t.Name]
		if !ok || (t.SentAt == nil && t.Author != c.Actor) {
			continue
		}
		if t.Version == v || deref(t.CurVersion) == v || deref(t.ResolvedIn) == v {
			out = append(out, s.toThread(t, replies[t.ID], reviews))
		}
	}
	return out, nil
}

// Reply adds a reply to the thread comment n belongs to; it is sent at once.
func (s *Service) Reply(ctx context.Context, c assignment.Caller, item string, n int, body string) (api.CommentReply, error) {
	if strings.TrimSpace(body) == "" {
		return api.CommentReply{}, invalid("a reply needs text")
	}
	if err := api.ValidateItemID(item); err != nil {
		return api.CommentReply{}, invalid("%v", err)
	}
	t, err := s.threadOf(ctx, item, n)
	if err != nil {
		return api.CommentReply{}, err
	}
	if err := s.checkComment(ctx, c, "comment reply", item); err != nil {
		return api.CommentReply{}, err
	}
	if t.SentAt == nil && t.Author != c.Actor {
		return api.CommentReply{}, conflict("comment %d is a draft of someone else", t.Number)
	}
	now := time.Now().UTC()
	r, err := s.store.AddComment(ctx, model.Comment{Item: item, ArtifactVersionID: t.ArtifactVersionID, ParentID: &t.ID, Author: c.Actor, Body: body, SentAt: &now})
	if err != nil {
		return api.CommentReply{}, fmt.Errorf("reply to comment %d of %s: %w", t.Number, item, err)
	}
	return api.CommentReply{Number: r.Number, Author: s.assignments.DisplayName(r.Author), Body: r.Body, CreatedAt: r.CreatedAt}, nil
}

func (s *Service) threadOf(ctx context.Context, item string, n int) (model.Comment, error) {
	c, err := s.store.ByNumber(ctx, item, n)
	if err != nil {
		return c, noComment(err, item, n)
	}
	t, err := s.store.ThreadOf(ctx, c)
	return t, noComment(err, item, n)
}

func noComment(err error, item string, n int) error {
	if err == ErrNoComment {
		return apperror.New(apperror.NotFound, fmt.Sprintf("%s has no comment %d", item, n))
	}
	return err
}

// ownDraft is the comment n when it is a draft of the caller's.
func (s *Service) ownDraft(ctx context.Context, c assignment.Caller, verb, item string, n int) (model.Comment, error) {
	if err := api.ValidateItemID(item); err != nil {
		return model.Comment{}, invalid("%v", err)
	}
	m, err := s.store.ByNumber(ctx, item, n)
	if err != nil {
		return m, noComment(err, item, n)
	}
	if err := s.checkComment(ctx, c, verb, item); err != nil {
		return m, err
	}
	if m.SentAt != nil || m.Author != c.Actor {
		return m, conflict("comment %d is not a draft of yours; only a draft can be changed", n)
	}
	return m, nil
}

// EditComment replaces the text of a draft of the caller's.
func (s *Service) EditComment(ctx context.Context, c assignment.Caller, item string, n int, body string) (api.Comment, error) {
	if strings.TrimSpace(body) == "" {
		return api.Comment{}, invalid("a comment needs text")
	}
	m, err := s.ownDraft(ctx, c, "comment edit", item, n)
	if err != nil {
		return api.Comment{}, err
	}
	if err := s.store.SetBody(ctx, m.ID, body); err != nil {
		return api.Comment{}, err
	}
	return s.thread(ctx, c, item, n)
}

// DeleteComment removes a draft of the caller's.
func (s *Service) DeleteComment(ctx context.Context, c assignment.Caller, item string, n int) error {
	m, err := s.ownDraft(ctx, c, "comment rm", item, n)
	if err != nil {
		return err
	}
	return s.store.DeleteComment(ctx, m.ID)
}

// openThread is the thread n for a change of its resolved state, after the permission check.
func (s *Service) openThread(ctx context.Context, c assignment.Caller, verb, item string, n int) (model.Comment, error) {
	if err := api.ValidateItemID(item); err != nil {
		return model.Comment{}, invalid("%v", err)
	}
	t, err := s.threadOf(ctx, item, n)
	if err != nil {
		return t, err
	}
	if err := s.checkComment(ctx, c, verb, item); err != nil {
		return t, err
	}
	if t.SentAt == nil {
		return t, conflict("comment %d is a draft; send it first", t.Number)
	}
	return t, nil
}

// ResolveComment marks a thread resolved in the latest version of its artifact.
func (s *Service) ResolveComment(ctx context.Context, c assignment.Caller, item string, n int) (api.Comment, error) {
	t, err := s.openThread(ctx, c, "comment resolve", item, n)
	if err != nil {
		return api.Comment{}, err
	}
	if t.ResolvedAt != nil {
		return api.Comment{}, conflict("comment %d is already resolved", t.Number)
	}
	threads, _, _, err := s.store.Threads(ctx, item)
	if err != nil {
		return api.Comment{}, err
	}
	for _, th := range threads {
		if th.ID != t.ID {
			continue
		}
		versions, err := s.store.Versions(ctx, item, th.Name)
		if err != nil {
			return api.Comment{}, notFound(err, item, th.Name)
		}
		if err := s.store.SetResolved(ctx, t.ID, c.Actor, versions[len(versions)-1].Version); err != nil {
			return api.Comment{}, err
		}
	}
	return s.thread(ctx, c, item, t.Number)
}

// ReopenComment makes a resolved thread open again.
func (s *Service) ReopenComment(ctx context.Context, c assignment.Caller, item string, n int) (api.Comment, error) {
	t, err := s.openThread(ctx, c, "comment reopen", item, n)
	if err != nil {
		return api.Comment{}, err
	}
	if t.ResolvedAt == nil {
		return api.Comment{}, conflict("comment %d is not resolved", t.Number)
	}
	if err := s.store.SetResolved(ctx, t.ID, "", 0); err != nil {
		return api.Comment{}, err
	}
	return s.thread(ctx, c, item, t.Number)
}

// SendReview sends the caller's drafts on item as one review. With sendBack it first sends the item back as
// work send-back does (the item marked done, the caller its approver, body the reason), so a refusal stores nothing.
func (s *Service) SendReview(ctx context.Context, c assignment.Caller, item, body string, sendBack bool) (api.ReviewResult, error) {
	if sendBack && strings.TrimSpace(body) == "" {
		return api.ReviewResult{}, invalid("a review that sends the item back needs text")
	}
	if err := api.ValidateItemID(item); err != nil {
		return api.ReviewResult{}, invalid("%v", err)
	}
	if _, err := s.assignments.Item(ctx, c, item); err != nil {
		return api.ReviewResult{}, err
	}
	if err := s.assignments.PermitContribute(ctx, c, "comment send", item); err != nil {
		return api.ReviewResult{}, err
	}
	if sendBack {
		number, drafts, err := s.store.Pending(ctx, item, c.Actor)
		if err != nil {
			return api.ReviewResult{}, err
		}
		reason := fmt.Sprintf("%s (review %d: %d comments; see: utena comment ls %s)", body, number, drafts, item)
		if err := s.assignments.SendBack(ctx, c, item, reason); err != nil {
			return api.ReviewResult{}, err
		}
	}
	r, sent, err := s.store.SendDrafts(ctx, item, c.Actor, body, sendBack)
	if err != nil {
		return api.ReviewResult{}, err
	}
	return api.ReviewResult{Number: r.Number, Comments: sent, SentBack: sendBack}, nil
}
