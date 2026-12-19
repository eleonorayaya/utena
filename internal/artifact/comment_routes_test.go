package artifact_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
)

const lines = "one\ntwo\nthree\nfour\n"

func (r *rig) mark(labels string) {
	r.work.Shim.ReplyFor("show", `[{"id":"ut-1","title":"T","status":"in_progress","issue_type":"task","assignee":"ws-a.impl","labels":["project:alpha"`+labels+`]}]`, "", 0)
}

func (r *rig) draft(from, to int, body string) api.Comment {
	r.t.Helper()
	got, err := r.c.AddComment(context.Background(), "ut-1", "plan.md", api.NewCommentRequest{LineFrom: from, LineTo: to, Body: body})
	require.NoError(r.t, err)
	return got
}

func (r *rig) shimWrites() []string {
	var out []string
	for _, c := range r.work.Shim.Calls() {
		if len(c.Args) > 4 && c.Args[4] != "show" {
			out = append(out, strings.Join(c.Args[4:], " "))
		}
	}
	return out
}

func TestCommentRoutes_TheWholeFlowOverHTTP(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	agent := r.c.As("ws-a", "impl", "")
	r.add("plan.md", lines)

	first := r.draft(2, 3, "why?")
	assert.Equal(t, 1, first.Number)
	assert.False(t, first.Sent)
	onlyMine, err := agent.ListComments(ctx, "ut-1", "plan.md", 0)
	require.NoError(t, err)
	assert.Empty(t, onlyMine, "a draft is its author's")

	edited, err := r.c.EditComment(ctx, "ut-1", 1, "why so?")
	require.NoError(t, err)
	assert.Equal(t, "why so?", edited.Body)
	r.draft(1, 1, "typo")
	require.NoError(t, r.c.DeleteComment(ctx, "ut-1", 2))

	sent, err := r.c.SendReview(ctx, "ut-1", "", false)
	require.NoError(t, err)
	assert.Equal(t, api.ReviewResult{Number: 1, Comments: []int{1}}, sent)

	all, err := agent.ListComments(ctx, "ut-1", "", 0)
	require.NoError(t, err)
	require.Len(t, all, 1, "the agent lists the open comments of the task")
	reply, err := agent.ReplyComment(ctx, "ut-1", 1, "because")
	require.NoError(t, err)
	assert.Equal(t, "ws-a.impl", reply.Author)

	v2, err := agent.AddArtifactResolving(ctx, "ut-1", "plan.md", "text/markdown", int64(len("x\n"+lines)), strings.NewReader("x\n"+lines), []int{1})
	require.NoError(t, err)
	assert.Equal(t, 2, v2.Version)
	got, err := r.c.ListComments(ctx, "ut-1", "plan.md", 2)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].Resolved)
	assert.Equal(t, 2, got[0].Resolved.In)
	assert.Len(t, got[0].Replies, 1)
	_, err = r.c.ResolveComment(ctx, "ut-1", 1)
	assert.Equal(t, apperror.Conflict, category(t, err))
	open, err := r.c.ReopenComment(ctx, "ut-1", 1)
	require.NoError(t, err)
	assert.Nil(t, open.Resolved)
	_, err = r.c.ReopenComment(ctx, "ut-1", 1)
	assert.Equal(t, apperror.Conflict, category(t, err))
	done, err := r.c.ResolveComment(ctx, "ut-1", 1)
	require.NoError(t, err)
	assert.Equal(t, 2, done.Resolved.In)
}

