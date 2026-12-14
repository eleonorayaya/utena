package artifact_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type crig struct {
	t     *testing.T
	svc   *artifact.Service
	owner assignment.Caller
	agent assignment.Caller
}

func newCRig(t *testing.T) *crig {
	t.Helper()
	db := testsupport.NewMigratedDB(t)
	w := testsupport.NewWork(t)
	logger := testsupport.Logger()
	hosts := host.NewService(host.NewStore(db))
	repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
	rosters := roster.NewService(roster.NewStore(db), hosts)
	grants := grant.NewStore(db)
	projects := project.NewService(project.NewStore(db), hosts, repos, w.Client, grants)
	people := person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() })
	assignments := assignment.NewService(assignment.NewStore(db), hosts, rosters, projects, w.Client, people, grants, grant.NewChecker(grants, grant.ModeLog, logger)).WithLogger(logger).WithAgentTokens(identity.Log)
	svc := artifact.NewService(artifact.NewStore(db), artifact.NewFakeObjects(), assignments, testsupport.ArtifactMaxSize, grants)
	w.Shim.ReplyFor("show", `[{"id":"ut-1","title":"T","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
	return &crig{t: t, svc: svc, owner: assignment.Owner, agent: assignment.Caller{Actor: "ws-a.impl", Workspace: "ws-a", Agent: "impl"}}
}

func (r *crig) put(c assignment.Caller, name, body string, resolve ...int) (api.Artifact, error) {
	return r.svc.Add(context.Background(), c, "ut-1", name, "text/markdown", int64(len(body)), strings.NewReader(body), resolve)
}

func (r *crig) mustPut(name, body string, resolve ...int) api.Artifact {
	r.t.Helper()
	a, err := r.put(r.owner, name, body, resolve...)
	require.NoError(r.t, err)
	return a
}

func (r *crig) comment(c assignment.Caller, name string, version, from, to int, body string) api.Comment {
	r.t.Helper()
	got, err := r.svc.AddComment(context.Background(), c, "ut-1", name, version, from, to, body)
	require.NoError(r.t, err)
	return got
}

func (r *crig) list(c assignment.Caller, name string, version int) []api.Comment {
	r.t.Helper()
	got, err := r.svc.Comments(context.Background(), c, "ut-1", name, version)
	require.NoError(r.t, err)
	return got
}

func (r *crig) send() api.ReviewResult {
	r.t.Helper()
	got, err := r.svc.SendReview(context.Background(), r.owner, "ut-1", "", false)
	require.NoError(r.t, err)
	return got
}

func cat(t *testing.T, err error) apperror.Category {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	return ae.Category
}

const doc = "one\ntwo\nthree\nfour\nfive\n"

func TestComments_ADraftIsItsAuthorsUntilSentAndKeepsTheQuote(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("plan.md", doc)

	got := r.comment(r.owner, "plan.md", 0, 2, 3, "why")

	assert.Equal(t, 1, got.Number)
	assert.False(t, got.Sent)
	assert.Equal(t, "two\nthree", got.Quote)
	assert.Len(t, r.list(r.owner, "plan.md", 1), 1)
	assert.Empty(t, r.list(r.agent, "plan.md", 1), "someone else does not see a draft")
	review := r.send()
	assert.Equal(t, api.ReviewResult{Number: 1, Comments: []int{1}}, review)
	seen := r.list(r.agent, "plan.md", 1)
	require.Len(t, seen, 1)
	assert.True(t, seen[0].Sent)
	require.NotNil(t, seen[0].Review)
	assert.Equal(t, 1, *seen[0].Review)
}

func TestComments_Refusals(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	ctx := context.Background()
	r.mustPut("plan.md", doc)
	_, err := r.put(r.owner, "bin.md", "a\xff")
	require.NoError(t, err)

	_, err = r.svc.AddComment(ctx, r.owner, "ut-1", "plan.md", 1, 4, 9, "x")
	assert.Equal(t, apperror.Invalid, cat(t, err), "past the last line")
	_, err = r.svc.AddComment(ctx, r.owner, "ut-1", "plan.md", 1, 0, 1, "x")
	assert.Equal(t, apperror.Invalid, cat(t, err))
	_, err = r.svc.AddComment(ctx, r.owner, "ut-1", "plan.md", 1, 1, 1, "  ")
	assert.Equal(t, apperror.Invalid, cat(t, err), "empty text")
	_, err = r.svc.AddComment(ctx, r.owner, "ut-1", "bin.md", 1, 1, 1, "x")
	assert.Equal(t, apperror.Invalid, cat(t, err), "not text")
	_, err = r.svc.AddComment(ctx, r.owner, "ut-1", "plan.md", 7, 1, 1, "x")
	assert.Equal(t, apperror.NotFound, cat(t, err), "no such version")
	_, err = r.svc.SendReview(ctx, r.owner, "ut-1", "", false)
	assert.Equal(t, apperror.Conflict, cat(t, err), "nothing to send")
}

func TestComments_RepliesAreSentAtOnceAndOnlyDraftsChange(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	ctx := context.Background()
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 1, 1, "first")

	_, err := r.svc.Reply(ctx, r.agent, "ut-1", 1, "mine?")
	assert.Equal(t, apperror.Conflict, cat(t, err), "a draft of someone else")
	edited, err := r.svc.EditComment(ctx, r.owner, "ut-1", 1, "first, better")
	require.NoError(t, err)
	assert.Equal(t, "first, better", edited.Body)
	r.send()

	reply, err := r.svc.Reply(ctx, r.agent, "ut-1", 1, "done")
	require.NoError(t, err)
	assert.Equal(t, 2, reply.Number)
	again, err := r.svc.Reply(ctx, r.owner, "ut-1", 2, "thanks")
	require.NoError(t, err)
	assert.Equal(t, 3, again.Number, "a reply to a reply joins the thread")
	got := r.list(r.owner, "plan.md", 0)
	require.Len(t, got, 1)
	assert.Len(t, got[0].Replies, 2)
	_, err = r.svc.EditComment(ctx, r.owner, "ut-1", 1, "late")
	assert.Equal(t, apperror.Conflict, cat(t, err))
	assert.Equal(t, apperror.Conflict, cat(t, r.svc.DeleteComment(ctx, r.owner, "ut-1", 1)))
}

func TestComments_ADraftCanBeDeleted(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 1, 1, "oops")

	require.NoError(t, r.svc.DeleteComment(context.Background(), r.owner, "ut-1", 1))

	assert.Empty(t, r.list(r.owner, "plan.md", 0))
}

func TestComments_AReviewGroupsOnlyTheCallersDrafts(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 1, 1, "a")
	r.comment(r.agent, "plan.md", 0, 2, 2, "theirs")
	r.comment(r.owner, "plan.md", 0, 3, 3, "b")

	first := r.send()

	assert.Equal(t, api.ReviewResult{Number: 1, Comments: []int{1, 3}}, first)
	assert.Len(t, r.list(r.agent, "plan.md", 0), 3, "the agent sees its draft and the two sent")
	r.comment(r.owner, "plan.md", 0, 4, 4, "c")
	assert.Equal(t, 2, r.send().Number)
}

func TestComments_CarryMovesUnchangedRangesAndDetachesChangedOnes(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 4, 5, "tail")
	r.comment(r.owner, "plan.md", 0, 2, 2, "middle")
	r.send()

	r.mustPut("plan.md", "zero\none\nTWO\nthree\nfour\nfive\n")

	got := r.list(r.owner, "plan.md", 2)
	require.Len(t, got, 2)
	assert.Equal(t, 2, got[0].CurVersion)
	require.NotNil(t, got[0].CurFrom)
	assert.Equal(t, []int{5, 6}, []int{*got[0].CurFrom, *got[0].CurTo})
	assert.False(t, got[0].Outdated)
	assert.True(t, got[1].Outdated, "its line changed")
	assert.Equal(t, "two", got[1].Quote)
	old := r.list(r.owner, "plan.md", 1)
	require.Len(t, old, 2, "the old version still shows them as written")
	assert.Equal(t, []int{4, 5}, []int{old[0].LineFrom, old[0].LineTo})
}

func TestComments_ANewVersionResolvesWhatItNamesAndOnlyThat(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 1, 1, "a")
	r.comment(r.owner, "plan.md", 0, 2, 2, "b")
	r.send()

	_, err := r.put(r.agent, "plan.md", doc+"six\n", 1, 9)
	require.Error(t, err)
	assert.Equal(t, apperror.Invalid, cat(t, err))
	assert.Len(t, r.list(r.owner, "plan.md", 0), 2)
	v, err := r.put(r.agent, "plan.md", doc+"six\n", 1)
	require.NoError(t, err)
	assert.Equal(t, 2, v.Version, "the refused upload stored nothing")

	got := r.list(r.owner, "plan.md", 2)
	require.Len(t, got, 2)
	require.NotNil(t, got[0].Resolved)
	assert.Equal(t, 2, got[0].Resolved.In)
	assert.Equal(t, "ws-a.impl", got[0].Resolved.By)
	assert.Nil(t, got[1].Resolved)
	assert.False(t, got[1].Outdated)
}

func TestComments_ResolveAndReopen(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	ctx := context.Background()
	r.mustPut("plan.md", doc)
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 1, 1, 1, "a")

	_, err := r.svc.ResolveComment(ctx, r.owner, "ut-1", 1)
	assert.Equal(t, apperror.Conflict, cat(t, err), "a draft")
	r.send()
	_, err = r.svc.ReopenComment(ctx, r.owner, "ut-1", 1)
	assert.Equal(t, apperror.Conflict, cat(t, err), "not resolved")
	done, err := r.svc.ResolveComment(ctx, r.agent, "ut-1", 1)
	require.NoError(t, err)
	assert.Equal(t, 2, done.Resolved.In, "in the latest version")
	_, err = r.svc.ResolveComment(ctx, r.agent, "ut-1", 1)
	assert.Equal(t, apperror.Conflict, cat(t, err))
	open, err := r.svc.ReopenComment(ctx, r.owner, "ut-1", 1)
	require.NoError(t, err)
	assert.Nil(t, open.Resolved)
	assert.False(t, open.Outdated)
	_, err = r.svc.ResolveComment(ctx, r.owner, "ut-1", 9)
	assert.Equal(t, apperror.NotFound, cat(t, err))
}

func TestComments_RemovingTheNewestVersionSendsThreadsBackDetached(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	ctx := context.Background()
	r.mustPut("plan.md", doc)
	r.comment(r.owner, "plan.md", 0, 1, 1, "a")
	r.comment(r.owner, "plan.md", 0, 2, 2, "b")
	r.send()
	r.mustPut("plan.md", doc, 1)
	r.comment(r.owner, "plan.md", 2, 3, 3, "on v2")
	r.send()

	require.NoError(t, r.svc.Remove(ctx, r.owner, "ut-1", "plan.md", 2))

	got := r.list(r.owner, "plan.md", 1)
	require.Len(t, got, 2, "the comment written on v2 went with it")
	assert.Nil(t, got[0].Resolved, "resolved in a version that is gone")
	for _, c := range got {
		assert.Equal(t, 1, c.CurVersion)
		assert.True(t, c.Outdated)
	}
}

func TestComments_AllArtifactsListedWithoutAName(t *testing.T) {
	t.Parallel()
	r := newCRig(t)
	r.mustPut("a.md", doc)
	r.mustPut("b.md", doc)
	r.comment(r.owner, "a.md", 0, 1, 1, "x")
	r.comment(r.owner, "b.md", 0, 1, 1, "y")

	got := r.list(r.owner, "", 0)

	require.Len(t, got, 2)
	assert.Equal(t, []string{"a.md", "b.md"}, []string{got[0].Artifact, got[1].Artifact})
}