func TestCommentRoutes_RefusalsAreRendered(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	r.add("plan.md", lines)

	_, err := r.c.AddComment(ctx, "ut-1", "plan.md", api.NewCommentRequest{LineFrom: 1, LineTo: 99, Body: "x"})
	assert.Equal(t, apperror.Invalid, category(t, err))
	_, err = r.c.AddComment(ctx, "ut-1", "plan.md", api.NewCommentRequest{Version: 4, LineFrom: 1, LineTo: 1, Body: "x"})
	assert.Equal(t, apperror.NotFound, category(t, err))
	_, err = r.c.ReplyComment(ctx, "ut-1", 9, "x")
	assert.Equal(t, apperror.NotFound, category(t, err))
	_, err = r.c.SendReview(ctx, "ut-1", "", false)
	assert.Equal(t, apperror.Conflict, category(t, err), "nothing to send")
	_, err = r.c.AddArtifactResolving(ctx, "ut-1", "plan.md", "text/markdown", 1, strings.NewReader("x"), []int{5})
	assert.Equal(t, apperror.Invalid, category(t, err))
	shown, err := r.c.ShowArtifact(ctx, "ut-1", "plan.md")
	require.NoError(t, err)
	assert.Len(t, shown.Versions, 1, "the refused upload stored nothing")
}

func TestCommentRoutes_AReviewWithoutSendBackLeavesTheItemAlone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("plan.md", lines)
	r.draft(1, 1, "a")
	r.draft(2, 2, "b")

	got, err := r.c.SendReview(context.Background(), "ut-1", "see comments", false)

	require.NoError(t, err)
	assert.Equal(t, api.ReviewResult{Number: 1, Comments: []int{1, 2}}, got)
	assert.Empty(t, r.shimWrites(), "no note, no label change")
}

func TestCommentRoutes_AReviewWithSendBackIsWorkSendBack(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("plan.md", lines)
	r.mark(`,"utena:done","utena:approver:owner"`)
	r.draft(1, 1, "a")
	r.draft(2, 2, "b")

	got, err := r.c.SendReview(context.Background(), "ut-1", "needs work", true)

	require.NoError(t, err)
	assert.Equal(t, api.ReviewResult{Number: 1, Comments: []int{1, 2}, SentBack: true}, got)
	writes := strings.Join(r.shimWrites(), "\n")
	assert.Contains(t, writes, "Sent back by owner: needs work (review 1: 2 comments; see: utena comment ls ut-1)")
	assert.Contains(t, writes, "utena:done")
	listed, err := r.c.ListComments(context.Background(), "ut-1", "plan.md", 0)
	require.NoError(t, err)
	assert.True(t, listed[0].Sent)
}

func TestCommentRoutes_ASendBackThatWorkSendBackRefusesStoresNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		labels string
	}{
		{"not marked done", `,"utena:approver:owner"`},
		{"caller is not the approver", `,"utena:done","utena:approver:ws-a.impl"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			ctx := context.Background()
			r.add("plan.md", lines)
			r.mark(tc.labels)
			r.draft(1, 1, "a")

			_, err := r.c.SendReview(ctx, "ut-1", "no", true)

			assert.Equal(t, apperror.Conflict, category(t, err))
			listed, err := r.c.ListComments(ctx, "ut-1", "plan.md", 0)
			require.NoError(t, err)
			require.Len(t, listed, 1)
			assert.False(t, listed[0].Sent, "still a draft")
			assert.Empty(t, r.shimWrites())
		})
	}
	t.Run("no text", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		r.add("plan.md", lines)
		r.draft(1, 1, "a")
		_, err := r.c.SendReview(context.Background(), "ut-1", " ", true)
		assert.Equal(t, apperror.Invalid, category(t, err))
	})
}

func TestCommentRoutes_InEnforceModeWritingNeedsTheItemsWorkOrApprove(t *testing.T) {
	t.Parallel()
	r := newRigMode(t, grant.ModeEnforce)
	ctx := context.Background()
	agent := r.c.As("ws-a", "impl", "")

	_, err := agent.SendReview(ctx, "ut-1", "x", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "may not comment send work ut-1: needs work:ut-1:work or work:ut-1:approve")
	_, err = agent.ReplyComment(ctx, "ut-1", 1, "x")
	assert.Equal(t, apperror.NotFound, category(t, err), "an unknown comment is 404 before permission")
	listed, err := agent.ListComments(ctx, "ut-1", "", 0)
	require.NoError(t, err)
	assert.Empty(t, listed, "reading is open")
}
